package models

import (
	"go.laravel.com/model"
)

// WorkspacesOf are the workspaces the user belongs to.
func WorkspacesOf(userID int64) *model.Builder[Workspace] {
	return model.Query[Workspace]().
		WhereRaw("exists (select 1 from user_workspace w where w.workspace_id = workspaces.id and w.user_id = ?)", userID)
}
