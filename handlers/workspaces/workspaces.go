package workspaces

import (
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

	shell, err := scope.Shell(r, workspace, nil)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Workspaces/Show", shell)
}
