resource "vantage_team_managed_account_access" "example" {
  team_token            = "team_abcd1234"
  managed_account_token = "acct_abcd1234"
  access                = "allowed"
}
