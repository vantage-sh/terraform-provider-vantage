package vantage

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/go-openapi/runtime"
	"github.com/go-openapi/strfmt"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	modelsv2 "github.com/vantage-sh/vantage-go/vantagev2/models"
	dashboardsv2 "github.com/vantage-sh/vantage-go/vantagev2/vantage/dashboards"
	teamsv2 "github.com/vantage-sh/vantage-go/vantagev2/vantage/teams"
)

type teamWorkspaceAccessModel struct {
	WorkspaceToken types.String `tfsdk:"workspace_token"`
	Role           types.String `tfsdk:"role"`
}

type workspaceAccessValidator struct{}

func (workspaceAccessValidator) Description(context.Context) string {
	return "Each entry requires a workspace_token and role, with one entry per Workspace."
}

func (v workspaceAccessValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (workspaceAccessValidator) ValidateSet(_ context.Context, req validator.SetRequest, resp *validator.SetResponse) {
	seen := make(map[string]bool)
	for _, element := range req.ConfigValue.Elements() {
		entry := element.(types.Object)
		if entry.IsUnknown() {
			continue
		}
		entryPath := req.Path.AtSetValue(element)
		if entry.IsNull() {
			resp.Diagnostics.AddAttributeError(entryPath, "Missing Workspace Entry", "Each workspace_access entry must be an object.")
			continue
		}
		fields := entry.Attributes()
		if fields["role"].(types.String).IsNull() {
			resp.Diagnostics.AddAttributeError(entryPath.AtName("role"), "Missing Workspace Role", "Set role for each workspace_access entry.")
		}
		workspaceToken := fields["workspace_token"].(types.String)
		if workspaceToken.IsNull() {
			resp.Diagnostics.AddAttributeError(entryPath.AtName("workspace_token"), "Missing Workspace Token", "Set workspace_token for each workspace_access entry.")
		} else if !workspaceToken.IsUnknown() {
			token := workspaceToken.ValueString()
			if seen[token] {
				resp.Diagnostics.AddAttributeError(req.Path, "Duplicate Workspace", fmt.Sprintf("Workspace %q can appear only once in workspace_access.", token))
			}
			seen[token] = true
		}
	}
}

func teamWorkspaceAccessType() types.ObjectType {
	return types.ObjectType{AttrTypes: map[string]attr.Type{
		"workspace_token": types.StringType,
		"role":            types.StringType,
	}}
}

func teamWorkspaceAccessFromAPI(ctx context.Context, access map[string]string, diags *diag.Diagnostics) types.Set {
	entries := make([]teamWorkspaceAccessModel, 0, len(access))
	for token, role := range access {
		entries = append(entries, teamWorkspaceAccessModel{
			WorkspaceToken: types.StringValue(token),
			Role:           types.StringValue(role),
		})
	}
	value, conversionDiags := types.SetValueFrom(ctx, teamWorkspaceAccessType(), entries)
	diags.Append(conversionDiags...)
	return value
}

func (m *teamResourceModel) workspacePayload(ctx context.Context, config *teamResourceModel, diags *diag.Diagnostics) (map[string]string, []string) {
	if !config.WorkspaceAccess.IsNull() {
		var entries []teamWorkspaceAccessModel
		diags.Append(m.WorkspaceAccess.ElementsAs(ctx, &entries, false)...)
		access := make(map[string]string, len(entries))
		for _, entry := range entries {
			token := entry.WorkspaceToken.ValueString()
			role := entry.Role.ValueString()
			if token == "" || (role != "editor" && role != "viewer") {
				diags.AddAttributeError(path.Root("workspace_access"), "Invalid Workspace Access", "Each workspace_access entry needs a Workspace token and an editor or viewer role.")
				continue
			}
			if _, exists := access[token]; exists {
				diags.AddAttributeError(path.Root("workspace_access"), "Duplicate Workspace", fmt.Sprintf("Workspace %q can appear only once in workspace_access.", token))
			}
			access[token] = role
		}
		return access, nil
	}
	if !config.WorkspaceTokens.IsNull() {
		tokens := make([]string, 0, len(m.WorkspaceTokens.Elements()))
		diags.Append(m.WorkspaceTokens.ElementsAs(ctx, &tokens, false)...)
		return nil, tokens
	}
	return nil, nil
}

// Keep the SDK's path and response handling while controlling JSON omission.
func teamRequestBody(body any) teamsv2.ClientOption {
	return func(operation *runtime.ClientOperation) {
		original := operation.Params
		operation.Params = runtime.ClientRequestWriterFunc(func(req runtime.ClientRequest, registry strfmt.Registry) error {
			if err := original.WriteToRequest(req, registry); err != nil {
				return err
			}
			return req.SetBodyParam(body)
		})
	}
}

func (m teamResourceModel) checkWorkspaceVisibility(ctx context.Context, diags *diag.Diagnostics) {
	if m.WorkspaceAccess.IsNull() || m.WorkspaceAccess.IsUnknown() || m.WorkspaceTokens.IsNull() || m.WorkspaceTokens.IsUnknown() {
		return
	}
	var entries []teamWorkspaceAccessModel
	var tokens []string
	diags.Append(m.WorkspaceAccess.ElementsAs(ctx, &entries, false)...)
	diags.Append(m.WorkspaceTokens.ElementsAs(ctx, &tokens, false)...)
	if diags.HasError() {
		return
	}
	roles := make(map[string]string, len(entries))
	for _, entry := range entries {
		roles[entry.WorkspaceToken.ValueString()] = entry.Role.ValueString()
	}
	checkWorkspaceVisibility(tokens, roles, diags)
}

// The Team response includes all Workspace tokens, while the roles endpoint
// only includes Workspaces visible to the credential.
func checkWorkspaceVisibility(tokens []string, roles map[string]string, diags *diag.Diagnostics) {
	for _, token := range tokens {
		if _, visible := roles[token]; !visible {
			diags.AddAttributeError(path.Root("workspace_access"), "Incomplete Team Workspace Visibility",
				"Terraform needs a credential that can read all of the Team's Workspace roles to manage workspace_access.")
			return
		}
	}
}

// Validate the requested dashboard against the final membership before writing
// the Team or any of its Workspace roles.
func (r TeamResource) validateDefaultDashboardWorkspace(ctx context.Context, token *string, desired map[string]string, diags *diag.Diagnostics) {
	if token == nil {
		return
	}
	params := dashboardsv2.NewGetDashboardParamsWithContext(ctx).WithDashboardToken(*token)
	out, err := r.client.V2.Dashboards.GetDashboard(params, r.client.Auth)
	if err != nil {
		handleError("Read Team Default Dashboard", diags, err)
		return
	}
	if _, included := desired[out.Payload.WorkspaceToken]; !included {
		diags.AddAttributeError(path.Root("default_dashboard_token"), "Default Dashboard Workspace Missing",
			fmt.Sprintf("The default dashboard's Workspace %q must be included in workspace_access.", out.Payload.WorkspaceToken))
	}
}

func (r TeamResource) setTeamDefaultDashboard(ctx context.Context, data *teamResourceModel, token string) error {
	body := struct {
		DefaultDashboardToken string `json:"default_dashboard_token"`
	}{DefaultDashboardToken: token}
	params := teamsv2.NewUpdateTeamParamsWithContext(ctx).WithTeamToken(data.Token.ValueString())
	out, err := r.client.V2.Teams.UpdateTeam(params, r.client.Auth, teamRequestBody(body))
	if err != nil {
		return fmt.Errorf("set default dashboard: %w", err)
	}
	data.DefaultDashboardToken = nullableStringFromAPI(out.Payload.DefaultDashboardToken)
	return nil
}

func (r TeamResource) setWorkspaceState(ctx context.Context, data *teamResourceModel, tokens []string, desired map[string]string, dashboard *string, diags *diag.Diagnostics) {
	data.WorkspaceAccess = types.SetNull(teamWorkspaceAccessType())
	if tokens == nil {
		tokens = []string{}
	}
	tokenSet, conversionDiags := types.SetValueFrom(ctx, types.StringType, tokens)
	diags.Append(conversionDiags...)
	data.WorkspaceTokens = tokenSet

	current, err := fetchTeamWorkspaceAccess(ctx, r.client, data.Token.ValueString())
	if err != nil {
		handleError("Get Team Workspace Access", diags, err)
		return
	}

	if desired != nil {
		checkWorkspaceVisibility(tokens, current, diags)
		if !diags.HasError() {
			err = r.reconcileWorkspaceAccess(ctx, data, current, desired, dashboard)
			// Keep successful changes in state if a later request fails.
			reconciledTokens := slices.AppendSeq(make([]string, 0, len(current)), maps.Keys(current))
			data.WorkspaceTokens, conversionDiags = types.SetValueFrom(ctx, types.StringType, reconciledTokens)
			diags.Append(conversionDiags...)
			if err != nil {
				handleError("Update Team Workspace Access", diags, err)
			}
		}
	}
	data.WorkspaceAccess = teamWorkspaceAccessFromAPI(ctx, current, diags)
}

func (r TeamResource) reconcileWorkspaceAccess(ctx context.Context, data *teamResourceModel, current, desired map[string]string, dashboard *string) error {
	var removed []string
	for _, token := range slices.Sorted(maps.Keys(current)) {
		if _, keep := desired[token]; !keep {
			removed = append(removed, token)
		}
	}

	teamToken := data.Token.ValueString()
	if dashboard == nil {
		if err := r.removeTeamWorkspaces(ctx, teamToken, current, removed); err != nil {
			return err
		}
		return r.updateWorkspaceRoles(ctx, teamToken, current, desired)
	}

	// A replacement dashboard may need access to a new Workspace before the
	// Team can switch to it and remove any departing Workspaces.
	if err := r.updateWorkspaceRoles(ctx, teamToken, current, desired); err != nil {
		return err
	}
	if err := r.setTeamDefaultDashboard(ctx, data, *dashboard); err != nil {
		return err
	}
	return r.removeTeamWorkspaces(ctx, teamToken, current, removed)
}

func (r TeamResource) removeTeamWorkspaces(ctx context.Context, teamToken string, current map[string]string, removed []string) error {
	for _, token := range removed {
		params := teamsv2.NewRemoveTeamWorkspaceParamsWithContext(ctx).WithTeamToken(teamToken).WithWorkspaceToken(token)
		_, err := r.client.V2.Teams.RemoveTeamWorkspace(params, r.client.Auth)
		var notFound *teamsv2.RemoveTeamWorkspaceNotFound
		if err != nil && !errors.As(err, &notFound) {
			return fmt.Errorf("remove workspace %q: %w", token, err)
		}
		delete(current, token)
	}
	return nil
}

func (r TeamResource) updateWorkspaceRoles(ctx context.Context, teamToken string, current, desired map[string]string) error {
	for _, token := range slices.Sorted(maps.Keys(desired)) {
		role := desired[token]
		if existingRole, exists := current[token]; exists {
			if existingRole == role {
				continue
			}
			params := teamsv2.NewUpdateTeamWorkspaceParamsWithContext(ctx).WithTeamToken(teamToken).WithWorkspaceToken(token).
				WithUpdateTeamWorkspace(&modelsv2.UpdateTeamWorkspace{Role: &role})
			out, err := r.client.V2.Teams.UpdateTeamWorkspace(params, r.client.Auth)
			if err != nil {
				return fmt.Errorf("update workspace %q: %w", token, err)
			}
			current[token] = out.Payload.Role
			continue
		}

		params := teamsv2.NewAddTeamWorkspaceParamsWithContext(ctx).WithTeamToken(teamToken).
			WithAddTeamWorkspace(&modelsv2.AddTeamWorkspace{Role: &role, WorkspaceToken: &token})
		out, err := r.client.V2.Teams.AddTeamWorkspace(params, r.client.Auth)
		if err != nil {
			return fmt.Errorf("add workspace %q: %w", token, err)
		}
		current[token] = out.Payload.Role
	}

	return nil
}
