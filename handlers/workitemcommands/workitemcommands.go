// Package workitemcommands runs a project's commands on a work item.
package workitemcommands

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
	if err := s.Allow(r, models.Editor); err != nil {
		return web.Fail(err)
	}
	item, err := s.WorkItem(r)
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[Run]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.RunCommand(r, s.Project, models.CurrentUser(r), item, in.Name, in.Input); err != nil {
		return scope.Fail(err)
	}
	return web.Back()
}
