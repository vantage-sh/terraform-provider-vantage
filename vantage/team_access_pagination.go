package vantage

import (
	"context"
	"fmt"

	modelsv2 "github.com/vantage-sh/vantage-go/vantagev2/models"
	teamsv2 "github.com/vantage-sh/vantage-go/vantagev2/vantage/teams"
)

func nextTeamPage(links *modelsv2.Links, page *int32) (*int32, error) {
	if links == nil || links.Next == nil || *links.Next == "" {
		return nil, nil
	}
	next, err := pageFromURL(*links.Next)
	if err != nil {
		return nil, fmt.Errorf("parse next page from links.next %q: %w", *links.Next, err)
	}
	if next <= 1 || (page != nil && next <= *page) {
		return nil, fmt.Errorf("pagination did not advance to the next page: %q", *links.Next)
	}
	return &next, nil
}

func fetchTeams(ctx context.Context, client *Client) ([]*modelsv2.Team, error) {
	var teams []*modelsv2.Team
	limit := int32(1000)
	var page *int32

	for {
		params := teamsv2.NewGetTeamsParamsWithContext(ctx).WithLimit(&limit).WithPage(page)
		out, err := client.V2.Teams.GetTeams(params, client.Auth)
		if err != nil {
			return nil, err
		}
		teams = append(teams, out.Payload.Teams...)
		page, err = nextTeamPage(out.Payload.Links, page)
		if err != nil || page == nil {
			return teams, err
		}
	}
}

func fetchTeamWorkspaceAccess(ctx context.Context, client *Client, teamToken string) (map[string]string, error) {
	access := make(map[string]string)
	limit := int32(1000)
	var page *int32

	for {
		params := teamsv2.NewGetTeamWorkspacesParamsWithContext(ctx).WithTeamToken(teamToken).WithLimit(&limit).WithPage(page)
		out, err := client.V2.Teams.GetTeamWorkspaces(params, client.Auth)
		if err != nil {
			return nil, err
		}
		for _, workspace := range out.Payload.Workspaces {
			access[workspace.WorkspaceToken] = workspace.Role
		}
		page, err = nextTeamPage(out.Payload.Links, page)
		if err != nil || page == nil {
			return access, err
		}
	}
}

func fetchTeamManagedAccounts(ctx context.Context, client *Client, teamToken string) ([]*modelsv2.TeamManagedAccount, error) {
	var accounts []*modelsv2.TeamManagedAccount
	limit := int32(1000)
	var page *int32

	for {
		params := teamsv2.NewGetTeamManagedAccountsParamsWithContext(ctx).WithTeamToken(teamToken).WithLimit(&limit).WithPage(page)
		out, err := client.V2.Teams.GetTeamManagedAccounts(params, client.Auth)
		if err != nil {
			return nil, err
		}
		accounts = append(accounts, out.Payload.ManagedAccounts...)
		page, err = nextTeamPage(out.Payload.Links, page)
		if err != nil || page == nil {
			return accounts, err
		}
	}
}
