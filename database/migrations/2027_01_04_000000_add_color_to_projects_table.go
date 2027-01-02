package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A project's color is copied from its config, as its icon is.
func addColorToProjectsTable(ctx context.Context) error {
	return schema.Alter(ctx, "projects", func(table *schema.Blueprint) {
		table.String("color").Default("")
	})
}
