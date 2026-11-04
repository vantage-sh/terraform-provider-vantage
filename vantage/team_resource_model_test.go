package vantage

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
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

func teamTestAccess(t *testing.T, access ...*modelsv2.TeamWorkspaceAccess) types.Set {
	t.Helper()
	var diags diag.Diagnostics
	value := teamWorkspaceAccessFromAPI(context.Background(), access, &diags)
	if diags.HasError() {
		t.Fatal(diags)
	}
	return value
}

func TestTeamWorkspaceAccessRequests(t *testing.T) {
	ctx := context.Background()
	initial := []*modelsv2.TeamWorkspaceAccess{
		{WorkspaceToken: "wrkspc_a", Role: "editor"},
		{WorkspaceToken: "wrkspc_b", Role: "viewer"},
	}
	for _, operation := range []string{"create", "update"} {
		for _, mode := range []string{"access", "role change", "remove", "clear access", "legacy", "clear legacy", "omitted", "omitted empty", "omitted null", "name only access", "name only legacy", "clear user tokens", "clear user emails", "user tokens", "user emails", "users omitted"} {
			t.Run(operation+"/"+mode, func(t *testing.T) {
				config := teamTestModel()
				plan := teamTestModel()
				plan.WorkspaceAccess = teamTestAccess(t, initial...)
				plan.WorkspaceTokens = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("wrkspc_a"), types.StringValue("wrkspc_b")})
				priorModel := plan
				expected := initial
				var expectedAccess any
				var expectedTokens any
				expectedUserTokens := []any{}
				expectedUserEmails := []any{}
				switch mode {
				case "access":
					config.WorkspaceAccess = teamTestAccess(t, initial...)
					expectedAccess = []any{
						map[string]any{"workspace_token": "wrkspc_a", "role": "editor"},
						map[string]any{"workspace_token": "wrkspc_b", "role": "viewer"},
					}
				case "role change":
					expected = []*modelsv2.TeamWorkspaceAccess{{WorkspaceToken: "wrkspc_a", Role: "viewer"}, initial[1]}
					config.WorkspaceAccess = teamTestAccess(t, expected...)
					expectedAccess = []any{
						map[string]any{"workspace_token": "wrkspc_a", "role": "viewer"},
						map[string]any{"workspace_token": "wrkspc_b", "role": "viewer"},
					}
				case "remove":
					expected = initial[1:]
					config.WorkspaceAccess = teamTestAccess(t, expected...)
					expectedAccess = []any{map[string]any{"workspace_token": "wrkspc_b", "role": "viewer"}}
				case "clear access":
					expected = nil
					config.WorkspaceAccess = teamTestAccess(t)
					expectedAccess = []any{}
				case "legacy":
					config.WorkspaceTokens = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("wrkspc_a")})
					expectedTokens = []any{"wrkspc_a"}
					expected = initial[:1]
				case "clear legacy":
					config.WorkspaceTokens = types.SetValueMust(types.StringType, nil)
					expectedTokens = []any{}
					expected = nil
				case "omitted empty", "omitted null":
					priorModel.WorkspaceTokens = types.SetValueMust(types.StringType, nil)
					if mode == "omitted null" {
						priorModel.WorkspaceTokens = types.SetNull(types.StringType)
					}
					expected = nil
				case "name only access":
					config.WorkspaceAccess = plan.WorkspaceAccess
					expectedAccess = []any{
						map[string]any{"workspace_token": "wrkspc_a", "role": "editor"},
						map[string]any{"workspace_token": "wrkspc_b", "role": "viewer"},
					}
				case "name only legacy":
					config.WorkspaceTokens = plan.WorkspaceTokens
					expectedTokens = []any{"wrkspc_a", "wrkspc_b"}
				case "clear user tokens", "clear user emails", "user tokens", "user emails", "users omitted":
					priorModel.UserTokens = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("usr_existing")})
					priorModel.UserEmails = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("existing@example.com")})
					switch mode {
					case "clear user tokens":
						config.UserTokens = types.SetValueMust(types.StringType, nil)
						plan.UserEmails = types.SetUnknown(types.StringType)
					case "clear user emails":
						config.UserEmails = types.SetValueMust(types.StringType, nil)
						plan.UserTokens = types.SetUnknown(types.StringType)
					case "user tokens":
						config.UserTokens = priorModel.UserTokens
						plan.UserEmails = types.SetUnknown(types.StringType)
						expectedUserTokens = []any{"usr_existing"}
					case "user emails":
						config.UserEmails = priorModel.UserEmails
						plan.UserTokens = types.SetUnknown(types.StringType)
						expectedUserEmails = []any{"existing@example.com"}
					case "users omitted":
						if operation == "update" {
							expectedUserTokens = []any{"usr_existing"}
						}
					}
				}
				if config.WorkspaceAccess.IsNull() && config.WorkspaceTokens.IsNull() {
					plan.WorkspaceTokens = types.SetUnknown(types.StringType)
					plan.WorkspaceAccess = types.SetUnknown(teamWorkspaceAccessType())
					if operation == "update" {
						expectedTokens = []any{}
						for _, token := range priorModel.WorkspaceTokens.Elements() {
							expectedTokens = append(expectedTokens.([]any), token.(types.String).ValueString())
						}
					} else {
						expected = nil
					}
				}
				if mode == "name only access" || mode == "name only legacy" || mode == "omitted" {
					config.Name = types.StringValue("renamed")
					plan.Name = config.Name
				}
				if !config.WorkspaceAccess.IsNull() {
					plan.WorkspaceAccess = config.WorkspaceAccess
				}
				if !config.WorkspaceTokens.IsNull() {
					plan.WorkspaceTokens = config.WorkspaceTokens
				}
				if !config.UserTokens.IsNull() {
					plan.UserTokens = config.UserTokens
				}
				if !config.UserEmails.IsNull() {
					plan.UserEmails = config.UserEmails
				}
				called := false
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
					called = true
					var body map[string]any
					if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
						t.Error(err)
					}
					for _, key := range []string{"workspace_tokens", "workspace_access", "user_tokens", "user_emails"} {
						if _, ok := body[key]; !ok {
							t.Errorf("%s missing from request", key)
						}
					}
					if !reflect.DeepEqual(body["workspace_access"], expectedAccess) {
						t.Errorf("workspace_access = %#v, want %#v", body["workspace_access"], expectedAccess)
					}
					if !reflect.DeepEqual(body["workspace_tokens"], expectedTokens) {
						t.Errorf("workspace_tokens = %#v, want %#v", body["workspace_tokens"], expectedTokens)
					}
					for key, want := range map[string][]any{"user_tokens": expectedUserTokens, "user_emails": expectedUserEmails} {
						if !reflect.DeepEqual(body[key], want) {
							t.Errorf("%s = %#v, want %#v", key, body[key], want)
						}
					}
					if body["name"] != plan.Name.ValueString() {
						t.Errorf("name = %#v, want %q", body["name"], plan.Name.ValueString())
					}
					tokens := []string{}
					for _, entry := range expected {
						tokens = append(tokens, entry.WorkspaceToken)
					}
					w.Header().Set("Content-Type", "application/json")
					if operation == "create" {
						w.WriteHeader(http.StatusCreated)
					}
					json.NewEncoder(w).Encode(&modelsv2.Team{
						Name: plan.Name.ValueString(), Token: "team_test", WorkspaceAccess: expected,
						WorkspaceTokens: tokens, UserTokens: []string{}, UserEmails: []string{},
					})
				}))
				defer server.Close()
				schema := teamResourceSchemaV1(ctx)
				planned := tfsdk.Plan{Schema: schema}
				configured := tfsdk.State{Schema: schema}
				prior := tfsdk.State{Schema: schema}
				if d := planned.Set(ctx, &plan); d.HasError() {
					t.Fatal(d)
				}
				if d := configured.Set(ctx, &config); d.HasError() {
					t.Fatal(d)
				}
				if d := prior.Set(ctx, &priorModel); d.HasError() {
					t.Fatal(d)
				}
				r := TeamResource{client: clientForServer(t, server.URL)}
				var state tfsdk.State
				if operation == "create" {
					resp := resource.CreateResponse{State: tfsdk.State{Schema: schema}}
					r.Create(ctx, resource.CreateRequest{Config: tfsdk.Config{Schema: schema, Raw: configured.Raw}, Plan: planned}, &resp)
					if resp.Diagnostics.HasError() {
						t.Fatal(resp.Diagnostics)
					}
					state = resp.State
				} else {
					resp := resource.UpdateResponse{State: tfsdk.State{Schema: schema}}
					r.Update(ctx, resource.UpdateRequest{Config: tfsdk.Config{Schema: schema, Raw: configured.Raw}, Plan: planned, State: prior}, &resp)
					if resp.Diagnostics.HasError() {
						t.Fatal(resp.Diagnostics)
					}
					state = resp.State
				}
				if !called {
					t.Fatal("API was not called")
				}
				var result teamResourceModel
				if d := state.Get(ctx, &result); d.HasError() {
					t.Fatal(d)
				}
				if !result.WorkspaceAccess.Equal(teamTestAccess(t, expected...)) {
					t.Fatalf("unexpected access state: %v", result.WorkspaceAccess)
				}
			})
		}
	}
}

func TestTeamWorkspaceAccessReadAndImport(t *testing.T) {
	ctx := context.Background()
	access := []*modelsv2.TeamWorkspaceAccess{{WorkspaceToken: "wrkspc_b", Role: "viewer"}, {WorkspaceToken: "wrkspc_a", Role: "editor"}}
	team := &modelsv2.Team{Name: "test", Token: "team_test", WorkspaceAccess: access, WorkspaceTokens: []string{"wrkspc_b", "wrkspc_a"}, UserTokens: []string{}, UserEmails: []string{}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if req.URL.Path == "/v2/teams" {
			json.NewEncoder(w).Encode(&modelsv2.Teams{Teams: []*modelsv2.Team{team}})
		} else {
			json.NewEncoder(w).Encode(team)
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
	priorModel.WorkspaceAccess = teamTestAccess(t, &modelsv2.TeamWorkspaceAccess{WorkspaceToken: "wrkspc_a", Role: "editor"})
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
				config.WorkspaceAccess = teamTestAccess(t, &modelsv2.TeamWorkspaceAccess{WorkspaceToken: "wrkspc_a", Role: "viewer"})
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
