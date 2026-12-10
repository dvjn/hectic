package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// A restricted project is open only to its own members and the workspace's
// admins; an open one to every member of its workspace. project_user gives a
// person a role on a project, in either kind. Workspaces have admins and
// members only, so a workspace's owner becomes an admin.
func addProjectAccess(ctx context.Context) error {
	err := schema.Alter(ctx, "projects", func(table *schema.Blueprint) {
		table.Boolean("restricted").Default(false)
	})
	if err != nil {
		return err
	}
	if _, err := db.Exec(ctx, "update user_workspace set role = 'admin' where role = 'owner'"); err != nil {
		return err
	}
	return schema.Create(ctx, "project_user", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("project_id").Constrained().CascadeOnDelete()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("role")
		table.Timestamps()
		table.Unique("project_id", "user_id")
	})
}
