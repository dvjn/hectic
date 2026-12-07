package bootstrap

import (
	"net/http"
	"os"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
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
			Health: "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			// TRUSTED_PROXIES lists the addresses of a TLS proxy in front of the
			// app, comma separated, so generated URLs keep https...
			m.Proxies = strings.FieldsFunc(os.Getenv("TRUSTED_PROXIES"), func(r rune) bool { return r == ',' || r == ' ' })

			m.Web.Append(auth.Session[models.User]{})
			m.Web.Append(web.MiddlewareFunc(rememberVisits))

			m.Web.Append(inertia.Middleware{
				Share:     share,
				ErrorPage: "Error",
			})
		},
		Views: resources.Views,

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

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
		props["user"] = map[string]any{"name": user.Name, "handle": user.Handle}
		workspaces, err := model.Query[models.Workspace]().
			WhereRaw("exists (select 1 from user_workspace w where w.workspace_id = workspaces.id and w.user_id = ?)", user.ID).
			OrderBy("name").
			Get(r)
		if err != nil {
			return nil, err
		}
		list := make([]map[string]any, len(workspaces))
		for i, w := range workspaces {
			list[i] = map[string]any{"name": w.Name, "slug": w.Slug}
		}
		props["workspaces"] = list
	}
	return props, nil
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
