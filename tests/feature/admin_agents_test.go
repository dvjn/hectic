package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/actions"
	"app/database/factories"
	"app/tests"
)

func TestOnlyInstanceAdminsSwitchAgents(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Get("/admin/agents").AssertRedirect("/login")
	client.ActingAs(&user).Get("/admin/agents").AssertForbidden()
	client.ActingAs(&user).Put("/admin/agents", url.Values{"enabled": {"false"}}).AssertForbidden()
	client.AssertDatabaseEmpty("instance_settings")
}

func TestTurningAgentsOffStopsThemUntilTheyreBackOn(t *testing.T) {
	client := tests.New(t)
	boss := client.Create(factories.User, admin)
	user := client.Create(factories.User)
	_, tokens := connectAgent(t, client, &user)
	token := tokens["access_token"].(string)

	client.ActingAs(&boss).Get("/admin/agents").
		AssertProp("agents.enabled", true).AssertProp("agents.locked", "").AssertProp("agents.mcp", actions.MCPResource(client.Context()))
	client.ActingAs(&boss).Put("/admin/agents", url.Values{"enabled": {"false"}}).AssertValid()
	client.AssertDatabaseHas("instance_settings", db.Values{"key": "mcp.enabled", "value": "false"})

	callTool(client, token, "list_workspaces").AssertNotFound()
	client.Get("/.well-known/oauth-authorization-server").AssertNotFound()
	client.Post("/oauth/register", nil).AssertNotFound()
	client.ActingAs(&user).Get("/oauth/authorize?client_id=x").AssertNotFound()
	client.ActingAs(&user).Get("/account/apps").AssertProp("mcp", "").AssertProp("apps.0.name", "Test Agent")

	client.ActingAs(&boss).Put("/admin/agents", url.Values{"enabled": {"true"}}).AssertValid()
	callTool(client, token, "list_workspaces").AssertOK()
	client.ActingAs(&user).Get("/account/apps").AssertProp("mcp", actions.MCPResource(client.Context()))
}

func TestMCPEnabledLocksTheAgentsSwitch(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"MCP_ENABLED": "false"}))
	boss := client.Create(factories.User, admin)

	client.ActingAs(&boss).Get("/admin/agents").AssertProp("agents.enabled", false).AssertProp("agents.locked", "MCP_ENABLED")
	client.ActingAs(&boss).Put("/admin/agents", url.Values{"enabled": {"true"}}).AssertForbidden()
	client.Get("/.well-known/oauth-authorization-server").AssertNotFound()
}
