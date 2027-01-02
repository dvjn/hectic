package bootstrap

import (
	"context"
	"net/http"
	"os"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"app/actions"
	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/handlers/scope"
	"app/jobs"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			Web:    routes.Web,
			API:    routes.API,
			Bare:   routes.OAuth,
			Health: "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			// TRUSTED_PROXIES lists the addresses of a TLS proxy in front of the
			// app, comma separated, so generated URLs keep https...
			m.TrustedProxies = strings.FieldsFunc(os.Getenv("TRUSTED_PROXIES"), func(r rune) bool { return r == ',' || r == ' ' })

			m.Replace(middleware.HandleCORS{
				Paths: []string{"api/*", ".well-known/oauth-*", "oauth/register", "oauth/token", "oauth/revoke", "mcp"},
				// A browser client reads these to find the resource metadata and its session...
				ExposedHeaders: []string{"WWW-Authenticate", "Mcp-Session-Id"},
			})

			m.Web.Append(auth.Session[models.User]{})
			m.Web.Append(web.MiddlewareFunc(rememberVisits))

			m.Web.Append(inertia.Middleware{
				Share:     share,
				ErrorPage: "Error",
			})
			m.Web.Append(web.MiddlewareFunc(keepSidebar))
		},
		Views: resources.Views,

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Users:    []laravel.UserProvider{laravel.Users[models.User](models.Users{})},
		Commands: commands.All,
		Schedule: commands.Schedule,
		Jobs:     jobs.All,

		Services: laravel.BuildServices(services.New),
	}
}

func share(r *web.Request) (inertia.Props, error) {
	props := inertia.Props{
		"name":   config.From(r).App.Name,
		"status": r.Session().Get("status"),
	}
	if user := models.CurrentUser(r); user != nil {
		props["user"] = map[string]any{"id": user.ID, "name": user.Name, "handle": user.Handle, "admin": user.IsAdmin}
		props["workspaces"] = inertia.Lazy(func(ctx context.Context) (map[string]any, error) {
			return switcher(ctx, user)
		})
		props["passwords"] = inertia.Lazy(func(ctx context.Context) (bool, error) {
			s, err := actions.LoadPasswordsSwitch(ctx)
			return s.On, err
		})
		props["signIn"] = inertia.Lazy(func(ctx context.Context) (bool, error) {
			if s, err := actions.LoadPasswordsSwitch(ctx); err != nil || s.On {
				return s.On, err
			}
			return actions.OffersSSO(ctx, user.ID)
		})
	}
	return props, nil
}

// switcherSize is how many workspaces the sidebar's switcher lists; the rest
// are on the Workspaces page.
const switcherSize = 20

func switcher(ctx context.Context, user *models.User) (map[string]any, error) {
	workspaces, err := models.WorkspacesOf(user.ID).OrderBy("name").Limit(switcherSize + 1).Get(ctx)
	if err != nil {
		return nil, err
	}
	more := len(workspaces) > switcherSize
	list := make([]map[string]any, min(len(workspaces), switcherSize))
	for i := range list {
		list[i] = map[string]any{"name": workspaces[i].Name, "slug": workspaces[i].Slug}
	}
	return map[string]any{"items": list, "more": more}, nil
}

// keepSidebar gives a signed-in person's not found and forbidden pages the
// sidebar of the workspace and project in the path, which may match no route.
func keepSidebar(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	if res.Cause() == nil || r.ExpectsJSON() || models.CurrentUser(r) == nil {
		return res
	}
	if res.Status == http.StatusNotFound || res.Status == http.StatusForbidden {
		if err := scope.Around(r); err != nil {
			r.Report(err)
		}
	}
	return res
}

// rememberVisits records Inertia page visits as the session's previous URL,
// which the session middleware skips as AJAX. Browsers may send no Referer,
// and redirects back, including after a validation error, then fall back to
// that URL; without this they return to the last full page load.
func rememberVisits(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	if r.Method == http.MethodGet && r.Header.Get("X-Inertia") != "" && !r.IsPrefetch() && (res.Status == 0 || res.Status == http.StatusOK) {
		r.Session().SetPreviousURL(r.FullURL())
	}
	return res
}
