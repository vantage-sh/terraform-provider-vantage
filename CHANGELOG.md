# Changelog

## Unreleased

### Features

* `vantage_team`: Add `workspace_access` to manage Workspace membership and `editor`/`viewer` access levels. It conflicts with `workspace_tokens`; an empty set removes all Workspace access. Existing `workspace_tokens` configurations continue to work, and both attributes are populated in state.
* `vantage_teams`: Expose each Team's Workspace access levels.
* `vantage_team_managed_account_access`: Manage explicit `allowed` or `denied` access to a Managed Account for a Team on an MSP account.
* `vantage_team_managed_accounts`: List a Team's explicit Managed Account access settings.

### Breaking Changes

* `vantage_team`: `user_emails`, `user_tokens`, and `workspace_tokens` changed from **List** to **Set** of String (schema version `0` → `1`).
  * Existing state is upgraded automatically via a v0→v1 state upgrader; no manual state surgery is required for type migration.
  * Configs that index these attributes (for example `user_emails[0]`) must be updated to treat them as unordered sets.
  * Duplicate elements in these attributes are no longer allowed.
  * Membership order from the API is no longer compared during plan/apply, which avoids false diffs when join order differs from config order.
