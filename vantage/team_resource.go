package vantage

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/vantage-sh/terraform-provider-vantage/vantage/planmodifiers"
	"github.com/vantage-sh/terraform-provider-vantage/vantage/resource_team"
	modelsv2 "github.com/vantage-sh/vantage-go/vantagev2/models"
	teamsv2 "github.com/vantage-sh/vantage-go/vantagev2/vantage/teams"
)

var (
	_ resource.Resource                 = (*TeamResource)(nil)
	_ resource.ResourceWithConfigure    = (*TeamResource)(nil)
	_ resource.ResourceWithImportState  = (*TeamResource)(nil)
	_ resource.ResourceWithUpgradeState = (*TeamResource)(nil)
)

type TeamResource struct {
	client *Client
}

// teamResourceModel matches the handwritten schema, using sets for member
// collections so API join order cannot fail apply.
type teamResourceModel struct {
	DefaultDashboardToken types.String `tfsdk:"default_dashboard_token"`
	Description           types.String `tfsdk:"description"`
	Id                    types.String `tfsdk:"id"`
	Name                  types.String `tfsdk:"name"`
	Role                  types.String `tfsdk:"role"`
	Token                 types.String `tfsdk:"token"`
	UserEmails            types.Set    `tfsdk:"user_emails"`
	UserTokens            types.Set    `tfsdk:"user_tokens"`
	WorkspaceTokens       types.Set    `tfsdk:"workspace_tokens"`
	WorkspaceAccess       types.Set    `tfsdk:"workspace_access"`
}

func NewTeamResource() resource.Resource {
	return &TeamResource{}
}

func (r *TeamResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_team"
}

func (r TeamResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = teamResourceSchemaV1(ctx)
}

// UpgradeState converts prior schema versions to the current schema version.
func (r TeamResource) UpgradeState(ctx context.Context) map[int64]resource.StateUpgrader {
	return map[int64]resource.StateUpgrader{
		// v0 stored user_emails, user_tokens, and workspace_tokens as lists.
		0: {
			PriorSchema:   teamResourcePriorSchemaV0(ctx),
			StateUpgrader: upgradeTeamStateV0toV1,
		},
	}
}

// teamResourceSchemaV1 is the current team resource schema (schema version 1).
// Member collections are sets so API join order cannot fail apply.
func teamResourceSchemaV1(ctx context.Context) schema.Schema {
	s := resource_team.TeamResourceSchema(ctx)
	s.Version = 1
	s.Attributes["default_dashboard_token"] = schema.StringAttribute{
		Optional:            true,
		Computed:            true,
		Description:         "The token of the dashboard to use as the default for the Team.",
		MarkdownDescription: "The token of the dashboard to use as the default for the Team.",
		PlanModifiers: []planmodifier.String{
			planmodifiers.NullableString(),
		},
	}
	s.Attributes["token"] = schema.StringAttribute{
		Computed:            true,
		Description:         "The token of the Team",
		MarkdownDescription: "The token of the Team",
		PlanModifiers: []planmodifier.String{
			stringplanmodifier.UseStateForUnknown(),
		},
	}
	s.Attributes["user_emails"] = schema.SetAttribute{
		ElementType:         types.StringType,
		Optional:            true,
		Computed:            true,
		Description:         "The User emails to associate to the Team.",
		MarkdownDescription: "The User emails to associate to the Team.",
	}
	s.Attributes["user_tokens"] = schema.SetAttribute{
		ElementType:         types.StringType,
		Optional:            true,
		Computed:            true,
		Description:         "The User tokens to associate to the Team.",
		MarkdownDescription: "The User tokens to associate to the Team.",
	}
	s.Attributes["workspace_tokens"] = schema.SetAttribute{
		ElementType:         types.StringType,
		Optional:            true,
		Computed:            true,
		Description:         "Workspace tokens to associate to the Team. Conflicts with workspace_access. New associations default to editor; retained Workspaces keep their roles.",
		MarkdownDescription: "Workspace tokens to associate to the Team. Conflicts with workspace_access. New associations default to editor; retained Workspaces keep their roles.",
		Validators:          []validator.Set{setvalidator.ConflictsWith(path.MatchRoot("workspace_access"))},
	}
	generatedAccess := s.Attributes["workspace_access"].(schema.ListNestedAttribute)
	s.Attributes["workspace_access"] = schema.SetNestedAttribute{
		Optional:            true,
		Computed:            true,
		Description:         "Workspace access for the Team. Replaces all associations; use an empty set to clear. Conflicts with workspace_tokens. Omit to preserve existing access.",
		MarkdownDescription: "Workspace access for the Team. Replaces all associations; use an empty set to clear. Conflicts with workspace_tokens. Omit to preserve existing access.",
		NestedObject:        schema.NestedAttributeObject{Attributes: generatedAccess.NestedObject.Attributes},
		Validators:          []validator.Set{setvalidator.ConflictsWith(path.MatchRoot("workspace_tokens"))},
	}
	return s
}

func (r TeamResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data, config *teamResourceModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)

	if resp.Diagnostics.HasError() {
		return
	}

	params := teamsv2.NewCreateTeamParams()

	var userTokens []types.String
	if !data.UserTokens.IsNull() && !data.UserTokens.IsUnknown() {
		userTokens = make([]types.String, 0, len(data.UserTokens.Elements()))
		resp.Diagnostics.Append(data.UserTokens.ElementsAs(ctx, &userTokens, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	var userEmails []types.String
	if !data.UserEmails.IsNull() && !data.UserEmails.IsUnknown() {
		userEmails = make([]types.String, 0, len(data.UserEmails.Elements()))
		resp.Diagnostics.Append(data.UserEmails.ElementsAs(ctx, &userEmails, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	rt := &modelsv2.CreateTeam{
		Name:                  data.Name.ValueStringPointer(),
		Description:           data.Description.ValueStringPointer(),
		DefaultDashboardToken: nullableStringPointer(data.DefaultDashboardToken),
		UserTokens:            fromStringsValue(userTokens),
		UserEmails:            fromStringsValue(userEmails),
		Role:                  data.Role.ValueString(),
	}

	data.setCreateWorkspacePayload(ctx, config, rt, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	params.WithCreateTeam(rt)
	out, err := r.client.V2.Teams.CreateTeam(params, r.client.Auth)
	if err != nil {
		if e, ok := err.(*teamsv2.CreateTeamBadRequest); ok {
			handleBadRequest("Create Team Resource", &resp.Diagnostics, e.GetPayload())
			return
		}

		handleError("Create Team Resource", &resp.Diagnostics, err)
		return
	}

	data.Token = types.StringValue(out.Payload.Token)
	data.Id = types.StringValue(out.Payload.Token)
	data.Name = types.StringValue(out.Payload.Name)
	setDescriptionFromPayload(&data.Description, out.Payload.Description)
	if out.Payload.DefaultDashboardToken != nil {
		data.DefaultDashboardToken = types.StringValue(*out.Payload.DefaultDashboardToken)
	} else {
		data.DefaultDashboardToken = types.StringValue("")
	}

	// Role is not returned by API, set default if unknown
	if data.Role.IsNull() || data.Role.IsUnknown() {
		data.Role = types.StringValue("editor")
	}
	if out.Payload.WorkspaceTokens != nil {
		workspaceTokensValue, diag := types.SetValueFrom(ctx, types.StringType, out.Payload.WorkspaceTokens)
		if diag.HasError() {
			resp.Diagnostics.Append(diag...)
			return
		}
		data.WorkspaceTokens = workspaceTokensValue
	}

	if out.Payload.UserTokens != nil {
		userTokensValue, diag := types.SetValueFrom(ctx, types.StringType, out.Payload.UserTokens)
		if diag.HasError() {
			resp.Diagnostics.Append(diag...)
			return
		}
		data.UserTokens = userTokensValue
	}

	if out.Payload.UserEmails != nil {
		userEmailsValue, diag := types.SetValueFrom(ctx, types.StringType, out.Payload.UserEmails)
		if diag.HasError() {
			resp.Diagnostics.Append(diag...)
			return
		}
		data.UserEmails = userEmailsValue
	}

	data.WorkspaceAccess = teamWorkspaceAccessFromAPI(ctx, out.Payload.WorkspaceAccess, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r TeamResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state *teamResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	params := teamsv2.NewGetTeamParams()
	params.SetTeamToken(state.Token.ValueString())
	out, err := r.client.V2.Teams.GetTeam(params, r.client.Auth)
	if err != nil {
		if _, ok := err.(*teamsv2.GetTeamNotFound); ok {
			resp.State.RemoveResource(ctx)
			return
		}

		handleError("Get Team Resource", &resp.Diagnostics, err)
		return
	}

	state.Token = types.StringValue(out.Payload.Token)
	state.Id = types.StringValue(out.Payload.Token)
	state.Name = types.StringValue(out.Payload.Name)
	setDescriptionFromPayload(&state.Description, out.Payload.Description)
	if out.Payload.DefaultDashboardToken != nil {
		state.DefaultDashboardToken = types.StringValue(*out.Payload.DefaultDashboardToken)
	} else {
		state.DefaultDashboardToken = types.StringValue("")
	}

	userTokens, diag := types.SetValueFrom(ctx, types.StringType, out.Payload.UserTokens)
	if diag.HasError() {
		resp.Diagnostics.Append(diag...)
		return
	}
	state.UserTokens = userTokens

	userEmails, diag := types.SetValueFrom(ctx, types.StringType, out.Payload.UserEmails)
	if diag.HasError() {
		resp.Diagnostics.Append(diag...)
		return
	}
	state.UserEmails = userEmails

	workspaceTokensValue, diag := types.SetValueFrom(ctx, types.StringType, out.Payload.WorkspaceTokens)
	if diag.HasError() {
		resp.Diagnostics.Append(diag...)
		return
	}
	state.WorkspaceTokens = workspaceTokensValue

	// Role is not returned by the API, so preserve the create/update default
	// when initializing state during import.
	if state.Role.IsNull() || state.Role.IsUnknown() {
		state.Role = types.StringValue("editor")
	}

	state.WorkspaceAccess = teamWorkspaceAccessFromAPI(ctx, out.Payload.WorkspaceAccess, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r TeamResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Set BOTH id and token from the provided ID
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), types.StringValue(req.ID))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("token"), types.StringValue(req.ID))...)
}

func (r TeamResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, config, state *teamResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	params := teamsv2.NewUpdateTeamParams()
	params.WithTeamToken(data.Token.ValueString())

	userTokens := []string{}
	userEmails := []string{}

	userTokensConfigured := !config.UserTokens.IsNull() && !config.UserTokens.IsUnknown()
	userEmailsConfigured := !config.UserEmails.IsNull() && !config.UserEmails.IsUnknown()
	userTokensNonEmpty := userTokensConfigured && len(config.UserTokens.Elements()) > 0
	userEmailsNonEmpty := userEmailsConfigured && len(config.UserEmails.Elements()) > 0

	// The API accepts user_tokens or user_emails, but rejects requests that
	// contain both as non-empty arrays. Read populates both computed fields, so
	// use config to preserve the identifier type selected by the practitioner.
	// Imported teams have neither field in config; prefer tokens for them.
	switch {
	case userTokensNonEmpty && userEmailsNonEmpty:
		resp.Diagnostics.AddError(
			"Conflicting Team Members",
			"user_tokens and user_emails cannot both be non-empty.",
		)
		return
	case userTokensNonEmpty, userTokensConfigured && !userEmailsNonEmpty:
		if !data.UserTokens.IsNull() && !data.UserTokens.IsUnknown() {
			resp.Diagnostics.Append(data.UserTokens.ElementsAs(ctx, &userTokens, false)...)
		}
	case userEmailsNonEmpty, userEmailsConfigured:
		if !data.UserEmails.IsNull() && !data.UserEmails.IsUnknown() {
			resp.Diagnostics.Append(data.UserEmails.ElementsAs(ctx, &userEmails, false)...)
		}
	default:
		if !state.UserTokens.IsNull() && !state.UserTokens.IsUnknown() {
			resp.Diagnostics.Append(state.UserTokens.ElementsAs(ctx, &userTokens, false)...)
		}
	}
	if resp.Diagnostics.HasError() {
		return
	}

	model := &modelsv2.UpdateTeam{
		Name:                  data.Name.ValueString(),
		Description:           data.Description.ValueStringPointer(),
		DefaultDashboardToken: nullableStringPointer(data.DefaultDashboardToken),
		UserTokens:            userTokens,
		UserEmails:            userEmails,
	}

	data.setUpdateWorkspacePayload(ctx, config, state, model, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	params.WithUpdateTeam(model)
	out, err := r.client.V2.Teams.UpdateTeam(params, r.client.Auth)
	if err != nil {
		handleError("Update Team Resource", &resp.Diagnostics, err)
		return
	}

	data.Name = types.StringValue(out.Payload.Name)
	setDescriptionFromPayload(&data.Description, out.Payload.Description)
	if out.Payload.DefaultDashboardToken != nil {
		data.DefaultDashboardToken = types.StringValue(*out.Payload.DefaultDashboardToken)
	} else {
		data.DefaultDashboardToken = types.StringValue("")
	}

	// Role is not returned by API, set default if unknown
	if data.Role.IsNull() || data.Role.IsUnknown() {
		data.Role = types.StringValue("editor")
	}

	workspaceTokensValue, diag := types.SetValueFrom(ctx, types.StringType, out.Payload.WorkspaceTokens)
	if diag.HasError() {
		resp.Diagnostics.Append(diag...)
		return
	}
	data.WorkspaceTokens = workspaceTokensValue

	userTokensValue, diag := types.SetValueFrom(ctx, types.StringType, out.Payload.UserTokens)
	if diag.HasError() {
		resp.Diagnostics.Append(diag...)
		return
	}
	data.UserTokens = userTokensValue

	userEmailsValue, diag := types.SetValueFrom(ctx, types.StringType, out.Payload.UserEmails)
	if diag.HasError() {
		resp.Diagnostics.Append(diag...)
		return
	}
	data.UserEmails = userEmailsValue
	data.Id = types.StringValue(out.Payload.Token)
	data.WorkspaceAccess = teamWorkspaceAccessFromAPI(ctx, out.Payload.WorkspaceAccess, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r TeamResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state *teamResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	params := teamsv2.NewDeleteTeamParams()
	params.SetTeamToken(state.Token.ValueString())
	_, err := r.client.V2.Teams.DeleteTeam(params, r.client.Auth)
	if err != nil {
		handleError("Delete Team Resource", &resp.Diagnostics, err)
	}
}

// Configure adds the provider configured client to the data source.
func (r *TeamResource) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	r.client = req.ProviderData.(*Client)
}

// nullableStringPointer returns a *string suitable for nullable API fields that
// serialize nil as JSON null (no omitempty). Empty string is treated as nil.
func nullableStringPointer(s types.String) *string {
	if s.IsNull() || s.IsUnknown() || s.ValueString() == "" {
		return nil
	}
	return s.ValueStringPointer()
}

// nullableStringFromAPI maps a nullable API string into Terraform state using ""
// when the API returns null, matching planmodifiers.NullableString clear semantics.
func nullableStringFromAPI(v *string) types.String {
	if v == nil {
		return types.StringValue("")
	}
	return types.StringValue(*v)
}

// setDescriptionFromPayload handles the description field from API responses.
// If the API returns a non-nil description, it sets the field to that value.
// If the API returns nil and the field was unknown, it sets the field to null.
// Otherwise, the existing value is preserved.
func setDescriptionFromPayload(desc *types.String, apiDescription *string) {
	if apiDescription != nil {
		*desc = types.StringValue(*apiDescription)
	} else if desc.IsUnknown() {
		*desc = types.StringNull()
	}
}
