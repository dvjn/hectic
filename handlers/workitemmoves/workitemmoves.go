// Package workitemmoves moves work items between statuses through their workflow.
package workitemmoves

import (
	"context"

	"go.laravel.com/web"

	"app/actions"
	"app/handlers/scope"
	"app/models"
)

type Move struct {
	To           string         `json:"to"`
	Via          string         `json:"via"`
	Comment      string         `json:"comment"`
	Description  *string        `json:"description"`
	Tags         *[]string      `json:"tags"`
	ParentID     *int64         `json:"parent_id"`
	RemoveParent bool           `json:"remove_parent"`
	Fields       map[string]any `json:"fields"`
	View         string         `json:"view"`
	// After and Before place a work item dropped in a view ordered by hand.
	After  int64 `json:"after"`
	Before int64 `json:"before"`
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
	in, err := r.Bind[Move]()
	if err != nil {
		return web.Fail(err)
	}

	var ctx context.Context = r
	if in.View != "" {
		ctx = actions.FromView(ctx, in.View)
	}
	err = actions.TransitionWorkItem(ctx, s.Project, models.CurrentUser(r), item, actions.Move{
		To: in.To, Via: in.Via, Comment: in.Comment, Description: in.Description, Tags: in.Tags,
		ParentID: in.ParentID, RemoveParent: in.RemoveParent, Fields: in.Fields,
	})
	if err == nil {
		err = s.PlaceDropped(r, item, in.View, actions.Place{After: in.After, Before: in.Before})
	}
	if err != nil {
		return scope.Fail(err)
	}
	return web.Back()
}
