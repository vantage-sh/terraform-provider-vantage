package vantage

import (
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	modelsv2 "github.com/vantage-sh/vantage-go/vantagev2/models"
	integrationsv2 "github.com/vantage-sh/vantage-go/vantagev2/vantage/integrations"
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

func TestExistingDataImportLock(t *testing.T) {
	aws := &modelsv2.DataImportLock{Token: "etl_lck_aws", Provider: "aws"}
	gcp := &modelsv2.DataImportLock{Token: "etl_lck_gcp", Provider: "gcp"}
	if got := existingDataImportLock([]*modelsv2.DataImportLock{nil, gcp, aws}, "aws"); got != aws {
		t.Fatalf("existing aws lock = %#v", got)
	}
	if got := existingDataImportLock([]*modelsv2.DataImportLock{gcp}, "aws"); got != nil {
		t.Fatalf("missing aws lock = %#v", got)
	}
}

func TestCreatedDataImportLock(t *testing.T) {
	createdLock := &modelsv2.DataImportLock{Token: "etl_lck_new", Provider: "aws"}
	updatedLock := &modelsv2.DataImportLock{Token: "etl_lck_old", Provider: "aws", LockedUntil: "2026-08-01"}

	payload, adopted := createdDataImportLock(nil, &integrationsv2.CreateDataImportLockCreated{Payload: createdLock})
	if adopted || payload != createdLock {
		t.Fatalf("created payload=%v adopted=%v", payload, adopted)
	}

	payload, adopted = createdDataImportLock(&integrationsv2.CreateDataImportLockOK{Payload: updatedLock}, nil)
	if !adopted || payload != updatedLock {
		t.Fatalf("updated payload=%v adopted=%v", payload, adopted)
	}
	message := dataImportLockExistsMessage("aws", updatedLock, true)
	if !strings.Contains(message, updatedLock.Token) || !strings.Contains(message, updatedLock.LockedUntil) || !strings.Contains(message, "not in Terraform state") {
		t.Fatalf("updated lock message = %q", message)
	}

	payload, adopted = createdDataImportLock(nil, nil)
	if adopted || payload != nil {
		t.Fatalf("empty payload=%v adopted=%v", payload, adopted)
	}
}
