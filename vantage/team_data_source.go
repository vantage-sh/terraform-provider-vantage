package vantage

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &teamsDataSource{}
	_ datasource.DataSourceWithConfigure = &teamsDataSource{}
)

func NewTeamsDataSource() datasource.DataSource {
	return &teamsDataSource{}
}

type teamDataSourceModel struct {
	Token                 types.String `tfsdk:"token"`
	Name                  types.String `tfsdk:"name"`
	Description           types.String `tfsdk:"description"`
	DefaultDashboardToken types.String `tfsdk:"default_dashboard_token"`
	WorkspaceTokens       types.Set    `tfsdk:"workspace_tokens"`
	WorkspaceAccess       types.Set    `tfsdk:"workspace_access"`
	UserTokens            types.Set    `tfsdk:"user_tokens"`
	UserEmails            types.Set    `tfsdk:"user_emails"`
}

type teamsDataSourceModel struct {
	Teams []teamDataSourceModel `tfsdk:"teams"`
}

type teamsDataSource struct {
	client *Client
}

// Configure implements datasource.DataSourceWithConfigure.
func (d *teamsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	d.client = req.ProviderData.(*Client)
}

// Metadata implements datasource.DataSource.
func (d *teamsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_teams"
}

// Read implements datasource.DataSource.
func (d *teamsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state teamsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	allTeams, err := fetchTeams(ctx, d.client)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Get Vantage Teams",
			err.Error(),
		)
		return
	}

	teams := make([]teamDataSourceModel, 0, len(allTeams))
	for _, team := range allTeams {
		var workspaceAccess map[string]string
		if len(team.WorkspaceTokens) > 0 {
			workspaceAccess, err = fetchTeamWorkspaceAccess(ctx, d.client, team.Token)
			if err != nil {
				handleError("Get Team Workspace Access", &resp.Diagnostics, err)
				return
			}
		}
		workspaceTokens, diag := types.SetValueFrom(ctx, types.StringType, team.WorkspaceTokens)
		if diag.HasError() {
			resp.Diagnostics.Append(diag...)
			return
		}

		userTokens, diag := types.SetValueFrom(ctx, types.StringType, team.UserTokens)
		if diag.HasError() {
			resp.Diagnostics.Append(diag...)
			return
		}

		userEmails, diag := types.SetValueFrom(ctx, types.StringType, team.UserEmails)
		if diag.HasError() {
			resp.Diagnostics.Append(diag...)
			return
		}

		teams = append(teams, teamDataSourceModel{
			Token:                 types.StringValue(team.Token),
			Name:                  types.StringValue(team.Name),
			Description:           types.StringPointerValue(team.Description),
			DefaultDashboardToken: types.StringPointerValue(team.DefaultDashboardToken),
			WorkspaceTokens:       workspaceTokens,
			WorkspaceAccess:       teamWorkspaceAccessFromAPI(ctx, workspaceAccess, &resp.Diagnostics),
			UserTokens:            userTokens,
			UserEmails:            userEmails,
		})
	}

	state.Teams = teams
	diags := resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

// Schema implements datasource.DataSource.
func (d *teamsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Attributes: map[string]schema.Attribute{
			"teams": schema.ListNestedAttribute{
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"token": schema.StringAttribute{
							Computed: true,
						},
						"name": schema.StringAttribute{
							Computed: true,
						},
						"description": schema.StringAttribute{
							Computed: true,
						},
						"default_dashboard_token": schema.StringAttribute{
							Computed: true,
						},
						"workspace_access": schema.SetNestedAttribute{
							Computed: true,
							NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
								"workspace_token": schema.StringAttribute{Computed: true},
								"role":            schema.StringAttribute{Computed: true},
							}},
						},
						"workspace_tokens": schema.SetAttribute{
							ElementType: types.StringType,
							Computed:    true,
						},
						"user_tokens": schema.SetAttribute{
							ElementType: types.StringType,
							Computed:    true,
						},
						"user_emails": schema.SetAttribute{
							ElementType: types.StringType,
							Computed:    true,
						},
					},
				},
				Computed: true,
			},
		},
	}
}
