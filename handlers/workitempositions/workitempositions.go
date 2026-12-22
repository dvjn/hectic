// Package workitempositions moves a work item within the order of a backlog or a board.
package workitempositions

import (
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/scope"
	"app/models"
)

// Position is where a work item was dropped in a view: after the work item
// After, or, at the top, before Before.
type Position struct {
	View   string `json:"view"`
	After  int64  `json:"after"`
	Before int64  `json:"before"`
}

// Update puts the work item at its position in the view's order. The order
// is the view's own, whatever the filter bar narrows it to.
func Update(r *web.Request) *web.Response {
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
	in, err := r.Bind[Position]()
	if err != nil {
		return web.Fail(err)
	}

	view := s.OrderedView(in.View)
	if view == nil {
		return scope.Fail(&actions.Invalid{Problems: map[string]string{"view": "Isn't ordered by hand: move work items in a backlog or a board."}})
	}

	err = actions.PlaceWorkItem(r, s.Project, models.CurrentUser(r), view.Name, view.Query, item,
		actions.Place{After: in.After, Before: in.Before})
	if err != nil {
		return scope.Fail(err)
	}
	return web.Back()
}
