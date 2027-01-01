// Package workitemlinks adds work items to another's fields, and takes them out.
package workitemlinks

import (
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/actions"
	"app/engine"
	"app/handlers/scope"
	"app/models"
)

// NewLink is a work item to add to one of the page's work item's fields.
type NewLink struct {
	Field string `json:"field"`
	Item  int64  `json:"item"`
}

func Store(r *web.Request) *web.Response {
	in, err := r.Bind[NewLink]()
	if err != nil {
		return web.Fail(err)
	}
	return update(r, in.Field, actions.WorkItemEdit{Add: map[string][]int64{in.Field: {in.Item}}})
}

func Destroy(r *web.Request) *web.Response {
	id, err := strconv.ParseInt(r.PathValue("other"), 10, 64)
	if err != nil {
		return web.Fail(auth.DenyAsNotFound())
	}
	field := r.PathValue("field")
	return update(r, field, actions.WorkItemEdit{Remove: map[string][]int64{field: {id}}})
}

func update(r *web.Request, field string, edit actions.WorkItemEdit) *web.Response {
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
	if f := s.Config.Project.Field(field); f == nil || f.Kind != engine.WorkItemKind {
		return web.Fail(auth.DenyAsNotFound())
	}
	if err := actions.UpdateWorkItem(r, s.Project, models.CurrentUser(r), item, edit); err != nil {
		return scope.Fail(err)
	}
	return web.Back()
}
