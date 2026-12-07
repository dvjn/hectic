package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/oidcsessions"
	"app/handlers/projectconfigs"
	"app/handlers/projects"
	"app/handlers/views"
	"app/handlers/welcome"
	"app/handlers/workitemcommands"
	"app/handlers/workitemmoves"
	"app/handlers/workitems"
	"app/handlers/workspaces"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", welcome.Show).Name("home")

	route.Get("/auth/oidc", oidcsessions.Create).Name("login").
		Middleware(middleware.ThrottlePerMinute(15).WithBucket("oidc-start"))
	route.Get("/auth/oidc/callback", oidcsessions.Store).
		Middleware(middleware.ThrottlePerMinute(15).WithBucket("oidc-callback"))

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Post("/workspaces", workspaces.Store)
		route.Get("/w/{workspace}", workspaces.Show)
		route.Post("/w/{workspace}/projects", projects.Store)
		route.Get("/w/{workspace}/{project}", views.Show)
		route.Get("/w/{workspace}/{project}/views/{view}", views.Show)
		route.Get("/w/{workspace}/{project}/config", projectconfigs.Edit)
		route.Put("/w/{workspace}/{project}/config", projectconfigs.Update)
		route.Post("/w/{workspace}/{project}/items", workitems.Store)
		route.Get("/w/{workspace}/{project}/items/{item}", workitems.Show)
		route.Patch("/w/{workspace}/{project}/items/{item}", workitems.Update)
		route.Delete("/w/{workspace}/{project}/items/{item}", workitems.Destroy)
		route.Post("/w/{workspace}/{project}/items/{item}/moves", workitemmoves.Store)
		route.Post("/w/{workspace}/{project}/items/{item}/commands", workitemcommands.Store)
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
