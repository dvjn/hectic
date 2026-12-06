package models

import (
	"context"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
)

type Workspace struct {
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
	Owner  WorkspaceRole = "owner"
	Member WorkspaceRole = "member"
)

// ViewWorkspace lets a workspace's members in. Others get a 404, so a
// workspace they don't belong to looks like one that doesn't exist.
func ViewWorkspace(ctx context.Context, workspace *Workspace) auth.Ability[User] {
	return func(user *User) error {
		member, err := db.Table("user_workspace").
			WhereEq("workspace_id", workspace.ID).
			WhereEq("user_id", user.ID).
			Exists(ctx)
		if err != nil {
			return err
		}
		if !member {
			return auth.DenyAsNotFound()
		}
		return nil
	}
}
