package projects

import (
	"errors"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/engine"
	"app/handlers/scope"
	"app/models"
)

type NewProject struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

func (f *NewProject) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Key, rule.Required, rule.Regex(`^[A-Za-z]{2,10}$`)),
		rule.Field(&f.Name, rule.Required, rule.Max(80)),
	)
}

// Store creates a project from the starter config, ready to edit.
func Store(r *web.Request) *web.Response {
	workspace, err := scope.Workspace(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[NewProject]()
	if err != nil {
		return web.Fail(err)
	}

	key := strings.ToUpper(form.Key)
	project, err := actions.CreateProject(r, workspace, models.CurrentUser(r), actions.StarterConfig(key, form.Name))
	var problems *engine.Error
	if errors.As(err, &problems) {
		return web.Invalid("key", problems.Problems[0].Message)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/w/" + workspace.Slug + "/" + project.Key)
}
