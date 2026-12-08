package workspaces

import (
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/scope"
	"app/models"
)

type NewWorkspace struct {
	Name string `json:"name"`
}

func (f *NewWorkspace) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required, rule.Max(80)))
}

// Index lists the workspaces the user belongs to, a page at a time, narrowed
// by ?q=.
func Index(r *web.Request) *web.Response {
	type membership struct {
		Name string `json:"name"`
		Slug string `json:"slug"`
	}
	if err := scope.Outside(r); err != nil {
		return web.Fail(err)
	}
	search := scope.Search(r)
	workspaces, err := scope.Matching(db.Table("workspaces as ws"), search, "ws.name").
		Join("user_workspace as w", "w.workspace_id", "=", "ws.id").
		WhereEq("w.user_id", models.CurrentUser(r).ID).
		Select("ws.name", "ws.slug").
		OrderBy("ws.name").
		OrderBy("ws.id").
		Paginate[membership](r, r.Page(scope.PageSize))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Workspaces/Index", inertia.Props{"memberships": scope.Page(workspaces, search), "q": search})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[NewWorkspace]()
	if err != nil {
		return web.Fail(err)
	}
	workspace, err := actions.CreateWorkspace(r, models.CurrentUser(r), form.Name)
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/w/" + workspace.Slug)
}

// Show opens the workspace's first project, or asks for one.
func Show(r *web.Request) *web.Response {
	workspace, err := scope.Workspace(r)
	if err != nil {
		return web.Fail(err)
	}
	first, err := model.Query[models.Project]().WhereEq("workspace_id", workspace.ID).OrderBy("name").First(r)
	if err == nil {
		return web.Redirect("/w/" + workspace.Slug + "/" + first.Key)
	}

	return inertia.Render("Workspaces/Show")
}
