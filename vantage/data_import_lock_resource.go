package vantage

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/vantage-sh/terraform-provider-vantage/vantage/resource_data_import_lock"
	modelsv2 "github.com/vantage-sh/vantage-go/vantagev2/models"
	integrationsv2 "github.com/vantage-sh/vantage-go/vantagev2/vantage/integrations"
)

var (
	_ resource.Resource                   = (*dataImportLockResource)(nil)
	_ resource.ResourceWithConfigure      = (*dataImportLockResource)(nil)
	_ resource.ResourceWithImportState    = (*dataImportLockResource)(nil)
	_ resource.ResourceWithValidateConfig = (*dataImportLockResource)(nil)
)

func NewDataImportLockResource() resource.Resource {
	return &dataImportLockResource{}
}

type dataImportLockResource struct {
	client *Client
}

func (r *dataImportLockResource) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	r.client = req.ProviderData.(*Client)
}

func (r *dataImportLockResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_data_import_lock"
}

func (r *dataImportLockResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	s := resource_data_import_lock.DataImportLockResourceSchema(ctx)
	s.MarkdownDescription = "Manages a Data Import Lock (month lock) for one cost provider. " +
		"The lock keeps processed costs and Virtual Tag allocations unchanged through `locked_until`, including every earlier month. " +
		"An account has one lock per provider. Import an existing lock instead of creating a second resource for that provider. " +
		"Creating, updating, and deleting require a user API token for an Organization Owner or Integration Owner. " +
		"Destroying the resource removes the lock and does not reprocess data."

	attrs := s.GetAttributes()
	s.Attributes["cost_provider"] = schema.StringAttribute{
		Required:            true,
		Description:         attrs["cost_provider"].GetDescription(),
		MarkdownDescription: attrs["cost_provider"].GetMarkdownDescription(),
		PlanModifiers: []planmodifier.String{
			stringplanmodifier.RequiresReplace(),
		},
	}
	s.Attributes["token"] = schema.StringAttribute{
		Computed:            true,
		Description:         attrs["token"].GetDescription(),
		MarkdownDescription: attrs["token"].GetMarkdownDescription(),
		PlanModifiers: []planmodifier.String{
			stringplanmodifier.UseStateForUnknown(),
		},
	}
	s.Attributes["id"] = schema.StringAttribute{
		Computed:            true,
		Description:         "Alias of token.",
		MarkdownDescription: "Alias of `token`.",
		PlanModifiers: []planmodifier.String{
			stringplanmodifier.UseStateForUnknown(),
		},
	}

	resp.Schema = s
}

func (r *dataImportLockResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data dataImportLockModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() || data.LockedUntil.IsUnknown() {
		return
	}
	lockMonth(data.LockedUntil, &resp.Diagnostics)
}

func (r *dataImportLockResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data dataImportLockModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	body := data.toCreate(&resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	locks, listDiags := listDataImportLocks(r.client)
	resp.Diagnostics.Append(listDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if existing := existingDataImportLock(locks, data.CostProvider.ValueString()); existing != nil {
		resp.Diagnostics.AddError(
			"Data import lock already exists",
			dataImportLockExistsMessage(data.CostProvider.ValueString(), existing, false),
		)
		return
	}

	params := integrationsv2.NewCreateDataImportLockParams().WithCreateDataImportLock(body)
	updated, created, err := r.client.V2.Integrations.CreateDataImportLock(params, r.client.Auth)
	if err != nil {
		handleDataImportLockError("Create Data Import Lock", &resp.Diagnostics, err)
		return
	}

	payload, adopted := createdDataImportLock(updated, created)
	if adopted {
		resp.Diagnostics.AddError(
			"Data import lock already exists",
			dataImportLockExistsMessage(data.CostProvider.ValueString(), payload, true),
		)
		return
	}
	if payload == nil {
		resp.Diagnostics.AddError("Empty Data Import Lock response", "The API returned an empty DataImportLock.")
		return
	}
	resp.Diagnostics.Append(data.applyPayload(payload)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *dataImportLockResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data dataImportLockModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	params := integrationsv2.NewGetDataImportLockParams().WithDataImportLockToken(data.Token.ValueString())
	out, err := r.client.V2.Integrations.GetDataImportLock(params, r.client.Auth)
	if err != nil {
		if _, ok := err.(*integrationsv2.GetDataImportLockNotFound); ok {
			resp.State.RemoveResource(ctx)
			return
		}
		handleDataImportLockError("Read Data Import Lock", &resp.Diagnostics, err)
		return
	}

	resp.Diagnostics.Append(data.applyPayload(out.Payload)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *dataImportLockResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data dataImportLockModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	body := data.toUpdate(&resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	params := integrationsv2.NewUpdateDataImportLockParams().
		WithDataImportLockToken(data.Token.ValueString()).
		WithUpdateDataImportLock(body)
	out, err := r.client.V2.Integrations.UpdateDataImportLock(params, r.client.Auth)
	if err != nil {
		handleDataImportLockError("Update Data Import Lock", &resp.Diagnostics, err)
		return
	}

	resp.Diagnostics.Append(data.applyPayload(out.Payload)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *dataImportLockResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data dataImportLockModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	params := integrationsv2.NewDeleteDataImportLockParams().WithDataImportLockToken(data.Token.ValueString())
	_, err := r.client.V2.Integrations.DeleteDataImportLock(params, r.client.Auth)
	if err != nil {
		if _, ok := err.(*integrationsv2.DeleteDataImportLockNotFound); ok {
			return
		}
		handleDataImportLockError("Delete Data Import Lock", &resp.Diagnostics, err)
	}
}

func (r *dataImportLockResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("token"), req, resp)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

func listDataImportLocks(client *Client) ([]*modelsv2.DataImportLock, diag.Diagnostics) {
	var diags diag.Diagnostics
	limit := int32(1000)
	params := integrationsv2.NewGetDataImportLocksParams().WithLimit(&limit)
	out, err := client.V2.Integrations.GetDataImportLocks(params, client.Auth)
	if err != nil {
		handleDataImportLockError("Read Data Import Locks", &diags, err)
		return nil, diags
	}
	if out == nil || out.Payload == nil {
		diags.AddError("Empty Data Import Locks response", "The API returned an empty DataImportLocks list.")
		return nil, diags
	}
	return out.Payload.DataImportLocks, diags
}

func existingDataImportLock(locks []*modelsv2.DataImportLock, provider string) *modelsv2.DataImportLock {
	for _, lock := range locks {
		if lock != nil && lock.Provider == provider {
			return lock
		}
	}
	return nil
}

// createdDataImportLock returns the lock from a 201 response. The second result
// is true when the API returned 200 and updated the provider's existing lock.
// That payload is the lock after the update, so the caller can name its token.
func createdDataImportLock(updated *integrationsv2.CreateDataImportLockOK, created *integrationsv2.CreateDataImportLockCreated) (*modelsv2.DataImportLock, bool) {
	if created != nil && created.Payload != nil {
		return created.Payload, false
	}
	if updated != nil && updated.Payload != nil {
		return updated.Payload, true
	}
	return nil, false
}

func dataImportLockExistsMessage(provider string, lock *modelsv2.DataImportLock, apiUpdated bool) string {
	token := ""
	lockedUntil := ""
	if lock != nil {
		if lock.Provider != "" {
			provider = lock.Provider
		}
		token = lock.Token
		lockedUntil = lock.LockedUntil
	}
	if apiUpdated {
		return fmt.Sprintf(
			"The API updated an existing lock for cost provider %q (%s) and set locked_until to %s. That lock is not in Terraform state. Import %s to manage it.",
			provider, token, lockedUntil, token,
		)
	}
	return fmt.Sprintf(
		"A lock for cost provider %q already exists (%s). Import that token instead of creating a new resource.",
		provider, token,
	)
}

func handleDataImportLockError(action string, diags *diag.Diagnostics, err error) {
	if payload, ok := dataImportLockErrorPayload(err); ok {
		message := "The API rejected the request."
		if payload != nil && len(payload.Errors) > 0 {
			message = strings.Join(payload.Errors, "\n")
		}
		diags.AddError("Unable to "+action, message)
		return
	}
	handleError(action, diags, err)
}

func dataImportLockErrorPayload(err error) (*modelsv2.Errors, bool) {
	switch e := err.(type) {
	case *integrationsv2.CreateDataImportLockBadRequest:
		return e.GetPayload(), true
	case *integrationsv2.CreateDataImportLockUnprocessableEntity:
		return e.GetPayload(), true
	case *integrationsv2.CreateDataImportLockForbidden:
		return e.GetPayload(), true
	case *integrationsv2.CreateDataImportLockNotFound:
		return e.GetPayload(), true
	case *integrationsv2.CreateDataImportLockServiceUnavailable:
		return e.GetPayload(), true
	case *integrationsv2.UpdateDataImportLockBadRequest:
		return e.GetPayload(), true
	case *integrationsv2.UpdateDataImportLockUnprocessableEntity:
		return e.GetPayload(), true
	case *integrationsv2.UpdateDataImportLockForbidden:
		return e.GetPayload(), true
	case *integrationsv2.UpdateDataImportLockNotFound:
		return e.GetPayload(), true
	case *integrationsv2.UpdateDataImportLockServiceUnavailable:
		return e.GetPayload(), true
	case *integrationsv2.GetDataImportLockForbidden:
		return e.GetPayload(), true
	case *integrationsv2.DeleteDataImportLockForbidden:
		return e.GetPayload(), true
	case *integrationsv2.GetDataImportLocksForbidden:
		return e.GetPayload(), true
	default:
		return nil, false
	}
}
