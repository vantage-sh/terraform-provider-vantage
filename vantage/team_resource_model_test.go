package vantage

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	modelsv2 "github.com/vantage-sh/vantage-go/vantagev2/models"
)

func teamTestModel() teamResourceModel {
	return teamResourceModel{
		Name:                  types.StringValue("test"),
		Token:                 types.StringValue("team_test"),
		Id:                    types.StringValue("team_test"),
		Role:                  types.StringValue("editor"),
		Description:           types.StringValue(""),
		DefaultDashboardToken: types.StringValue(""),
		UserTokens:            types.SetNull(types.StringType),
		UserEmails:            types.SetNull(types.StringType),
		WorkspaceTokens:       types.SetNull(types.StringType),
		WorkspaceAccess:       types.SetNull(teamWorkspaceAccessType()),
	}
}

func teamTestAccess(t *testing.T, access ...*modelsv2.TeamWorkspace) types.Set {
	t.Helper()
	var diags diag.Diagnostics
	roles := make(map[string]string, len(access))
	for _, entry := range access {
		roles[entry.WorkspaceToken] = entry.Role
	}
	value := teamWorkspaceAccessFromAPI(context.Background(), roles, &diags)
	if diags.HasError() {
		t.Fatal(diags)
	}
	return value
}

func TestTeamWorkspaceAccessRequests(t *testing.T) {
	ctx := context.Background()
	initial := map[string]string{"wrkspc_a": "editor", "wrkspc_b": "viewer"}
	for _, tc := range []struct {
		name     string
		create   bool
		desired  map[string]string
		bulk     []string
		want     map[string]string
		requests []string
	}{
		{name: "create", create: true, desired: initial, bulk: []string{}, want: initial, requests: []string{"POST /workspaces wrkspc_a editor", "POST /workspaces wrkspc_b viewer"}},
		{name: "rename", desired: initial, want: initial},
		{name: "omitted", want: initial},
		{name: "replace", desired: map[string]string{"wrkspc_a": "viewer", "wrkspc_c": "viewer"}, want: map[string]string{"wrkspc_a": "viewer", "wrkspc_c": "viewer"},
			requests: []string{"DELETE /workspaces/wrkspc_b", "PUT /workspaces/wrkspc_a viewer", "POST /workspaces wrkspc_c viewer"}},
		{name: "clear access", desired: map[string]string{}, want: map[string]string{}, requests: []string{"DELETE /workspaces/wrkspc_a", "DELETE /workspaces/wrkspc_b"}},
		{name: "legacy tokens", bulk: []string{"wrkspc_b", "wrkspc_c"}, want: map[string]string{"wrkspc_b": "viewer", "wrkspc_c": "editor"}},
		{name: "clear legacy tokens", bulk: []string{}, want: map[string]string{}},
		{name: "partial failure", create: true, desired: initial, bulk: []string{}, want: map[string]string{"wrkspc_a": "editor"}, requests: []string{"POST /workspaces wrkspc_a editor", "POST /workspaces wrkspc_b viewer"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			current := maps.Clone(initial)
			if tc.create {
				current = make(map[string]string)
			}
			var requests []string
			const teamPath = "/v2/teams/team_test"
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch req.Method + " " + req.URL.Path {
				case "POST /v2/teams", "PUT " + teamPath:
					var body map[string]json.RawMessage
					if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
						t.Error(err)
						return
					}
					if _, ok := body["workspace_access"]; ok {
						t.Error("workspace_access was sent to the team endpoint")
					}
					if body["description"] == nil || string(body["description"]) != `""` {
						t.Errorf("description = %s, want explicit empty string", body["description"])
					}
					raw, exists := body["workspace_tokens"]
					if exists != (tc.bulk != nil) {
						t.Errorf("workspace_tokens presence = %t, want %t", exists, tc.bulk != nil)
					}
					if exists {
						var tokens []string
						if err := json.Unmarshal(raw, &tokens); err != nil || !reflect.DeepEqual(tokens, tc.bulk) {
							t.Errorf("workspace_tokens = %s, want %v", raw, tc.bulk)
						}
						updated := make(map[string]string)
						for _, token := range tokens {
							role, retained := current[token]
							if !retained {
								role = "editor"
							}
							updated[token] = role
						}
						current = updated
					}
					if tc.create {
						w.WriteHeader(http.StatusCreated)
					}
					json.NewEncoder(w).Encode(&modelsv2.Team{
						Name: "test", Token: "team_test", WorkspaceTokens: slices.Sorted(maps.Keys(current)),
						UserTokens: []string{}, UserEmails: []string{},
					})
				case "GET " + teamPath + "/workspaces":
					entries := make([]*modelsv2.TeamWorkspace, 0, len(current))
					for token, role := range current {
						entries = append(entries, &modelsv2.TeamWorkspace{WorkspaceToken: token, Role: role})
					}
					json.NewEncoder(w).Encode(&modelsv2.TeamWorkspaceList{Workspaces: entries})
				default:
					suffix := strings.TrimPrefix(req.URL.Path, teamPath)
					request := req.Method + " " + suffix
					if req.Method == http.MethodDelete {
						requests = append(requests, request)
						delete(current, strings.TrimPrefix(suffix, "/workspaces/"))
						w.WriteHeader(http.StatusNoContent)
						return
					}
					var body struct {
						Role  string `json:"role"`
						Token string `json:"workspace_token"`
					}
					if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
						t.Error(err)
						return
					}
					if req.Method == http.MethodPost {
						request += " " + body.Token
					} else {
						body.Token = strings.TrimPrefix(suffix, "/workspaces/")
					}
					requests = append(requests, request+" "+body.Role)
					if tc.name == "partial failure" && body.Token == "wrkspc_b" {
						w.WriteHeader(http.StatusUnprocessableEntity)
						w.Write([]byte(`{"errors":["Workspace unavailable"]}`))
						return
					}
					current[body.Token] = body.Role
					if req.Method == http.MethodPost {
						w.WriteHeader(http.StatusCreated)
					}
					json.NewEncoder(w).Encode(&modelsv2.TeamWorkspace{WorkspaceToken: body.Token, Role: body.Role})
				}
			}))
			defer server.Close()

			model := teamTestModel()
			var diags diag.Diagnostics
			if tc.desired != nil {
				model.WorkspaceAccess = teamWorkspaceAccessFromAPI(ctx, tc.desired, &diags)
			} else if tc.bulk != nil && !tc.create {
				var conversionDiags diag.Diagnostics
				model.WorkspaceTokens, conversionDiags = types.SetValueFrom(ctx, types.StringType, tc.bulk)
				diags.Append(conversionDiags...)
			}
			schema := teamResourceSchemaV1(ctx)
			config := tfsdk.State{Schema: schema}
			plan := tfsdk.Plan{Schema: schema}
			prior := tfsdk.State{Schema: schema}
			priorModel := teamTestModel()
			diags.Append(config.Set(ctx, &model)...)
			diags.Append(plan.Set(ctx, &model)...)
			diags.Append(prior.Set(ctx, &priorModel)...)
			if diags.HasError() {
				t.Fatal(diags)
			}

			configValue := tfsdk.Config{Schema: schema, Raw: config.Raw}
			r := TeamResource{client: clientForServer(t, server.URL)}
			var state tfsdk.State
			if tc.create {
				resp := resource.CreateResponse{State: tfsdk.State{Schema: schema}}
				r.Create(ctx, resource.CreateRequest{Config: configValue, Plan: plan}, &resp)
				state, diags = resp.State, resp.Diagnostics
			} else {
				resp := resource.UpdateResponse{State: tfsdk.State{Schema: schema}}
				r.Update(ctx, resource.UpdateRequest{Config: configValue, Plan: plan, State: prior}, &resp)
				state, diags = resp.State, resp.Diagnostics
			}
			if diags.HasError() != (tc.name == "partial failure") {
				t.Fatalf("unexpected diagnostics: %v", diags)
			}
			if !slices.Equal(requests, tc.requests) {
				t.Fatalf("nested writes = %v, want %v", requests, tc.requests)
			}
			var result teamResourceModel
			if d := state.Get(ctx, &result); d.HasError() {
				t.Fatal(d)
			}
			wantAccess := teamWorkspaceAccessFromAPI(ctx, tc.want, &diags)
			if !result.WorkspaceAccess.Equal(wantAccess) || result.Token.ValueString() != "team_test" {
				t.Fatalf("unexpected state: %#v", result)
			}
		})
	}
}

func TestTeamWorkspaceAccessReadAndImport(t *testing.T) {
	ctx := context.Background()
	access := []*modelsv2.TeamWorkspace{{WorkspaceToken: "wrkspc_b", Role: "viewer"}, {WorkspaceToken: "wrkspc_a", Role: "editor"}}
	team := &modelsv2.Team{Name: "test", Token: "team_test", WorkspaceTokens: []string{"wrkspc_b", "wrkspc_a"}, UserTokens: []string{}, UserEmails: []string{}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch req.URL.Path {
		case "/v2/teams":
			json.NewEncoder(w).Encode(&modelsv2.Teams{Teams: []*modelsv2.Team{team}})
		case "/v2/teams/team_test":
			json.NewEncoder(w).Encode(team)
		case "/v2/teams/team_test/workspaces":
			if req.URL.Query().Get("page") == "2" {
				json.NewEncoder(w).Encode(&modelsv2.TeamWorkspaceList{Workspaces: access[1:]})
			} else {
				next := "/v2/teams/team_test/workspaces?page=2"
				json.NewEncoder(w).Encode(&modelsv2.TeamWorkspaceList{Workspaces: access[:1], Links: &modelsv2.Links{Next: &next}})
			}
		default:
			t.Errorf("unexpected path: %s", req.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	schema := teamResourceSchemaV1(ctx)
	r := TeamResource{client: clientForServer(t, server.URL)}
	imported := resource.ImportStateResponse{State: tfsdk.State{Schema: schema}}
	empty := teamTestModel()
	empty.Id = types.StringNull()
	empty.Token = types.StringNull()
	if diags := imported.State.Set(ctx, &empty); diags.HasError() {
		t.Fatal(diags)
	}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "team_test"}, &imported)
	if imported.Diagnostics.HasError() {
		t.Fatal(imported.Diagnostics)
	}
	read := resource.ReadResponse{State: imported.State}
	r.Read(ctx, resource.ReadRequest{State: imported.State}, &read)
	if read.Diagnostics.HasError() {
		t.Fatal(read.Diagnostics)
	}
	var result teamResourceModel
	if d := read.State.Get(ctx, &result); d.HasError() {
		t.Fatal(d)
	}
	if !result.WorkspaceAccess.Equal(teamTestAccess(t, access...)) {
		t.Fatalf("unexpected imported access: %v", result.WorkspaceAccess)
	}
	d := teamsDataSource{client: r.client}
	var schemaResp datasource.SchemaResponse
	d.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
	resp := datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	config := tfsdk.Config{Schema: schemaResp.Schema, Raw: resp.State.Raw}
	raw := tfsdk.State{Schema: schemaResp.Schema}
	if diags := raw.Set(ctx, &teamsDataSourceModel{}); diags.HasError() {
		t.Fatal(diags)
	}
	config.Raw = raw.Raw
	d.Read(ctx, datasource.ReadRequest{Config: config}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	var teams teamsDataSourceModel
	if diags := resp.State.Get(ctx, &teams); diags.HasError() {
		t.Fatal(diags)
	}
	if len(teams.Teams) != 1 || !teams.Teams[0].WorkspaceAccess.Equal(result.WorkspaceAccess) {
		t.Fatalf("unexpected data source access: %#v", teams)
	}
}

func TestTeamWorkspaceAccessValidation(t *testing.T) {
	ctx := context.Background()
	for _, mode := range []string{"valid", "conflict", "empty conflict", "invalid role", "missing token", "missing role"} {
		t.Run(mode, func(t *testing.T) {
			config := teamTestModel()
			config.Id = types.StringNull()
			config.Token = types.StringNull()
			entry := teamWorkspaceAccessModel{WorkspaceToken: types.StringValue("wrkspc_a"), Role: types.StringValue("viewer")}
			switch mode {
			case "invalid role":
				entry.Role = types.StringValue("owner")
			case "missing token":
				entry.WorkspaceToken = types.StringNull()
			case "missing role":
				entry.Role = types.StringNull()
			case "conflict", "empty conflict":
				config.WorkspaceTokens = types.SetValueMust(types.StringType, nil)
			}
			entries := []teamWorkspaceAccessModel{entry}
			if mode == "empty conflict" {
				entries = []teamWorkspaceAccessModel{}
			}
			value, diags := types.SetValueFrom(ctx, teamWorkspaceAccessType(), entries)
			if diags.HasError() {
				t.Fatal(diags)
			}
			config.WorkspaceAccess = value
			state := tfsdk.State{Schema: teamResourceSchemaV1(ctx)}
			if diags := state.Set(ctx, &config); diags.HasError() {
				t.Fatal(diags)
			}
			server, err := providerserver.NewProtocol6WithError(New())()
			if err != nil {
				t.Fatal(err)
			}
			configValue, err := tfprotov6.NewDynamicValue(state.Schema.Type().TerraformType(ctx), state.Raw)
			if err != nil {
				t.Fatal(err)
			}
			resp, err := server.ValidateResourceConfig(ctx, &tfprotov6.ValidateResourceConfigRequest{TypeName: "vantage_team", Config: &configValue})
			if err != nil {
				t.Fatal(err)
			}
			hasError := false
			for _, d := range resp.Diagnostics {
				if d.Severity == tfprotov6.DiagnosticSeverityError {
					hasError = true
				}
			}
			if hasError != (mode != "valid") {
				for _, d := range resp.Diagnostics {
					t.Logf("%s: %s", d.Summary, d.Detail)
				}
				t.Fatalf("unexpected diagnostics for %s", mode)
			}
		})
	}
}

func TestTeamWorkspaceAccessPlans(t *testing.T) {
	ctx := context.Background()
	schema := teamResourceSchemaV1(ctx)
	priorModel := teamTestModel()
	priorModel.UserTokens = types.SetValueMust(types.StringType, nil)
	priorModel.UserEmails = types.SetValueMust(types.StringType, nil)
	priorModel.WorkspaceTokens = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("wrkspc_a")})
	priorModel.WorkspaceAccess = teamTestAccess(t, &modelsv2.TeamWorkspace{WorkspaceToken: "wrkspc_a", Role: "editor"})
	stateValue := func(model teamResourceModel) (tfsdk.State, *tfprotov6.DynamicValue) {
		state := tfsdk.State{Schema: schema}
		if diags := state.Set(ctx, &model); diags.HasError() {
			t.Fatal(diags)
		}
		dynamic, err := tfprotov6.NewDynamicValue(schema.Type().TerraformType(ctx), state.Raw)
		if err != nil {
			t.Fatal(err)
		}
		return state, &dynamic
	}
	prior, priorValue := stateValue(priorModel)
	for _, mode := range []string{"access unchanged", "legacy unchanged", "import unchanged", "access role changed", "access cleared", "legacy changed"} {
		t.Run(mode, func(t *testing.T) {
			config := teamTestModel()
			config.Id = types.StringNull()
			config.Token = types.StringNull()
			proposed := priorModel
			switch mode {
			case "access unchanged":
				config.WorkspaceAccess = priorModel.WorkspaceAccess
			case "legacy unchanged":
				config.WorkspaceTokens = priorModel.WorkspaceTokens
			case "access role changed":
				config.WorkspaceAccess = teamTestAccess(t, &modelsv2.TeamWorkspace{WorkspaceToken: "wrkspc_a", Role: "viewer"})
				proposed.WorkspaceAccess = config.WorkspaceAccess
			case "access cleared":
				config.WorkspaceAccess = teamTestAccess(t)
				proposed.WorkspaceAccess = config.WorkspaceAccess
			case "legacy changed":
				config.WorkspaceTokens = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("wrkspc_b")})
				proposed.WorkspaceTokens = config.WorkspaceTokens
			}
			_, configValue := stateValue(config)
			_, proposedValue := stateValue(proposed)
			server, err := providerserver.NewProtocol6WithError(New())()
			if err != nil {
				t.Fatal(err)
			}
			response, err := server.PlanResourceChange(ctx, &tfprotov6.PlanResourceChangeRequest{
				TypeName: "vantage_team", PriorState: priorValue, Config: configValue, ProposedNewState: proposedValue,
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range response.Diagnostics {
				if d.Severity == tfprotov6.DiagnosticSeverityError {
					t.Fatalf("plan error: %s: %s", d.Summary, d.Detail)
				}
			}
			raw, err := response.PlannedState.Unmarshal(schema.Type().TerraformType(ctx))
			if err != nil {
				t.Fatal(err)
			}
			if mode == "access unchanged" || mode == "legacy unchanged" || mode == "import unchanged" {
				if !raw.Equal(prior.Raw) {
					t.Fatalf("unexpected drift: %s", raw)
				}
				return
			}
			planned := tfsdk.Plan{Schema: schema, Raw: raw}
			var result teamResourceModel
			if diags := planned.Get(ctx, &result); diags.HasError() {
				t.Fatal(diags)
			}
			if mode == "legacy changed" {
				if !result.WorkspaceAccess.IsUnknown() {
					t.Fatalf("computed workspace_access must be unknown: %v", result.WorkspaceAccess)
				}
			} else if !result.WorkspaceTokens.IsUnknown() {
				t.Fatalf("computed workspace_tokens must be unknown: %v", result.WorkspaceTokens)
			}
		})
	}
}

func TestTeamExistingV1StateAddsWorkspaceAccess(t *testing.T) {
	ctx := context.Background()
	server, err := providerserver.NewProtocol6WithError(New())()
	if err != nil {
		t.Fatal(err)
	}
	response, err := server.UpgradeResourceState(ctx, &tfprotov6.UpgradeResourceStateRequest{
		TypeName: "vantage_team",
		Version:  1,
		RawState: &tfprotov6.RawState{JSON: []byte(`{
   "id":"team_test", "token":"team_test", "name":"test", "description":"",
   "role":"editor", "default_dashboard_token":"", "user_emails":[],
   "user_tokens":[], "workspace_tokens":["wrkspc_a"]
  }`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range response.Diagnostics {
		if d.Severity == tfprotov6.DiagnosticSeverityError {
			t.Fatalf("upgrade error: %s: %s", d.Summary, d.Detail)
		}
	}
	schema := teamResourceSchemaV1(ctx)
	raw, err := response.UpgradedState.Unmarshal(schema.Type().TerraformType(ctx))
	if err != nil {
		t.Fatal(err)
	}
	state := tfsdk.State{Schema: schema, Raw: raw}
	var model teamResourceModel
	if diags := state.Get(ctx, &model); diags.HasError() {
		t.Fatal(diags)
	}
	if !model.WorkspaceAccess.IsNull() {
		t.Fatalf("expected null workspace_access before refresh, got %v", model.WorkspaceAccess)
	}
	assertSetContains(t, ctx, model.WorkspaceTokens, "wrkspc_a")
}
