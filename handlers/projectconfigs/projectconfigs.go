package projectconfigs

import (
	"errors"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/engine"
	"app/handlers/scope"
	"app/models"
)

// open finds the project for a maintainer, the only one who sees its config,
// even when its config in effect doesn't load, so it can be fixed here; the
// load's problems come back to show.
func open(r *web.Request) (*scope.Project, []engine.Problem, error) {
	s, err := scope.Locate(r)
	if err != nil {
		return nil, nil, err
	}
	if err := s.Allow(r, models.Maintainer); err != nil {
		return nil, nil, err
	}
	s.Config, err = actions.LoadedConfig(r, s.Project)
	var problems *engine.Error
	if errors.As(err, &problems) {
		return s, problems.Problems, nil
	}
	if err != nil {
		return nil, nil, err
	}
	return s, nil, nil
}

func Edit(r *web.Request) *web.Response {
	s, problems, err := open(r)
	if err != nil {
		return web.Fail(err)
	}
	config, err := model.Query[models.ProjectConfig]().
		WhereEq("project_id", s.Project.ID).
		WhereEq("version", s.Project.ConfigVersion).
		First(r)
	if err != nil {
		return web.Fail(err)
	}
	return render(r, s, config.Source, problems)
}

type Source struct {
	Source string `json:"source"`
}

// Update saves the source as a new version. A config that doesn't load is
// shown again with its problems, and the version in effect stays.
func Update(r *web.Request) *web.Response {
	s, _, err := open(r)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Bind[Source]()
	if err != nil {
		return web.Fail(err)
	}

	err = actions.SaveProjectConfig(r, s.Project, models.CurrentUser(r), input.Source)
	var problems *engine.Error
	if errors.As(err, &problems) {
		return render(r, s, input.Source, problems.Problems)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/w/" + s.Workspace.Slug + "/" + s.Project.Key + "/config")
}

func render(r *web.Request, s *scope.Project, source string, problems []engine.Problem) *web.Response {
	props := inertia.Props{}
	list := make([]map[string]any, len(problems))
	for i, p := range problems {
		list[i] = map[string]any{"line": p.Line, "path": p.Path, "message": p.Message}
	}
	if s.Config != nil {
		props["schema"] = scope.Schema(s.Config.Project)
	} else {
		props["schema"] = map[string]any{"key": s.Project.Key, "name": s.Project.Name}
	}
	props["source"] = source
	props["version"] = s.Project.ConfigVersion
	props["broken"] = s.Config == nil
	props["problems"] = list
	return inertia.Render("ProjectConfigs/Edit", props)
}
