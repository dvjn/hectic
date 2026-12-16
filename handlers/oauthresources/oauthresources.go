package oauthresources

import (
	"go.laravel.com/config"
	"go.laravel.com/web"

	"app/actions"
)

// Show describes the MCP endpoint as a protected resource (RFC 9728), so a
// client that gets a 401 there learns where to get a token.
func Show(r *web.Request) *web.Response {
	return web.JSON(map[string]any{
		"resource":                 actions.MCPResource(r),
		"resource_name":            config.From(r).App.Name,
		"authorization_servers":    []string{actions.OAuthIssuer(r)},
		"scopes_supported":         []string{actions.OAuthScope},
		"bearer_methods_supported": []string{"header"},
	})
}
