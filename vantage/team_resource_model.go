package vantage

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	modelsv2 "github.com/vantage-sh/vantage-go/vantagev2/models"
)

type teamWorkspaceAccessModel struct {
	WorkspaceToken types.String `tfsdk:"workspace_token"`
	Role           types.String `tfsdk:"role"`
}

func teamWorkspaceAccessType() types.ObjectType {
	return types.ObjectType{AttrTypes: map[string]attr.Type{
		"workspace_token": types.StringType,
		"role":            types.StringType,
	}}
}

func teamWorkspaceAccessFromAPI(ctx context.Context, access []*modelsv2.TeamWorkspaceAccess, diags *diag.Diagnostics) types.Set {
	entries := make([]teamWorkspaceAccessModel, 0, len(access))
	for _, entry := range access {
		entries = append(entries, teamWorkspaceAccessModel{
			WorkspaceToken: types.StringValue(entry.WorkspaceToken),
			Role:           types.StringValue(entry.Role),
		})
	}
	value, d := types.SetValueFrom(ctx, teamWorkspaceAccessType(), entries)
	diags.Append(d...)
	return value
}

func (m *teamResourceModel) workspacePayload(ctx context.Context, config *teamResourceModel, diags *diag.Diagnostics) ([]teamWorkspaceAccessModel, []string) {
	if !config.WorkspaceAccess.IsNull() {
		access := make([]teamWorkspaceAccessModel, 0, len(m.WorkspaceAccess.Elements()))
		diags.Append(m.WorkspaceAccess.ElementsAs(ctx, &access, false)...)
		return access, nil
	}
	if !config.WorkspaceTokens.IsNull() {
		tokens := make([]string, 0, len(m.WorkspaceTokens.Elements()))
		diags.Append(m.WorkspaceTokens.ElementsAs(ctx, &tokens, false)...)
		return nil, tokens
	}
	return nil, nil
}

func (m *teamResourceModel) setCreateWorkspacePayload(ctx context.Context, config *teamResourceModel, payload *modelsv2.CreateTeam, diags *diag.Diagnostics) {
	access, tokens := m.workspacePayload(ctx, config, diags)
	payload.WorkspaceTokens = tokens
	if access != nil {
		payload.WorkspaceAccess = make([]*modelsv2.CreateTeamWorkspaceAccessItems0, 0, len(access))
		for _, entry := range access {
			payload.WorkspaceAccess = append(payload.WorkspaceAccess, &modelsv2.CreateTeamWorkspaceAccessItems0{
				WorkspaceToken: entry.WorkspaceToken.ValueStringPointer(),
				Role:           entry.Role.ValueStringPointer(),
			})
		}
	}
}

func (m *teamResourceModel) setUpdateWorkspacePayload(ctx context.Context, config, state *teamResourceModel, payload *modelsv2.UpdateTeam, diags *diag.Diagnostics) {
	access, tokens := m.workspacePayload(ctx, config, diags)
	if access == nil && tokens == nil {
		// A null workspace_tokens clears associations, so preserve the current
		// tokens when neither workspace attribute is configured. Retained roles
		// are preserved by the API.
		tokens = []string{}
		if !state.WorkspaceTokens.IsNull() {
			diags.Append(state.WorkspaceTokens.ElementsAs(ctx, &tokens, false)...)
		}
	}
	payload.WorkspaceTokens = tokens
	if access != nil {
		payload.WorkspaceAccess = make([]*modelsv2.UpdateTeamWorkspaceAccessItems0, 0, len(access))
		for _, entry := range access {
			payload.WorkspaceAccess = append(payload.WorkspaceAccess, &modelsv2.UpdateTeamWorkspaceAccessItems0{
				WorkspaceToken: entry.WorkspaceToken.ValueStringPointer(),
				Role:           entry.Role.ValueStringPointer(),
			})
		}
	}
}
