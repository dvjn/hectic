package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createProjectsTable(ctx context.Context) error {
	err := schema.Create(ctx, "projects", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("workspace_id").Constrained().CascadeOnDelete()
		table.String("key").Length(10)
		table.String("name")
		table.Integer("config_version")
		table.Timestamps()

		table.Unique("workspace_id", "key")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "project_configs", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("project_id").Constrained().CascadeOnDelete()
		table.Integer("version")
		table.Text("source")
		table.ForeignID("created_by").Nullable().References("users").NullOnDelete()
		table.Timestamp("created_at")

		table.Unique("project_id", "version")
	})
}
