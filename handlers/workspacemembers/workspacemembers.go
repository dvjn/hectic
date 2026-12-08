package workspacemembers

import (
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/scope"
	"app/models"
)

// Index lists the workspace's members, a page at a time, narrowed by ?q=.
func Index(r *web.Request) *web.Response {
	workspace, err := scope.Workspace(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageWorkspace(r, workspace)); err != nil {
		return web.Fail(err)
	}
	type member struct {
		ID     int64                `json:"id"`
		Name   string               `json:"name"`
		Handle string               `json:"handle"`
		Email  string               `json:"email"`
		Role   models.WorkspaceRole `json:"role"`
	}
	search := scope.Search(r)
	members, err := scope.Matching(db.Table("users as u"), search, "u.name", "u.handle", "u.email").
		Join("user_workspace as w", "w.user_id", "=", "u.id").
		WhereEq("w.workspace_id", workspace.ID).
		Select("u.id", "u.name", "u.handle", "u.email", "w.role").
		OrderBy("u.name").
		OrderBy("u.id").
		Paginate[member](r, r.Page(scope.PageSize))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Workspaces/Members", inertia.Props{
		"members": scope.Page(members, search),
		"q":       search,
		"me":      models.CurrentUser(r).ID,
	})
}

type NewMember struct {
	Email string               `json:"email" transform:"lowercase"`
	Role  models.WorkspaceRole `json:"role"`
}

func (f *NewMember) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Role, rule.Required, rule.In(models.Admin, models.Member)),
	)
}

// Store adds an existing account to the workspace by its email.
func Store(r *web.Request) *web.Response {
	workspace, err := scope.Workspace(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageWorkspace(r, workspace)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[NewMember]()
	if err != nil {
		return web.Fail(err)
	}
	user, err := model.Query[models.User]().WhereEq("email", form.Email).WhereNull("suspended_at").First(r)
	if err != nil {
		return web.Invalid("email", "No account has this email. An instance admin can create one.")
	}
	role, err := models.RoleIn(r, workspace.ID, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	if role != "" {
		return web.Invalid("email", "Already a member.")
	}
	if err := actions.AddMember(r, workspace, user.ID, form.Role); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}

type RoleChange struct {
	Role models.WorkspaceRole `json:"role"`
}

func (f *RoleChange) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Role, rule.Required, rule.In(models.Admin, models.Member)))
}

// Update changes a member's role, keeping the workspace an admin. An admin who
// makes themselves a member goes to the workspace, as its settings are no
// longer theirs.
func Update(r *web.Request) *web.Response {
	workspace, member, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[RoleChange]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.ChangeRole(r, workspace, member, form.Role); errors.Is(err, actions.ErrLastAdmin) {
		return web.Invalid("role", err.Error())
	} else if err != nil {
		return web.Fail(err)
	}
	if member == models.CurrentUser(r).ID && form.Role == models.Member {
		return web.Redirect("/w/" + workspace.Slug)
	}
	return web.Back()
}

// Destroy takes a member out of the workspace and its projects. Someone who
// removes themselves has left, as through Account › Workspaces.
func Destroy(r *web.Request) *web.Response {
	workspace, member, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.RemoveMember(r, workspace, member); errors.Is(err, actions.ErrLastAdmin) {
		return web.Invalid("member", err.Error())
	} else if err != nil {
		return web.Fail(err)
	}
	if member == models.CurrentUser(r).ID {
		return web.Redirect("/workspaces")
	}
	return web.Back()
}

// find is the workspace and the {user} member in the path, for someone who
// manages the workspace, themselves included.
func find(r *web.Request) (*models.Workspace, int64, error) {
	workspace, err := scope.Workspace(r)
	if err != nil {
		return nil, 0, err
	}
	if err := auth.Authorize(r, models.ManageWorkspace(r, workspace)); err != nil {
		return nil, 0, err
	}
	user, err := model.FromRoute[models.User](r, "user")
	if err != nil {
		return nil, 0, err
	}
	role, err := models.RoleIn(r, workspace.ID, user.ID)
	if err != nil {
		return nil, 0, err
	}
	if role == "" {
		return nil, 0, auth.DenyAsNotFound()
	}
	return workspace, user.ID, nil
}
