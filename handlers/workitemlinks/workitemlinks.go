// Package workitemlinks links work items to one another.
package workitemlinks

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/scope"
	"app/models"
)

// NewLink is a link as added on a work item's page: Inverse makes it from Item
// to the page's work item, as "Blocked By" does.
type NewLink struct {
	Link    string `json:"link"`
	Inverse bool   `json:"inverse"`
	Item    int64  `json:"item"`
}

func Store(r *web.Request) *web.Response {
	s, item, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[NewLink]()
	if err != nil {
		return web.Fail(err)
	}
	others, err := model.Query[models.WorkItem]().WhereEq("project_id", s.Project.ID).WhereEq("id", in.Item).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	if len(others) == 0 {
		return scope.Fail(&actions.Invalid{Problems: map[string]string{"item": "Pick a work item."}})
	}
	from, to := item, &others[0]
	if in.Inverse {
		from, to = to, from
	}
	if err := actions.LinkWorkItems(r, s.Project, models.CurrentUser(r), in.Link, from, to); err != nil {
		return scope.Fail(err)
	}
	return web.Back()
}

func Destroy(r *web.Request) *web.Response {
	s, item, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	link, err := model.Query[models.WorkItemLink]().WhereRaw("(from_id = ? or to_id = ?)", item.ID, item.ID).Find(r, r.PathValue("link"))
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.UnlinkWorkItems(r, s.Project, models.CurrentUser(r), &link); err != nil {
		return scope.Fail(err)
	}
	return web.Back()
}

func find(r *web.Request) (*scope.Project, *models.WorkItem, error) {
	s, err := scope.Find(r)
	if err != nil {
		return nil, nil, err
	}
	if err := s.Allow(r, models.Editor); err != nil {
		return nil, nil, err
	}
	item, err := s.WorkItem(r)
	if err != nil {
		return nil, nil, err
	}
	return s, item, nil
}
