package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/account"
	"app/handlers/accountpasswords"
	"app/handlers/accounts"
	"app/handlers/adminsso"
	"app/handlers/adminuserpasswords"
	"app/handlers/adminusers"
	"app/handlers/oidcsessions"
	"app/handlers/projectconfigs"
	"app/handlers/projects"
	"app/handlers/sessions"
	"app/handlers/views"
	"app/handlers/welcome"
	"app/handlers/workitemcommands"
	"app/handlers/workitemmoves"
	"app/handlers/workitems"
	"app/handlers/workspaces"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", welcome.Show).Name("home")

	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/login", sessions.Create).Name("login")
		route.Post("/login", sessions.Store)
		route.Post("/login/methods", sessions.Methods).
			Middleware(middleware.ThrottlePerMinute(30).WithBucket("sign-in-methods"))
		route.Delete("/login/methods", sessions.ForgetMethods)
		route.Post("/login/methods/password", sessions.UsePassword)
		route.Post("/accounts", accounts.Store).
			Middleware(middleware.ThrottlePerMinute(5).WithBucket("first-account"))
	})
	route.Post("/logout", sessions.Destroy)

	route.Get("/auth/oidc", oidcsessions.Create).
		Middleware(middleware.ThrottlePerMinute(15).WithBucket("oidc-start"))
	route.Get("/auth/oidc/callback", oidcsessions.Store).
		Middleware(middleware.ThrottlePerMinute(15).WithBucket("oidc-callback"))

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Get("/account", account.Edit)
		route.Patch("/account", account.Update)
		route.Get("/account/password", accountpasswords.Edit)
		route.Put("/account/password", accountpasswords.Update)
		route.Redirect("/admin", "/admin/users")
		route.Get("/admin/users", adminusers.Index)
		route.Post("/admin/users", adminusers.Store)
		route.Patch("/admin/users/{user}", adminusers.Update)
		route.Post("/admin/users/{user}/password", adminuserpasswords.Store)
		route.Get("/admin/sso", adminsso.Edit)
		route.Put("/admin/sso", adminsso.Update)
		route.Delete("/admin/sso", adminsso.Destroy)
		route.Get("/workspaces", workspaces.Index)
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
