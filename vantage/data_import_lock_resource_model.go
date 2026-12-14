package vantage

import (
	"time"

	"github.com/go-openapi/strfmt"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/vantage-sh/terraform-provider-vantage/vantage/resource_data_import_lock"
	modelsv2 "github.com/vantage-sh/vantage-go/vantagev2/models"
)

type dataImportLockModel resource_data_import_lock.DataImportLockModel

func (m *dataImportLockModel) applyPayload(payload *modelsv2.DataImportLock) diag.Diagnostics {
	var diags diag.Diagnostics
	if payload == nil {
		diags.AddError("Empty Data Import Lock response", "The API returned an empty DataImportLock.")
		return diags
	}

	m.Token = types.StringValue(payload.Token)
	m.Id = types.StringValue(payload.Token)
	m.CostProvider = types.StringValue(payload.Provider)
	m.LockedUntil = types.StringValue(payload.LockedUntil)
	m.CreatedAt = types.StringValue(payload.CreatedAt)
	m.CreatedByToken = types.StringPointerValue(payload.CreatedByToken)
	return nil
}

func (m *dataImportLockModel) toCreate(diags *diag.Diagnostics) *modelsv2.CreateDataImportLock {
	lockedUntil, ok := lockMonth(m.LockedUntil, diags)
	if !ok {
		return nil
	}
	return &modelsv2.CreateDataImportLock{
		Provider:    m.CostProvider.ValueStringPointer(),
		LockedUntil: lockedUntil,
	}
}

func (m *dataImportLockModel) toUpdate(diags *diag.Diagnostics) *modelsv2.UpdateDataImportLock {
	lockedUntil, ok := lockMonth(m.LockedUntil, diags)
	if !ok {
		return nil
	}
	return &modelsv2.UpdateDataImportLock{LockedUntil: lockedUntil}
}

// lockMonth accepts the first day of a billing month. The API stores that
// calendar month, so a later day would come back as the first and drift.
func lockMonth(value types.String, diags *diag.Diagnostics) (*strfmt.Date, bool) {
	if value.IsUnknown() {
		return nil, false
	}
	if value.IsNull() || value.ValueString() == "" {
		diags.AddAttributeError(
			path.Root("locked_until"),
			"Missing locked_until",
			"Set locked_until to the first day of a billing month (YYYY-MM-DD).",
		)
		return nil, false
	}

	date, ok := parsePeriodDate(value, "locked_until", diags)
	if !ok {
		return nil, false
	}
	if time.Time(*date).Day() != 1 {
		diags.AddAttributeError(
			path.Root("locked_until"),
			"Invalid locked_until",
			"locked_until must be the first day of the month, formatted YYYY-MM-DD.",
		)
		return nil, false
	}
	return date, true
}
