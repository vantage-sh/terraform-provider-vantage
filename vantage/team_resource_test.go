package vantage

import (
	"fmt"
	"testing"

	sdkacctest "github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/vantage-sh/terraform-provider-vantage/vantage/acctest"
)

func TestTeam(t *testing.T) {
	rName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	rUpdatedName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{ // create resource team
				Config: testAccTeam(rName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("vantage_team.team", "name", rName),
					resource.TestCheckResourceAttr("vantage_team.team", "description", ""),
				),
			},
			{
				// update resource team
				Config: testAccTeam(rUpdatedName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("vantage_team.team", "name", rUpdatedName),
					resource.TestCheckResourceAttr("vantage_team.team", "description", ""),
					resource.TestCheckResourceAttr("vantage_team.team", "workspace_tokens.#", "0"),
				),
			},
			{
				// update resource team with description
				Config: testAccTeamWithDescription(rUpdatedName, "test description"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("vantage_team.team", "name", rUpdatedName),
					resource.TestCheckResourceAttr("vantage_team.team", "description", "test description"),
				),
			},
			{
				// update resource team with workspace tokens
				Config: testAccTeamWithWorkspaceTokens(rUpdatedName, "test description"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("vantage_team.team", "name", rUpdatedName),
					resource.TestCheckResourceAttr("vantage_team.team", "description", "test description"),
					resource.TestCheckResourceAttr("vantage_team.team", "workspace_tokens.#", "1"),
					resource.TestCheckResourceAttr("vantage_team.team", "user_tokens.#", "0"),
					resource.TestCheckResourceAttr("vantage_team.team", "user_emails.#", "0"),
				),
			},
			{
				// update resource team with user tokens
				Config: testAccTeamWithUserTokens(rUpdatedName, "test description"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("vantage_team.team", "name", rUpdatedName),
					resource.TestCheckResourceAttr("vantage_team.team", "description", "test description"),
					resource.TestCheckResourceAttr("vantage_team.team", "workspace_tokens.#", "0"),
					resource.TestCheckResourceAttr("vantage_team.team", "user_tokens.#", "1"),
					resource.TestCheckResourceAttr("vantage_team.team", "user_emails.#", "1"),
				),
			},
			{
				ResourceName:      "vantage_team.team",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				// update only the description after import populates both user fields
				Config: testAccTeamWithDescription(rUpdatedName, "updated description"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("vantage_team.team", "name", rUpdatedName),
					resource.TestCheckResourceAttr("vantage_team.team", "description", "updated description"),
					resource.TestCheckResourceAttr("vantage_team.team", "user_tokens.#", "1"),
					resource.TestCheckResourceAttr("vantage_team.team", "user_emails.#", "1"),
				),
			},
			{
				Config:             testAccTeamWithDescription(rUpdatedName, "updated description"),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func testAccTeam(title string) string {
	return fmt.Sprintf(`
data "vantage_workspaces" "test" {}
resource "vantage_team" "team" {
	name = %[1]q
	description = ""
}
`, title)
}

func testAccTeamWithDescription(title, description string) string {
	return fmt.Sprintf(`
data "vantage_workspaces" "test" {}
resource "vantage_team" "team" {
	name = %[1]q
	description = %[2]q
}
`, title, description)
}

func testAccTeamWithWorkspaceTokens(title, description string) string {
	return fmt.Sprintf(`
data "vantage_workspaces" "test" {}
resource "vantage_team" "team" {
	workspace_tokens = [data.vantage_workspaces.test.workspaces[0].token]
	name = %[1]q
	description = %[2]q
}
	`, title, description)
}

func TestTeamDefaultDashboardToken(t *testing.T) {
	for _, tc := range []struct {
		name   string
		config string
	}{
		{"workspace_tokens", "workspace_tokens = [data.vantage_workspaces.test.workspaces[0].token]"},
		{"workspace_access", `workspace_access = [{ workspace_token = data.vantage_workspaces.test.workspaces[0].token, role = "viewer" }]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testTeamDefaultDashboardToken(t, tc.config)
		})
	}
}

func testTeamDefaultDashboardToken(t *testing.T, workspaceConfig string) {
	t.Helper()
	rName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				// create team with default_dashboard_token set
				Config: testAccTeamWithDefaultDashboardToken(rName, workspaceConfig),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("vantage_team.team", "name", rName),
					resource.TestCheckResourceAttrPair("vantage_team.team", "default_dashboard_token", "vantage_dashboard.test", "token"),
				),
			},
			{
				// update default_dashboard_token to a different dashboard
				Config: testAccTeamWithUpdatedDefaultDashboardToken(rName, workspaceConfig),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("vantage_team.team", "name", rName),
					resource.TestCheckResourceAttrPair("vantage_team.team", "default_dashboard_token", "vantage_dashboard.test2", "token"),
				),
			},
			{
				// clear default_dashboard_token by removing it from config
				Config: testAccTeamWithWorkspaceTokens(rName, ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("vantage_team.team", "name", rName),
					resource.TestCheckResourceAttr("vantage_team.team", "default_dashboard_token", ""),
				),
			},
		},
	})
}

func testAccTeamWithDefaultDashboardToken(title, workspaceConfig string) string {
	return fmt.Sprintf(`
data "vantage_workspaces" "test" {}
resource "vantage_dashboard" "test" {
	workspace_token = data.vantage_workspaces.test.workspaces[0].token
	title = "team-default-dashboard"
}
resource "vantage_team" "team" {
	name = %[1]q
	description = ""
	%[2]s
	default_dashboard_token = vantage_dashboard.test.token
}
`, title, workspaceConfig)
}

func testAccTeamWithUpdatedDefaultDashboardToken(title, workspaceConfig string) string {
	return fmt.Sprintf(`
data "vantage_workspaces" "test" {}
resource "vantage_dashboard" "test2" {
	workspace_token = data.vantage_workspaces.test.workspaces[0].token
	title = "team-default-dashboard-2"
}
resource "vantage_team" "team" {
	name = %[1]q
	description = ""
	%[2]s
	default_dashboard_token = vantage_dashboard.test2.token
}
`, title, workspaceConfig)
}

func TestTeamUserEmailsOrder(t *testing.T) {
	rName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				// Create with emails in reverse data-source order. Membership
				// is order-insensitive; API join order must not fail apply.
				Config: testAccTeamWithUserEmailsReversed(rName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("vantage_team.team", "name", rName),
					resource.TestCheckResourceAttr("vantage_team.team", "user_emails.#", "2"),
					resource.TestCheckTypeSetElemAttrPair("vantage_team.team", "user_emails.*", "data.vantage_users.test", "users.0.email"),
					resource.TestCheckTypeSetElemAttrPair("vantage_team.team", "user_emails.*", "data.vantage_users.test", "users.1.email"),
				),
			},
			{
				Config:             testAccTeamWithUserEmailsReversed(rName),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

// TestAccTeam_StateUpgradeV0toV1 applies with a published provider that stored
// member collections as lists, then upgrades to the local provider and expects
// a clean plan (list→set state upgrade with no drift).
func TestAccTeam_StateUpgradeV0toV1(t *testing.T) {
	rName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck: func() { acctest.PreCheck(t) },
		Steps: []resource.TestStep{
			{
				ExternalProviders: map[string]resource.ExternalProvider{
					"vantage": {
						Source:            "vantage-sh/vantage",
						VersionConstraint: "0.3.22",
					},
				},
				// Single email avoids list-order apply failures on the old provider.
				Config: testAccTeamWithUserTokens(rName, ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("vantage_team.team", "name", rName),
					resource.TestCheckResourceAttr("vantage_team.team", "user_tokens.#", "1"),
				),
			},
			// Apply before planning: only plan and apply run the state upgrader, so
			// a plan-only step would leave version 0 state on disk for the version 1
			// provider to choke on when the test framework reads it back.
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   testAccTeamWithUserTokens(rName, ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("vantage_team.team", "name", rName),
					resource.TestCheckResourceAttr("vantage_team.team", "user_tokens.#", "1"),
				),
			},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   testAccTeamWithUserTokens(rName, ""),
				PlanOnly:                 true,
				ExpectNonEmptyPlan:       false,
			},
		},
	})
}

func TestTeamUserTokensOrder(t *testing.T) {
	rName := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccTeamWithUserTokensReversed(rName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("vantage_team.team", "name", rName),
					resource.TestCheckResourceAttr("vantage_team.team", "user_tokens.#", "2"),
					resource.TestCheckTypeSetElemAttrPair("vantage_team.team", "user_tokens.*", "data.vantage_users.test", "users.0.token"),
					resource.TestCheckTypeSetElemAttrPair("vantage_team.team", "user_tokens.*", "data.vantage_users.test", "users.1.token"),
				),
			},
			{
				Config:             testAccTeamWithUserTokensReversed(rName),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func testAccTeamWithUserEmailsReversed(title string) string {
	return fmt.Sprintf(`
data "vantage_users" "test" {}
resource "vantage_team" "team" {
	name = %[1]q
	description = ""
	user_emails = [data.vantage_users.test.users[1].email, data.vantage_users.test.users[0].email]
}
`, title)
}

func testAccTeamWithUserTokensReversed(title string) string {
	return fmt.Sprintf(`
data "vantage_users" "test" {}
resource "vantage_team" "team" {
	name = %[1]q
	description = ""
	user_tokens = [data.vantage_users.test.users[1].token, data.vantage_users.test.users[0].token]
}
`, title)
}

func testAccTeamWithUserTokens(title, description string) string {
	return fmt.Sprintf(`
data "vantage_workspaces" "test" {}
data "vantage_users" "test" {}
resource "vantage_team" "team" {
	user_tokens = [data.vantage_users.test.users[0].token]
 workspace_tokens = []
	name = %[1]q
	description = %[2]q
}
	`, title, description)
}

func TestAccVantageTeam_workspaceAccess(t *testing.T) {
	name := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	initial := testAccTeamWorkspaceAccess(name, `[
  { workspace_token = vantage_workspace.access[0].token, role = "editor" },
  { workspace_token = vantage_workspace.access[1].token, role = "viewer" }
 ]`)
	updated := testAccTeamWorkspaceAccess(name, `[
  { workspace_token = vantage_workspace.access[0].token, role = "viewer" },
  { workspace_token = vantage_workspace.access[1].token, role = "viewer" }
 ]`)
	removed := testAccTeamWorkspaceAccess(name, `[
  { workspace_token = vantage_workspace.access[0].token, role = "viewer" }
 ]`)
	cleared := testAccTeamWorkspaceAccess(name, `[]`)
	renamed := testAccTeamWorkspaces(name, name+"-renamed", `workspace_access = [
  { workspace_token = vantage_workspace.access[0].token, role = "editor" },
  { workspace_token = vantage_workspace.access[1].token, role = "viewer" }
 ]`)
	unmanaged := testAccTeamWorkspaces(name, name+"-unmanaged", "")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: initial,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("vantage_team.team", "workspace_access.#", "2"),
					resource.TestCheckResourceAttr("vantage_team.team", "workspace_tokens.#", "2"),
					testAccCheckTeamWorkspaceAccess("vantage_workspace.access.0", "editor"),
					testAccCheckTeamWorkspaceAccess("vantage_workspace.access.1", "viewer"),
					resource.TestCheckTypeSetElemAttrPair("vantage_team.team", "workspace_access.*.workspace_token", "vantage_workspace.access.0", "token"),
					resource.TestCheckTypeSetElemAttrPair("vantage_team.team", "workspace_access.*.workspace_token", "vantage_workspace.access.1", "token"),
				),
			},
			{Config: initial, PlanOnly: true, ExpectNonEmptyPlan: false},
			{ResourceName: "vantage_team.team", ImportState: true, ImportStateVerify: true},
			{
				Config: renamed,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("vantage_team.team", "name", name+"-renamed"),
					resource.TestCheckResourceAttr("vantage_team.team", "workspace_tokens.#", "2"),
					testAccCheckTeamWorkspaceAccess("vantage_workspace.access.0", "editor"),
					testAccCheckTeamWorkspaceAccess("vantage_workspace.access.1", "viewer"),
				),
			},
			{Config: renamed, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				Config: unmanaged,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("vantage_team.team", "name", name+"-unmanaged"),
					resource.TestCheckResourceAttr("vantage_team.team", "workspace_tokens.#", "2"),
					testAccCheckTeamWorkspaceAccess("vantage_workspace.access.0", "editor"),
					testAccCheckTeamWorkspaceAccess("vantage_workspace.access.1", "viewer"),
				),
			},
			{Config: unmanaged, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				Config: updated,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("vantage_team.team", "workspace_access.#", "2"),
					resource.TestCheckTypeSetElemNestedAttrs("vantage_team.team", "workspace_access.*", map[string]string{"role": "viewer"}),
					testAccCheckTeamWorkspaceAccess("vantage_workspace.access.0", "viewer"),
					testAccCheckTeamWorkspaceAccess("vantage_workspace.access.1", "viewer"),
				),
			},
			{Config: updated, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				Config: removed,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("vantage_team.team", "workspace_access.#", "1"),
					resource.TestCheckResourceAttr("vantage_team.team", "workspace_tokens.#", "1"),
					resource.TestCheckTypeSetElemAttrPair("vantage_team.team", "workspace_access.*.workspace_token", "vantage_workspace.access.0", "token"),
				),
			},
			{Config: removed, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				Config: cleared,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("vantage_team.team", "workspace_access.#", "0"),
					resource.TestCheckResourceAttr("vantage_team.team", "workspace_tokens.#", "0"),
				),
			},
			{Config: cleared, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func testAccTeamWorkspaceAccess(name, access string) string {
	return testAccTeamWorkspaces(name, name, "workspace_access = "+access)
}

func TestAccVantageTeam_moveDefaultDashboard(t *testing.T) {
	name := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	config := func(workspace int) string {
		return testAccTeamWorkspaces(name, name, fmt.Sprintf(`
 workspace_access = [{ workspace_token = vantage_workspace.access[%[1]d].token, role = "viewer" }]
 default_dashboard_token = vantage_dashboard.access[%[1]d].token
`, workspace)) + `
resource "vantage_dashboard" "access" {
 count = 2
 title = "Team Dashboard ${count.index}"
 workspace_token = vantage_workspace.access[count.index].token
}
`
	}
	const team = "vantage_team.team"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config(0),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair(team, "default_dashboard_token", "vantage_dashboard.access.0", "token"),
					testAccCheckTeamWorkspaceAccess("vantage_workspace.access.0", "viewer"),
				),
			},
			{
				Config: config(1),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair(team, "default_dashboard_token", "vantage_dashboard.access.1", "token"),
					resource.TestCheckResourceAttr(team, "workspace_access.#", "1"),
					resource.TestCheckResourceAttr(team, "workspace_tokens.#", "1"),
					testAccCheckTeamWorkspaceAccess("vantage_workspace.access.1", "viewer"),
				),
			},
			{Config: config(1), PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func testAccTeamWorkspaces(workspaceName, teamName, workspaceConfig string) string {
	return fmt.Sprintf(`
resource "vantage_workspace" "access" {
 count = 2
 name = "%[1]s-${count.index}"
 currency = "USD"
 enable_currency_conversion = false
 exchange_rate_date = "daily_rate"
}
resource "vantage_team" "team" {
 name = %[2]q
 description = ""
 %[3]s
}
data "vantage_teams" "test" {
 depends_on = [vantage_team.team]
}
`, workspaceName, teamName, workspaceConfig)
}

func TestAccVantageTeam_workspaceTokensCompatibility(t *testing.T) {
	name := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	tokens := "workspace_tokens = [vantage_workspace.access[0].token, vantage_workspace.access[1].token]"
	config := testAccTeamWorkspaces(name, name, tokens)
	renamed := testAccTeamWorkspaces(name, name+"-renamed", tokens)
	unmanaged := testAccTeamWorkspaces(name, name+"-unmanaged", "")
	cleared := testAccTeamWorkspaces(name, name+"-unmanaged", "workspace_tokens = []")
	checkWorkspaces := resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttr("vantage_team.team", "workspace_tokens.#", "2"),
		resource.TestCheckResourceAttr("vantage_team.team", "workspace_access.#", "2"),
		testAccCheckTeamWorkspaceAccess("vantage_workspace.access.0", "editor"),
		testAccCheckTeamWorkspaceAccess("vantage_workspace.access.1", "editor"),
	)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check:  checkWorkspaces,
			},
			{Config: config, PlanOnly: true, ExpectNonEmptyPlan: false},
			{ResourceName: "vantage_team.team", ImportState: true, ImportStateVerify: true},
			{
				Config: renamed,
				Check: resource.ComposeTestCheckFunc(checkWorkspaces,
					resource.TestCheckResourceAttr("vantage_team.team", "name", name+"-renamed")),
			},
			{Config: renamed, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				Config: unmanaged,
				Check: resource.ComposeTestCheckFunc(checkWorkspaces,
					resource.TestCheckResourceAttr("vantage_team.team", "name", name+"-unmanaged")),
			},
			{Config: unmanaged, PlanOnly: true, ExpectNonEmptyPlan: false},
			{
				Config: cleared,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("vantage_team.team", "workspace_tokens.#", "0"),
					resource.TestCheckResourceAttr("vantage_team.team", "workspace_access.#", "0"),
				),
			},
			{Config: cleared, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func TestAccVantageTeam_clearUserTokens(t *testing.T) {
	name := sdkacctest.RandStringFromCharSet(10, sdkacctest.CharSetAlphaNum)
	cleared := fmt.Sprintf(`
resource "vantage_team" "team" {
 name = %q
 description = ""
 workspace_tokens = []
 user_tokens = []
}
`, name)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccTeamWithUserTokens(name, ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("vantage_team.team", "user_tokens.#", "1"),
					resource.TestCheckResourceAttr("vantage_team.team", "user_emails.#", "1"),
				),
			},
			{
				Config: cleared,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("vantage_team.team", "user_tokens.#", "0"),
					resource.TestCheckResourceAttr("vantage_team.team", "user_emails.#", "0"),
				),
			},
			{Config: cleared, PlanOnly: true, ExpectNonEmptyPlan: false},
		},
	})
}

func testAccCheckTeamWorkspaceAccess(workspace, role string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		ws, ok := state.RootModule().Resources[workspace]
		if !ok {
			return fmt.Errorf("Workspace %s missing from state", workspace)
		}
		return resource.TestCheckTypeSetElemNestedAttrs("vantage_team.team", "workspace_access.*", map[string]string{
			"workspace_token": ws.Primary.Attributes["token"], "role": role,
		})(state)
	}
}
