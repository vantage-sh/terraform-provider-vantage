package vantage

import (
	"context"
	"errors"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	generated "github.com/vantage-sh/terraform-provider-vantage/vantage/resource_team_managed_account_access"
	modelsv2 "github.com/vantage-sh/vantage-go/vantagev2/models"
	teamsv2 "github.com/vantage-sh/vantage-go/vantagev2/vantage/teams"
)

var (
	_ resource.Resource                = (*TeamManagedAccountAccessResource)(nil)
	_ resource.ResourceWithConfigure   = (*TeamManagedAccountAccessResource)(nil)
	_ resource.ResourceWithImportState = (*TeamManagedAccountAccessResource)(nil)
)

type TeamManagedAccountAccessResource struct {
	client *Client
}

type teamManagedAccountAccessModel struct {
	generated.TeamManagedAccountAccessModel
	Id types.String `tfsdk:"id"`
}

func NewTeamManagedAccountAccessResource() resource.Resource {
	return &TeamManagedAccountAccessResource{}
}

func (r *TeamManagedAccountAccessResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_team_managed_account_access"
}

func (r *TeamManagedAccountAccessResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	s := generated.TeamManagedAccountAccessResourceSchema(ctx)
	s.MarkdownDescription = "Manages a Team's explicit access to a Managed Account. Deleting this resource resets the access setting. Requires an MSP account and permission to manage integrations."
	s.Attributes["team_token"] = schema.StringAttribute{
		Required:            true,
		MarkdownDescription: "The Team token.",
		PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
		Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
	}
	accountToken := s.Attributes["managed_account_token"].(schema.StringAttribute)
	accountToken.PlanModifiers = []planmodifier.String{stringplanmodifier.RequiresReplace()}
	accountToken.Validators = []validator.String{stringvalidator.LengthAtLeast(1)}
	s.Attributes["managed_account_token"] = accountToken
	s.Attributes["id"] = schema.StringAttribute{
		Computed:            true,
		MarkdownDescription: "The Team and Managed Account tokens, separated by a slash.",
		PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
	}
	resp.Schema = s
}

func (r *TeamManagedAccountAccessResource) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if req.ProviderData != nil {
		r.client = req.ProviderData.(*Client)
	}
}

func (r *TeamManagedAccountAccessResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data teamManagedAccountAccessModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	params := teamsv2.NewAddTeamManagedAccountParamsWithContext(ctx).WithTeamToken(data.TeamToken.ValueString()).
		WithAddTeamManagedAccount(&modelsv2.AddTeamManagedAccount{
			ManagedAccountToken: data.ManagedAccountToken.ValueStringPointer(),
			Access:              data.Access.ValueStringPointer(),
		})
	out, err := r.client.V2.Teams.AddTeamManagedAccount(params, r.client.Auth)
	if err != nil {
		var conflict *teamsv2.AddTeamManagedAccountConflict
		if errors.As(err, &conflict) {
			resp.Diagnostics.AddError("Team Managed Account Access Already Exists",
				"Import the existing access setting using the ID "+data.importID()+".")
		} else {
			handleError("Create Team Managed Account Access", &resp.Diagnostics, err)
		}
		return
	}
	data.Access = types.StringValue(out.Payload.Access)
	data.Id = types.StringValue(data.importID())
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *TeamManagedAccountAccessResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data teamManagedAccountAccessModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	accounts, err := fetchTeamManagedAccounts(ctx, r.client, data.TeamToken.ValueString())
	if err != nil {
		var notFound *teamsv2.GetTeamManagedAccountsNotFound
		if errors.As(err, &notFound) {
			resp.State.RemoveResource(ctx)
			return
		}
		handleError("Read Team Managed Account Access", &resp.Diagnostics, err)
		return
	}

	for _, account := range accounts {
		if account.ManagedAccountToken == data.ManagedAccountToken.ValueString() {
			data.Access = types.StringValue(account.Access)
			data.Id = types.StringValue(data.importID())
			resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
			return
		}
	}
	resp.State.RemoveResource(ctx)
}

func (r *TeamManagedAccountAccessResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data teamManagedAccountAccessModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	params := teamsv2.NewUpdateTeamManagedAccountParamsWithContext(ctx).WithTeamToken(data.TeamToken.ValueString()).
		WithManagedAccountToken(data.ManagedAccountToken.ValueString()).
		WithUpdateTeamManagedAccount(&modelsv2.UpdateTeamManagedAccount{Access: data.Access.ValueStringPointer()})
	out, err := r.client.V2.Teams.UpdateTeamManagedAccount(params, r.client.Auth)
	if err != nil {
		handleError("Update Team Managed Account Access", &resp.Diagnostics, err)
		return
	}
	data.Access = types.StringValue(out.Payload.Access)
	data.Id = types.StringValue(data.importID())
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *TeamManagedAccountAccessResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data teamManagedAccountAccessModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	params := teamsv2.NewRemoveTeamManagedAccountParamsWithContext(ctx).WithTeamToken(data.TeamToken.ValueString()).
		WithManagedAccountToken(data.ManagedAccountToken.ValueString())
	_, err := r.client.V2.Teams.RemoveTeamManagedAccount(params, r.client.Auth)
	var notFound *teamsv2.RemoveTeamManagedAccountNotFound
	if err != nil && !errors.As(err, &notFound) {
		handleError("Delete Team Managed Account Access", &resp.Diagnostics, err)
	}
}

func (r *TeamManagedAccountAccessResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	teamToken, accountToken, found := strings.Cut(req.ID, "/")
	if !found || teamToken == "" || accountToken == "" || strings.Contains(accountToken, "/") {
		resp.Diagnostics.AddError("Invalid Import ID", "Expected <team_token>/<managed_account_token>.")
		return
	}

	data := teamManagedAccountAccessModel{
		TeamManagedAccountAccessModel: generated.TeamManagedAccountAccessModel{
			TeamToken:           types.StringValue(teamToken),
			ManagedAccountToken: types.StringValue(accountToken),
		},
		Id: types.StringValue(req.ID),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (m teamManagedAccountAccessModel) importID() string {
	return m.TeamToken.ValueString() + "/" + m.ManagedAccountToken.ValueString()
}
