package vantage

import (
	"cmp"
	"context"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	generated "github.com/vantage-sh/terraform-provider-vantage/vantage/datasource_team_managed_accounts"
	modelsv2 "github.com/vantage-sh/vantage-go/vantagev2/models"
)

var (
	_ datasource.DataSource              = (*teamManagedAccountsDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*teamManagedAccountsDataSource)(nil)
)

type teamManagedAccountsDataSource struct {
	client *Client
}

func NewTeamManagedAccountsDataSource() datasource.DataSource {
	return &teamManagedAccountsDataSource{}
}

func (d *teamManagedAccountsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_team_managed_accounts"
}

func (d *teamManagedAccountsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := generated.TeamManagedAccountsDataSourceSchema(ctx)
	s.MarkdownDescription = "Lists explicit Managed Account access settings for a Team. Requires an MSP account and permission to manage integrations."
	s.Attributes["team_token"] = schema.StringAttribute{
		Required:            true,
		MarkdownDescription: "The Team token.",
	}
	resp.Schema = s
}

func (d *teamManagedAccountsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if req.ProviderData != nil {
		d.client = req.ProviderData.(*Client)
	}
}

func (d *teamManagedAccountsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data generated.TeamManagedAccountsModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	accounts, err := fetchTeamManagedAccounts(ctx, d.client, data.TeamToken.ValueString())
	if err != nil {
		handleError("List Team Managed Account Access", &resp.Diagnostics, err)
		return
	}

	slices.SortFunc(accounts, func(a, b *modelsv2.TeamManagedAccount) int {
		return cmp.Compare(a.ManagedAccountToken, b.ManagedAccountToken)
	})
	object := generated.ManagedAccountsValue{}
	attrTypes := object.AttributeTypes(ctx)
	entries := make([]attr.Value, 0, len(accounts))
	for _, account := range accounts {
		entry, diags := generated.NewManagedAccountsValue(attrTypes, map[string]attr.Value{
			"access":                types.StringValue(account.Access),
			"created_at":            types.StringValue(account.CreatedAt),
			"managed_account_token": types.StringValue(account.ManagedAccountToken),
			"name":                  types.StringValue(account.Name),
		})
		resp.Diagnostics.Append(diags...)
		entries = append(entries, entry)
	}
	if resp.Diagnostics.HasError() {
		return
	}
	values, diags := types.ListValue(object.Type(ctx), entries)
	resp.Diagnostics.Append(diags...)
	if !resp.Diagnostics.HasError() {
		data.ManagedAccounts = values
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	}
}
