package models

import (
	"context"
	"slices"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// ProjectRole is what a person may do in a project. Each role can do what the
// ones before it can.
type ProjectRole string

const (
	NoAccess ProjectRole = ""
	// Viewer reads the project.
	Viewer ProjectRole = "viewer"
	// Editor creates, changes, moves and deletes work items.
	Editor ProjectRole = "editor"
	// Maintainer configures the project and manages its members.
	Maintainer ProjectRole = "maintainer"
)

var projectRoles = []ProjectRole{NoAccess, Viewer, Editor, Maintainer}

func (r ProjectRole) AtLeast(min ProjectRole) bool {
	return slices.Index(projectRoles, r) >= slices.Index(projectRoles, min)
}

func (r ProjectRole) Valid() bool { return r != NoAccess && slices.Contains(projectRoles, r) }

// RoleOn is the user's role on the project: maintainer for the workspace's
// admins; otherwise the role the project gives them, or editor on
// an open project that gives them none.
func RoleOn(ctx context.Context, project *Project, userID int64) (ProjectRole, error) {
	type row struct {
		Workspace WorkspaceRole `db:"workspace_role"`
		Project   *ProjectRole  `db:"project_role"`
	}
	rows, err := db.Select[row](ctx, `
		select w.role as workspace_role, p.role as project_role
		from user_workspace w
		left join project_user p on p.project_id = ? and p.user_id = w.user_id
		where w.workspace_id = ? and w.user_id = ?`, project.ID, project.WorkspaceID, userID)
	if err != nil || len(rows) == 0 {
		return NoAccess, err
	}
	switch r := rows[0]; {
	case r.Workspace.Manages():
		return Maintainer, nil
	case r.Project != nil:
		return *r.Project, nil
	case project.Restricted:
		return NoAccess, nil
	default:
		return Editor, nil
	}
}

// OnProject lets a user with at least the role act on the project. Someone
// with no access gets a 404, as if the project didn't exist.
func OnProject(role, min ProjectRole) auth.Ability[User] {
	return func(context.Context, *User) error {
		if role == NoAccess {
			return auth.DenyAsNotFound()
		}
		return auth.Allow(role.AtLeast(min))
	}
}

// WorkspacesOf are the workspaces the user belongs to.
func WorkspacesOf(userID int64) *model.Builder[Workspace] {
	return model.Query[Workspace]().
		WhereRaw("exists (select 1 from user_workspace w where w.workspace_id = workspaces.id and w.user_id = ?)", userID)
}

// VisibleProjects are the workspace's projects the user can open.
func VisibleProjects(workspaceID, userID int64) *model.Builder[Project] {
	return model.Query[Project]().
		WhereEq("workspace_id", workspaceID).
		WhereRaw(`(not restricted
			or exists (select 1 from user_workspace w where w.workspace_id = projects.workspace_id and w.user_id = ? and w.role = 'admin')
			or exists (select 1 from project_user p where p.project_id = projects.id and p.user_id = ?))`, userID, userID)
}

// OpensProject is a condition on a column of user ids: the user can open the
// project, as one of its workspace's admins, as someone it gives a role, or,
// when it isn't restricted, as any member of its workspace.
func OpensProject(column string, project *Project) (string, []any) {
	return `exists (select 1 from user_workspace w where w.user_id = ` + column + ` and w.workspace_id = ?
		and (not ? or w.role = 'admin'
			or exists (select 1 from project_user p where p.project_id = ? and p.user_id = w.user_id)))`,
		[]any{project.WorkspaceID, project.Restricted, project.ID}
}
