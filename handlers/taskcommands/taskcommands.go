// Package taskcommands runs a project's commands on a task.
package taskcommands

import (
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/scope"
	"app/models"
)

type Run struct {
	Name  string `json:"name"`
	Input any    `json:"input"`
}

func Store(r *web.Request) *web.Response {
	s, err := scope.Find(r)
	if err != nil {
		return web.Fail(err)
	}
	task, err := s.Task(r)
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[Run]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.RunCommand(r, s.Project, models.CurrentUser(r), task, in.Name, in.Input); err != nil {
		return scope.Fail(err)
	}
	return web.Back()
}
