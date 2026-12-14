package vantage

import (
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	modelsv2 "github.com/vantage-sh/vantage-go/vantagev2/models"
)

func TestDataImportLockModel_applyAndWrite(t *testing.T) {
	createdBy := "usr_1234"
	var model dataImportLockModel
	diags := model.applyPayload(&modelsv2.DataImportLock{
		Token:          "etl_lck_1234",
		Provider:       "aws",
		LockedUntil:    "2026-08-01",
		CreatedAt:      "2026-10-01T00:00:00Z",
		CreatedByToken: &createdBy,
	})
	if diags.HasError() {
		t.Fatalf("applyPayload: %v", diags)
	}
	if model.Token.ValueString() != "etl_lck_1234" || model.Id.ValueString() != "etl_lck_1234" {
		t.Fatalf("token/id = %s/%s", model.Token.ValueString(), model.Id.ValueString())
	}
	if model.CostProvider.ValueString() != "aws" || model.LockedUntil.ValueString() != "2026-08-01" {
		t.Fatalf("provider/locked_until = %s/%s", model.CostProvider.ValueString(), model.LockedUntil.ValueString())
	}
	if model.CreatedByToken.ValueString() != createdBy {
		t.Fatalf("created_by_token = %s", model.CreatedByToken.ValueString())
	}

	var writeDiags diag.Diagnostics
	created := model.toCreate(&writeDiags)
	if writeDiags.HasError() || created == nil || created.Provider == nil || *created.Provider != "aws" {
		t.Fatalf("toCreate provider: %+v diags=%v", created, writeDiags)
	}
	if created.LockedUntil == nil || time.Time(*created.LockedUntil).Format("2006-01-02") != "2026-08-01" {
		t.Fatalf("toCreate locked_until = %v", created.LockedUntil)
	}

	updated := model.toUpdate(&writeDiags)
	if writeDiags.HasError() || updated == nil || updated.LockedUntil == nil {
		t.Fatalf("toUpdate: %+v diags=%v", updated, writeDiags)
	}
	if time.Time(*updated.LockedUntil).Format("2006-01-02") != "2026-08-01" {
		t.Fatalf("toUpdate locked_until = %s", time.Time(*updated.LockedUntil).Format("2006-01-02"))
	}
}

func TestDataImportLockModel_nilCreatedByClearsState(t *testing.T) {
	var model dataImportLockModel
	model.CreatedByToken = types.StringValue("usr_stale")
	diags := model.applyPayload(&modelsv2.DataImportLock{
		Token:       "etl_lck_1234",
		Provider:    "aws",
		LockedUntil: "2026-08-01",
		CreatedAt:   "2026-10-01T00:00:00Z",
	})
	if diags.HasError() {
		t.Fatalf("applyPayload: %v", diags)
	}
	if !model.CreatedByToken.IsNull() {
		t.Fatalf("created_by_token = %s, want null", model.CreatedByToken.ValueString())
	}
}

func TestDataImportLockModel_rejectsPartialMonth(t *testing.T) {
	model := dataImportLockModel{
		CostProvider: types.StringValue("aws"),
		LockedUntil:  types.StringValue("2026-08-15"),
	}
	var diags diag.Diagnostics
	if model.toCreate(&diags) != nil || !diags.HasError() {
		t.Fatal("expected locked_until validation to fail")
	}
}

func TestDataImportLockModel_rejectsNonDate(t *testing.T) {
	model := dataImportLockModel{
		CostProvider: types.StringValue("aws"),
		LockedUntil:  types.StringValue("next-month"),
	}
	var diags diag.Diagnostics
	if model.toUpdate(&diags) != nil || !diags.HasError() {
		t.Fatal("expected locked_until parsing to fail")
	}
}

func TestDataImportLockModel_emptyPayload(t *testing.T) {
	var model dataImportLockModel
	if diags := model.applyPayload(nil); !diags.HasError() {
		t.Fatal("expected an error for an empty payload")
	}
}
