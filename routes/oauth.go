package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/mcpserver"
	"app/handlers/oauthclients"
	"app/handlers/oauthmetadata"
	"app/handlers/oauthresources"
	"app/handlers/oauthrevocations"
	"app/handlers/oauthtokens"
)

// OAuth serves the MCP endpoint and the OAuth endpoints clients call to get
// a token for it. They take no session or cookies, and answer at the paths
// the specs name. While agents are turned off, none of them exist.
func OAuth(route *routing.Router, cfg *config.Config) {
	route.Middleware(web.MiddlewareFunc(oauthtokens.AgentsOn)).Group(func(route *routing.Router) {
		oauth(route)
	})
}

func oauth(route *routing.Router) {
	route.Get("/.well-known/oauth-authorization-server", oauthmetadata.Show)
	route.Get("/.well-known/oauth-protected-resource", oauthresources.Show)
	route.Get("/.well-known/oauth-protected-resource/mcp", oauthresources.Show)

	route.Middleware(middleware.ThrottlePerMinute(30).WithBucket("oauth")).Group(func(route *routing.Router) {
		route.Post("/oauth/register", oauthclients.Store)
		route.Post("/oauth/token", oauthtokens.Store)
		route.Post("/oauth/revoke", oauthrevocations.Store)
	})

	route.Middleware(
		web.MiddlewareFunc(oauthtokens.Challenge),
		auth.Via(oauthtokens.User),
		middleware.ThrottlePerMinute(120).WithBucket("mcp"),
	).Handle("/mcp", mcpserver.Handler())
}
