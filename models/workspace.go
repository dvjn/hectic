package models

import (
	"context"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

type Workspace struct {
	model.Model

	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Users    []User    `json:"users,omitzero" model:"belongs_to_many"`
	Projects []Project `json:"projects,omitzero" model:"has_many"`
}

type WorkspaceRole string

const (
	// Admin manages the members and settings, maintains every project, and
	// may delete the workspace. A workspace always keeps at least one.
	Admin WorkspaceRole = "admin"
	// Member creates projects and works in the ones open to them.
	Member WorkspaceRole = "member"
)

// Manages reports whether the role runs the workspace: its members, its
// settings and all of its projects.
func (r WorkspaceRole) Manages() bool { return r == Admin }

// RoleIn is the user's role in the workspace, or "" when they aren't a member.
func RoleIn(ctx context.Context, workspaceID, userID int64) (WorkspaceRole, error) {
	roles, err := db.Select[WorkspaceRole](ctx,
		"select role from user_workspace where workspace_id = ? and user_id = ?", workspaceID, userID)
	if err != nil || len(roles) == 0 {
		return "", err
	}
	return roles[0], nil
}

// ViewWorkspace lets a workspace's members in. Others get a 404, so a
// workspace they don't belong to looks like one that doesn't exist.
func ViewWorkspace(workspace *Workspace) auth.Ability[User] {
	return func(ctx context.Context, user *User) error {
		role, err := RoleIn(ctx, workspace.ID, user.ID)
		if err != nil {
			return err
		}
		if role == "" {
			return auth.DenyAsNotFound()
		}
		return nil
	}
}

// ManageWorkspace lets the workspace's admins rename it, manage its members
// and delete it.
func ManageWorkspace(workspace *Workspace) auth.Ability[User] {
	return func(ctx context.Context, user *User) error {
		role, err := RoleIn(ctx, workspace.ID, user.ID)
		if err != nil {
			return err
		}
		return auth.Allow(role.Manages())
	}
}
