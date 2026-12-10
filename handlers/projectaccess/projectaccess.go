package projectaccess

import (
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/handlers/scope"
	"app/models"
)

// Edit shows who can open the project, and with which role: the workspace's
// members a page at a time, narrowed by ?q=, those with a say on the project
// first.
func Edit(r *web.Request) *web.Response {
	s, err := scope.Locate(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := s.Allow(r, models.Maintainer); err != nil {
		return web.Fail(err)
	}
	type member struct {
		ID        int64                `json:"id"`
		Name      string               `json:"name"`
		Handle    string               `json:"handle"`
		Workspace models.WorkspaceRole `json:"workspace"`
		Project   *models.ProjectRole  `json:"project"`
	}
	search := scope.Search(r)
	members, err := scope.Matching(db.Table("users as u"), search, "u.name", "u.handle").
		Join("user_workspace as w", "w.user_id", "=", "u.id").
		LeftJoinOn("project_user as p", func(q *db.Query) *db.Query {
			return q.WhereColumn("p.user_id", "=", "u.id").WhereEq("p.project_id", s.Project.ID)
		}).
		WhereEq("w.workspace_id", s.Workspace.ID).
		Select("u.id", "u.name", "u.handle", "w.role as workspace", "p.role as project").
		OrderByRaw("(w.role = 'member' and p.role is null)").
		OrderBy("u.name").
		OrderBy("u.id").
		Paginate[member](r, r.Page(scope.PageSize))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Projects/Access", inertia.Props{
		"restricted": s.Project.Restricted,
		"members":    scope.Page(members, search),
		"q":          search,
	})
}

type Access struct {
	Restricted bool `json:"restricted"`
}

func (f *Access) Rules() validation.Rules { return validation.For(f) }

// Update opens the project to the whole workspace, or restricts it to its
// members.
func Update(r *web.Request) *web.Response {
	s, err := scope.Locate(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := s.Allow(r, models.Maintainer); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Access]()
	if err != nil {
		return web.Fail(err)
	}
	s.Project.Restricted = form.Restricted
	if err := model.Save(r, s.Project); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
