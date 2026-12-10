package actions

import (
	"context"
	"errors"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/models"
)

// ErrNotAMember is a change to someone who isn't in the workspace.
var ErrNotAMember = errors.New("not a member of this workspace")

// ErrLastAdmin is a change that would leave the workspace without an admin.
var ErrLastAdmin = errors.New("A workspace needs an admin. Make someone else admin first.")

// AddMember adds the user to the workspace with the role, or changes the
// role of a member. ChangeRole is the change that keeps an admin.
func AddMember(ctx context.Context, workspace *models.Workspace, userID int64, role models.WorkspaceRole) error {
	_, err := db.Table("user_workspace").Upsert(ctx,
		[]db.Values{{"workspace_id": workspace.ID, "user_id": userID, "role": role}},
		[]string{"workspace_id", "user_id"}, []string{"role"})
	return err
}

// ChangeRole gives a member of the workspace another role, unless that takes
// away its last admin.
func ChangeRole(ctx context.Context, workspace *models.Workspace, userID int64, role models.WorkspaceRole) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		current, err := models.RoleIn(ctx, workspace.ID, userID)
		if err != nil {
			return err
		}
		if current == "" {
			return ErrNotAMember
		}
		if role != models.Admin {
			if err := keepAnAdmin(ctx, workspace, userID); err != nil {
				return err
			}
		}
		return AddMember(ctx, workspace, userID, role)
	})
}

// keepAnAdmin refuses when the user is the workspace's only admin. It locks
// the admins' rows, so two changes at once can't take away both of the last
// two.
func keepAnAdmin(ctx context.Context, workspace *models.Workspace, userID int64) error {
	admins, err := db.Select[int64](ctx,
		"select user_id from user_workspace where workspace_id = ? and role = ? for update", workspace.ID, models.Admin)
	if err != nil {
		return err
	}
	if len(admins) == 1 && admins[0] == userID {
		return ErrLastAdmin
	}
	return nil
}

// RemoveMember takes the user out of the workspace and its projects, unless
// they're its last admin.
func RemoveMember(ctx context.Context, workspace *models.Workspace, userID int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := keepAnAdmin(ctx, workspace, userID); err != nil {
			return err
		}
		_, err := db.Exec(ctx, `delete from project_user where user_id = ?
			and project_id in (select id from projects where workspace_id = ?)`, userID, workspace.ID)
		if err != nil {
			return err
		}
		_, err = db.Table("user_workspace").WhereEq("workspace_id", workspace.ID).WhereEq("user_id", userID).Delete(ctx)
		return err
	})
}

// SetProjectRole gives a member of the project's workspace a role on it.
func SetProjectRole(ctx context.Context, project *models.Project, userID int64, role models.ProjectRole) error {
	member, err := models.RoleIn(ctx, project.WorkspaceID, userID)
	if err != nil {
		return err
	}
	if member == "" {
		return ErrNotAMember
	}
	now := date.Now(ctx)
	_, err = db.Table("project_user").Upsert(ctx,
		[]db.Values{{"project_id": project.ID, "user_id": userID, "role": role, "created_at": now, "updated_at": now}},
		[]string{"project_id", "user_id"}, []string{"role", "updated_at"})
	return err
}

// RemoveProjectRole takes back the role the project gave the user, leaving
// what the workspace gives them.
func RemoveProjectRole(ctx context.Context, project *models.Project, userID int64) error {
	_, err := db.Table("project_user").WhereEq("project_id", project.ID).WhereEq("user_id", userID).Delete(ctx)
	return err
}
