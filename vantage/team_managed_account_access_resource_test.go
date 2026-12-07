package vantage

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	sdkacctest "github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/vantage-sh/terraform-provider-vantage/vantage/acctest"
)

func TestTeamManagedAccountAccessReadPagination(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name       string
		pageTwo    string
		statusCode int
	}{
		{name: "grant on page two", pageTwo: `{"managed_accounts":[{"managed_account_token":"acct_target","access":"denied"}]}`, statusCode: http.StatusOK},
		{name: "grant removed", pageTwo: `{"managed_accounts":[]}`, statusCode: http.StatusOK},
		{name: "permission denied", pageTwo: `{"errors":["Forbidden"]}`, statusCode: http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.Method != http.MethodGet || req.URL.Path != "/v2/teams/team_test/managed_accounts" {
					t.Errorf("unexpected request: %s %s", req.Method, req.URL)
					w.WriteHeader(http.StatusNotFound)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				if req.URL.Query().Get("page") == "2" {
					w.WriteHeader(tc.statusCode)
					fmt.Fprint(w, tc.pageTwo)
				} else {
					fmt.Fprint(w, `{"managed_accounts":[{"managed_account_token":"acct_other","access":"allowed"}],"links":{"next":"/v2/teams/team_test/managed_accounts?page=2"}}`)
				}
			}))
			defer server.Close()

			r := TeamManagedAccountAccessResource{client: clientForServer(t, server.URL)}
			var schemaResp frameworkresource.SchemaResponse
			r.Schema(ctx, frameworkresource.SchemaRequest{}, &schemaResp)
			imported := frameworkresource.ImportStateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
			r.ImportState(ctx, frameworkresource.ImportStateRequest{ID: "team_test/acct_target"}, &imported)
			if imported.Diagnostics.HasError() {
				t.Fatal(imported.Diagnostics)
			}
			resp := frameworkresource.ReadResponse{State: imported.State}
			r.Read(ctx, frameworkresource.ReadRequest{State: imported.State}, &resp)

			switch tc.name {
			case "grant on page two":
				var result teamManagedAccountAccessModel
				resp.Diagnostics.Append(resp.State.Get(ctx, &result)...)
				if resp.Diagnostics.HasError() || result.Access.ValueString() != "denied" {
					t.Fatalf("unexpected state: %#v, diagnostics: %v", result, resp.Diagnostics)
				}
			case "grant removed":
				if resp.Diagnostics.HasError() || !resp.State.Raw.IsNull() {
					t.Fatalf("expected removed state, diagnostics: %v", resp.Diagnostics)
				}
			case "permission denied":
				if !resp.Diagnostics.HasError() || !resp.State.Raw.Equal(imported.State.Raw) {
					t.Fatalf("expected read error with preserved state, diagnostics: %v", resp.Diagnostics)
				}
			}
		})
	}
}

func TestAccVantageTeamManagedAccountAccess_lifecycle(t *testing.T) {
	name := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	domain := os.Getenv("MANAGED_ACCOUNT_DOMAIN")
	if domain == "" {
		domain = "vantage.sh"
	}

	initial := testAccTeamManagedAccountAccess(name, domain, `["allowed", "denied"]`)
	updated := testAccTeamManagedAccountAccess(name, domain, `["denied", "allowed"]`)
	reset := testAccTeamManagedAccountAccess(name, domain, `[]`)
	const first = `vantage_team_managed_account_access.test.0`
	const second = `vantage_team_managed_account_access.test.1`
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: initial,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(first, "access", "allowed"),
					resource.TestCheckResourceAttr(second, "access", "denied"),
					resource.TestCheckResourceAttrPair(first, "team_token", "vantage_team.test", "token"),
					resource.TestCheckResourceAttrPair(first, "managed_account_token", `vantage_managed_account.test.0`, "token"),
					testAccCheckTeamManagedAccountDataSource(first),
					testAccCheckTeamManagedAccountDataSource(second),
				),
			},
			{
				Config: updated,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(first, "access", "denied"),
					resource.TestCheckResourceAttr(second, "access", "allowed"),
					testAccCheckTeamManagedAccountDataSource(first),
					testAccCheckTeamManagedAccountDataSource(second),
				),
			},
			{Config: updated, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				ResourceName:      "vantage_team_managed_account_access.test[0]",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(state *terraform.State) (string, error) {
					return state.RootModule().Resources[first].Primary.ID, nil
				},
			},
			{Config: reset},
			{
				Config: reset,
				Check:  resource.TestCheckResourceAttr("data.vantage_team_managed_accounts.test", "managed_accounts.#", "0"),
			},
		},
	})
}

func testAccCheckTeamManagedAccountDataSource(grant string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		access := state.RootModule().Resources[grant].Primary.Attributes
		return resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr("data.vantage_team_managed_accounts.test", "managed_accounts.#", "2"),
			resource.TestCheckTypeSetElemNestedAttrs("data.vantage_team_managed_accounts.test", "managed_accounts.*", map[string]string{
				"managed_account_token": access["managed_account_token"],
				"access":                access["access"],
			}),
		)(state)
	}
}

func testAccTeamManagedAccountAccess(name, domain, access string) string {
	return fmt.Sprintf(`
resource "vantage_team" "test" {
  name = %[1]q
}

resource "vantage_managed_account" "test" {
  count = 2

  name          = "%[1]s-${count.index}"
  contact_email = "%[1]s-${count.index}@%[2]s"
}

locals {
  access = %[3]s
}

resource "vantage_team_managed_account_access" "test" {
  count = length(local.access)

  team_token            = vantage_team.test.token
  managed_account_token = vantage_managed_account.test[count.index].token
  access                = local.access[count.index]
}

data "vantage_team_managed_accounts" "test" {
  team_token = vantage_team.test.token
  depends_on = [vantage_team_managed_account_access.test]
}
`, name, domain, access)
}
