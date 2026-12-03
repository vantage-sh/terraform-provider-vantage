package vantage

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/vantage-sh/terraform-provider-vantage/vantage/resource_business_metric"
	modelsv2 "github.com/vantage-sh/vantage-go/vantagev2/models"
)

func TestBusinessMetricCloudwatchDimensionPlan(t *testing.T) {
	const provider = `
provider "vantage" {
  api_token = "test"
}
`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: provider + `
resource "vantage_business_metric" "test" {
  title = "CloudWatch"
  cloudwatch_fields = {
    dimensions = [{
      name = "InstanceId"
    }]
  }
}
`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(cloudwatchDimensionRequirement),
			},
			{
				Config: provider + `
resource "vantage_business_metric" "test" {
  title = "CloudWatch"
  cloudwatch_fields = {
    dimensions = [{
      name  = "InstanceId"
      value = ""
    }]
  }
}
`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(cloudwatchDimensionRequirement),
			},
			{
				Config: provider + `
resource "vantage_business_metric" "test" {
  title = "CloudWatch"
  cloudwatch_fields = {
    dimensions = [{
      name  = "InstanceId"
      value = "   "
    }]
  }
}
`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(cloudwatchDimensionRequirement),
			},
			{
				Config: provider + `
resource "vantage_business_metric" "test" {
  title = "CloudWatch"
  cloudwatch_fields = {
    dimensions = [{
      name  = "  "
      value = "i-abc"
    }]
  }
}
`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(cloudwatchDimensionRequirement),
			},
			{
				Config: provider + `
resource "vantage_business_metric" "test" {
  title = "CloudWatch"
  cloudwatch_fields = {
    dimensions = [{
      name  = "InstanceId"
      value = null
    }]
  }
}
`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(cloudwatchDimensionRequirement),
			},
			{
				Config: provider + `
resource "vantage_business_metric" "test" {
  title = "CloudWatch"
  cloudwatch_fields = {
    dimensions = [{
      value = "i-abc"
    }]
  }
}
`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(cloudwatchDimensionRequirement),
			},
			{
				Config: provider + `
resource "vantage_business_metric" "test" {
  title = "CloudWatch"
  cloudwatch_fields = {
    dimensions = []
  }
}
`,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config: provider + `
resource "vantage_business_metric" "test" {
  title = "CloudWatch"
  cloudwatch_fields = {
    dimensions = [{
      name  = "InstanceId"
      value = "i-abc"
    }]
  }
}
`,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func TestBusinessMetricCloudwatchEmptyDimensionsApplyAndUpdatePlan(t *testing.T) {
	var mu sync.Mutex
	var stored map[string]interface{}
	var createdDimensions, updatedDimensions interface{}
	var posts, puts int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case http.MethodDelete:
			stored = nil
			w.WriteHeader(http.StatusNoContent)
		case http.MethodPost, http.MethodPut:
			var body map[string]interface{}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				t.Errorf("decode body: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			fields, _ := body["cloudwatch_fields"].(map[string]interface{})
			if req.Method == http.MethodPost {
				posts++
				createdDimensions = fields["dimensions"]
				w.WriteHeader(http.StatusCreated)
			} else {
				puts++
				updatedDimensions = fields["dimensions"]
			}
			stored = cloudwatchMetricResponse(body)
			_ = json.NewEncoder(w).Encode(stored)
		default:
			if stored == nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(stored)
		}
	}))
	defer server.Close()

	config := func(dimensions string) string {
		return fmt.Sprintf(`
provider "vantage" {
  host      = %q
  api_token = "test"
}

resource "vantage_business_metric" "test" {
  title = "CloudWatch"
  cloudwatch_fields = {
    dimensions        = %s
    integration_token = "accss_crdntl_test"
    metric_name       = "CPUUtilization"
    namespace         = "AWS/EC2"
    region            = "us-east-1"
    stat              = "Average"
    label_dimension   = "InstanceId"
  }
}
`, server.URL, dimensions)
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config("[]"),
				Check:  resource.TestCheckResourceAttr("vantage_business_metric.test", "cloudwatch_fields.dimensions.#", "0"),
			},
			{
				Config:      config("[{ name = \"InstanceId\" }]"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(cloudwatchDimensionRequirement),
			},
			{
				Config: config("[{ name = \"InstanceId\", value = \"i-abc\" }]"),
				Check:  resource.TestCheckResourceAttr("vantage_business_metric.test", "cloudwatch_fields.dimensions.0.value", "i-abc"),
			},
		},
	})

	mu.Lock()
	defer mu.Unlock()
	if posts != 1 || puts != 1 {
		t.Fatalf("rejected update plan called the API: %d creates, %d updates", posts, puts)
	}
	if created, ok := createdDimensions.([]interface{}); !ok || len(created) != 0 {
		t.Fatalf("create sent dimensions %#v", createdDimensions)
	}
	updated, ok := updatedDimensions.([]interface{})
	if !ok || len(updated) != 1 {
		t.Fatalf("update sent dimensions %#v", updatedDimensions)
	}
}

func cloudwatchMetricResponse(body map[string]interface{}) map[string]interface{} {
	fields, _ := body["cloudwatch_fields"].(map[string]interface{})
	if fields == nil {
		fields = map[string]interface{}{}
	}
	title, _ := body["title"].(string)
	return map[string]interface{}{
		"token":                            "bsnss_mtrc_cw",
		"title":                            title,
		"import_type":                      "cloudwatch",
		"integration_token":                "accss_crdntl_test",
		"cost_report_tokens_with_metadata": []interface{}{},
		"cloudwatch_fields": map[string]interface{}{
			"dimensions":      fields["dimensions"],
			"label_dimension": fields["label_dimension"],
			"metric_name":     fields["metric_name"],
			"namespace":       fields["namespace"],
			"region":          fields["region"],
			"stat":            fields["stat"],
		},
	}
}

func TestBusinessMetricCloudwatchDimensionsPayload(t *testing.T) {
	ctx := context.Background()

	t.Run("empty list", func(t *testing.T) {
		model := cloudwatchMetricModel(t, dimensionList(t))
		var createDiags diag.Diagnostics
		created := model.toCreate(ctx, &createDiags)
		if createDiags.HasError() {
			t.Fatalf("create: %v", createDiags)
		}
		assertEmptyCloudwatchDimensions(t, created.CloudwatchFields.Dimensions)

		var updateDiags diag.Diagnostics
		updated := model.toUpdate(ctx, &updateDiags)
		if updateDiags.HasError() {
			t.Fatalf("update: %v", updateDiags)
		}
		assertEmptyCloudwatchDimensions(t, updated.CloudwatchFields.Dimensions)
	})

	t.Run("missing value", func(t *testing.T) {
		model := cloudwatchMetricModel(t, dimensionList(t, dimensionValue(t, "InstanceId", types.StringNull())))
		var createDiags diag.Diagnostics
		if created := model.toCreate(ctx, &createDiags); created != nil || !createDiags.HasError() || !diagnosticHas(createDiags, cloudwatchDimensionRequirement) {
			t.Fatalf("create = %v, diagnostics = %v", created, createDiags)
		}
		var updateDiags diag.Diagnostics
		if updated := model.toUpdate(ctx, &updateDiags); updated != nil || !updateDiags.HasError() || !diagnosticHas(updateDiags, cloudwatchDimensionRequirement) {
			t.Fatalf("update = %v, diagnostics = %v", updated, updateDiags)
		}
	})
}

func TestBusinessMetricDataSourceReadAllowsBlankCloudwatchDimension(t *testing.T) {
	label := "InstanceId"
	payload := &modelsv2.BusinessMetric{
		Token: "bsnss_mtrc_test",
		Title: "CloudWatch",
		CloudwatchFields: &modelsv2.CloudwatchFields{
			Dimensions:     []*modelsv2.CloudwatchDimension{{Name: "InstanceId", Value: " "}},
			MetricName:     "CPUUtilization",
			Namespace:      "AWS/EC2",
			Region:         "us-east-1",
			Stat:           "Average",
			LabelDimension: &label,
		},
	}
	var model businessMetricDataSourceValue
	if diags := model.applyPayload(context.Background(), payload); diags.HasError() {
		t.Fatalf("data source read rejected an existing dimension: %v", diags)
	}
}

func cloudwatchMetricModel(t *testing.T, dimensions types.List) *businessMetricResourceModel {
	t.Helper()
	ctx := context.Background()
	fields, diags := resource_business_metric.NewCloudwatchFieldsValue(
		resource_business_metric.CloudwatchFieldsValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"dimensions":        dimensions,
			"integration_token": types.StringValue("accss_crdntl_test"),
			"label_dimension":   types.StringNull(),
			"metric_name":       types.StringValue("CPUUtilization"),
			"namespace":         types.StringValue("AWS/EC2"),
			"region":            types.StringValue("us-east-1"),
			"stat":              types.StringValue("Average"),
		},
	)
	if diags.HasError() {
		t.Fatalf("cloudwatch fields: %v", diags)
	}
	return &businessMetricResourceModel{
		Title:                   types.StringValue("CloudWatch"),
		Token:                   types.StringValue("bsnss_mtrc_test"),
		CloudwatchFields:        fields,
		ClickhouseMetricFields:  resource_business_metric.NewClickhouseMetricFieldsValueNull(),
		DatadogMetricFields:     resource_business_metric.NewDatadogMetricFieldsValueNull(),
		GcpBigqueryMetricFields: resource_business_metric.NewGcpBigqueryMetricFieldsValueNull(),
		SnowflakeMetricFields:   resource_business_metric.NewSnowflakeMetricFieldsValueNull(),
		MetronomeMetricFields:   resource_business_metric.NewMetronomeMetricFieldsValueNull(),
		CostReportTokensWithMetadata: types.ListNull(types.ObjectType{
			AttrTypes: resource_business_metric.CostReportTokensWithMetadataValue{}.AttributeTypes(ctx),
		}),
		Values:           types.ListNull(resource_business_metric.ValuesValue{}.Type(ctx)),
		ForecastedValues: types.ListNull(resource_business_metric.ForecastedValuesValue{}.Type(ctx)),
	}
}

func dimensionList(t *testing.T, dims ...resource_business_metric.DimensionsValue) types.List {
	t.Helper()
	values := make([]attr.Value, len(dims))
	for i, dim := range dims {
		values[i] = dim
	}
	list, diags := types.ListValue(resource_business_metric.DimensionsValue{}.Type(context.Background()), values)
	if diags.HasError() {
		t.Fatalf("dimensions: %v", diags)
	}
	return list
}

func dimensionValue(t *testing.T, name string, value types.String) resource_business_metric.DimensionsValue {
	t.Helper()
	dim, diags := resource_business_metric.NewDimensionsValue(
		resource_business_metric.DimensionsValue{}.AttributeTypes(context.Background()),
		map[string]attr.Value{
			"name":  types.StringValue(name),
			"value": value,
		},
	)
	if diags.HasError() {
		t.Fatalf("dimension: %v", diags)
	}
	return dim
}

func assertEmptyCloudwatchDimensions[T any](t *testing.T, dimensions []*T) {
	t.Helper()
	if dimensions == nil {
		t.Fatal("expected an empty dimensions list, got nil")
	}
	if len(dimensions) != 0 {
		t.Fatalf("expected no dimensions, got %#v", dimensions)
	}
	body, err := json.Marshal(struct {
		Dimensions []*T `json:"dimensions"`
	}{dimensions})
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != `{"dimensions":[]}` {
		t.Fatalf("expected empty dimensions JSON, got %s", body)
	}
}

func diagnosticHas(diags diag.Diagnostics, message string) bool {
	for _, d := range diags {
		if d.Summary() == message || d.Detail() == message {
			return true
		}
	}
	return false
}
