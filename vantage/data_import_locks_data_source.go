package vantage

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/vantage-sh/terraform-provider-vantage/vantage/datasource_data_import_locks"
	integrationsv2 "github.com/vantage-sh/vantage-go/vantagev2/vantage/integrations"
)

var (
	_ datasource.DataSource              = (*dataImportLocksDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*dataImportLocksDataSource)(nil)
)

func NewDataImportLocksDataSource() datasource.DataSource {
	return &dataImportLocksDataSource{}
}

type dataImportLocksDataSource struct {
	client *Client
}

func (d *dataImportLocksDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	d.client = req.ProviderData.(*Client)
}

func (d *dataImportLocksDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_data_import_locks"
}

func (d *dataImportLocksDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_data_import_locks.DataImportLocksDataSourceSchema(ctx)
	s.MarkdownDescription = "Returns Data Import Locks (month locks) for the current account. " +
		"Reads require a token that can manage integration settings."
	resp.Schema = s
}

func (d *dataImportLocksDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data datasource_data_import_locks.DataImportLocksModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	limit := int32(1000)
	params := integrationsv2.NewGetDataImportLocksParams().WithLimit(&limit)
	out, err := d.client.V2.Integrations.GetDataImportLocks(params, d.client.Auth)
	if err != nil {
		handleDataImportLockError("Read Data Import Locks", &resp.Diagnostics, err)
		return
	}
	if out.Payload == nil {
		resp.Diagnostics.AddError("Empty Data Import Locks response", "The API returned an empty DataImportLocks list.")
		return
	}

	locks := make([]attr.Value, 0, len(out.Payload.DataImportLocks))
	for _, lock := range out.Payload.DataImportLocks {
		var model dataImportLockModel
		resp.Diagnostics.Append(model.applyPayload(lock)...)
		if resp.Diagnostics.HasError() {
			return
		}
		value, valueDiags := dataImportLockListValue(ctx, model)
		resp.Diagnostics.Append(valueDiags...)
		if resp.Diagnostics.HasError() {
			return
		}
		locks = append(locks, value)
	}

	list, listDiags := types.ListValue(datasource_data_import_locks.DataImportLocksValue{}.Type(ctx), locks)
	resp.Diagnostics.Append(listDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.DataImportLocks = list
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func dataImportLockListValue(ctx context.Context, model dataImportLockModel) (attr.Value, diag.Diagnostics) {
	return datasource_data_import_locks.NewDataImportLocksValue(
		datasource_data_import_locks.DataImportLocksValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"cost_provider":    model.CostProvider,
			"created_at":       model.CreatedAt,
			"created_by_token": model.CreatedByToken,
			"id":               model.Id,
			"locked_until":     model.LockedUntil,
			"token":            model.Token,
		},
	)
}
