package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/oidcsessions"
	"app/handlers/welcome"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", welcome.Show).Name("home")

	route.Get("/auth/oidc", oidcsessions.Create).Name("login").
		Middleware(middleware.ThrottlePerMinute(15).WithBucket("oidc-start"))
	route.Get("/auth/oidc/callback", oidcsessions.Store).
		Middleware(middleware.ThrottlePerMinute(15).WithBucket("oidc-callback"))

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
