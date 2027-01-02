package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/account"
	"app/handlers/accountidentities"
	"app/handlers/accountpasswords"
	"app/handlers/accounts"
	"app/handlers/accountsignin"
	"app/handlers/adminagents"
	"app/handlers/admindomains"
	"app/handlers/adminsignin"
	"app/handlers/adminsso"
	"app/handlers/adminuserpasswords"
	"app/handlers/adminusers"
	"app/handlers/adminworkspaceadmins"
	"app/handlers/adminworkspaces"
	"app/handlers/connectedapps"
	"app/handlers/domainclaims"
	"app/handlers/identityproviders"
	"app/handlers/oauthauthorizations"
	"app/handlers/oauthtokens"
	"app/handlers/oidcsessions"
	"app/handlers/projectaccess"
	"app/handlers/projectconfigs"
	"app/handlers/projectmembers"
	"app/handlers/projects"
	"app/handlers/sessions"
	"app/handlers/views"
	"app/handlers/welcome"
	"app/handlers/workitemcommands"
	"app/handlers/workitemdates"
	"app/handlers/workitemlinks"
	"app/handlers/workitemmoves"
	"app/handlers/workitempositions"
	"app/handlers/workitems"
	"app/handlers/workspacemembers"
	"app/handlers/workspacememberships"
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
		route.Get("/login/code", sessions.EnterCode)
		route.Post("/login/code", sessions.SendCode).
			Middleware(middleware.ThrottlePerMinute(10).WithBucket("sign-in-code"))
		route.Post("/accounts", accounts.Store).
			Middleware(middleware.ThrottlePerMinute(5).WithBucket("first-account"))
	})
	route.Post("/logout", sessions.Destroy)

	route.Get("/auth/oidc", oidcsessions.Create).
		Middleware(middleware.ThrottlePerMinute(15).WithBucket("oidc-start"))
	route.Get("/auth/oidc/w/{workspace}", oidcsessions.CreateForWorkspace).
		Middleware(middleware.ThrottlePerMinute(15).WithBucket("oidc-start"))
	route.Get("/auth/oidc/callback", oidcsessions.Store).
		Middleware(middleware.ThrottlePerMinute(15).WithBucket("oidc-callback"))

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Get("/account", account.Edit)
		route.Patch("/account", account.Update)
		route.Get("/account/sign-in", accountsignin.Edit)
		route.PermanentRedirect("/account/password", "/account/sign-in")
		route.Put("/account/password", accountpasswords.Update)
		route.Post("/account/sso", accountidentities.Store).
			Middleware(middleware.ThrottlePerMinute(10).WithBucket("account-sso"))
		route.Delete("/account/sso/{identity}", accountidentities.Destroy).
			Middleware(middleware.ThrottlePerMinute(10).WithBucket("account-sso"))
		route.Get("/account/apps", connectedapps.Index)
		route.Delete("/account/apps/{grant}", connectedapps.Destroy)
		route.Middleware(web.MiddlewareFunc(oauthtokens.AgentsOn)).Group(func(route *routing.Router) {
			route.Get("/oauth/authorize", oauthauthorizations.Create)
			route.Post("/oauth/authorize", oauthauthorizations.Store)
		})
		route.Redirect("/admin", "/admin/users")
		route.Get("/admin/users", adminusers.Index)
		route.Post("/admin/users", adminusers.Store)
		route.Patch("/admin/users/{user}", adminusers.Update)
		route.Post("/admin/users/{user}/password", adminuserpasswords.Store)
		route.Get("/admin/domains", admindomains.Index)
		route.Post("/admin/domains/{claim}/verify", admindomains.Verify)
		route.Post("/admin/domains/{claim}/revoke", admindomains.Revoke)
		route.Get("/admin/workspaces", adminworkspaces.Index)
		route.Put("/admin/workspaces/{workspace}/admins", adminworkspaceadmins.Store)
		route.Get("/admin/agents", adminagents.Edit)
		route.Put("/admin/agents", adminagents.Update)
		route.Get("/admin/sign-in", adminsignin.Edit)
		route.Put("/admin/sign-in", adminsignin.Update)
		route.Get("/admin/sso", adminsso.Edit)
		route.Put("/admin/sso", adminsso.Update)
		route.Delete("/admin/sso", adminsso.Destroy)
		route.Get("/workspaces", workspaces.Index)
		route.Post("/workspaces", workspaces.Store)
		route.Get("/w/{workspace}", workspaces.Show)
		route.Patch("/w/{workspace}", workspaces.Update)
		route.Delete("/w/{workspace}", workspaces.Destroy)
		route.Delete("/w/{workspace}/membership", workspacememberships.Destroy)
		route.Get("/w/{workspace}/settings", workspaces.Edit)
		route.Get("/w/{workspace}/settings/members", workspacemembers.Index)
		route.Post("/w/{workspace}/settings/members", workspacemembers.Store)
		route.Patch("/w/{workspace}/settings/members/{user}", workspacemembers.Update)
		route.Delete("/w/{workspace}/settings/members/{user}", workspacemembers.Destroy)
		route.Get("/w/{workspace}/settings/sso", identityproviders.Edit)
		route.Put("/w/{workspace}/settings/sso", identityproviders.Update)
		route.Delete("/w/{workspace}/settings/sso", identityproviders.Destroy)
		route.Post("/w/{workspace}/settings/domains", domainclaims.Store)
		route.Post("/w/{workspace}/settings/domains/{claim}/verify", domainclaims.Verify).
			Middleware(middleware.ThrottlePerMinute(10).WithBucket("domain-verify"))
		route.Delete("/w/{workspace}/settings/domains/{claim}", domainclaims.Destroy)
		route.Post("/w/{workspace}/projects", projects.Store)
		route.Get("/w/{workspace}/{project}", views.Show)
		route.Get("/w/{workspace}/{project}/views/{view}", views.Show)
		route.Get("/w/{workspace}/{project}/config", projectconfigs.Edit)
		route.Put("/w/{workspace}/{project}/config", projectconfigs.Update)
		route.Get("/w/{workspace}/{project}/access", projectaccess.Edit)
		route.Patch("/w/{workspace}/{project}/access", projectaccess.Update)
		route.Put("/w/{workspace}/{project}/members/{user}", projectmembers.Update)
		route.Delete("/w/{workspace}/{project}/members/{user}", projectmembers.Destroy)
		route.Post("/w/{workspace}/{project}/items", workitems.Store)
		route.Get("/w/{workspace}/{project}/items/{item}", workitems.Show)
		route.Patch("/w/{workspace}/{project}/items/{item}", workitems.Update)
		route.Delete("/w/{workspace}/{project}/items/{item}", workitems.Destroy)
		route.Post("/w/{workspace}/{project}/items/{item}/moves", workitemmoves.Store)
		route.Put("/w/{workspace}/{project}/items/{item}/date", workitemdates.Update)
		route.Put("/w/{workspace}/{project}/items/{item}/position", workitempositions.Update)
		route.Post("/w/{workspace}/{project}/items/{item}/commands", workitemcommands.Store)
		route.Post("/w/{workspace}/{project}/items/{item}/links", workitemlinks.Store)
		route.Delete("/w/{workspace}/{project}/items/{item}/links/{field}/{other}", workitemlinks.Destroy)
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
