package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A project's icon is copied from its config, as its key and name are. No config
// saved before could name one.
func addIconToProjectsTable(ctx context.Context) error {
	return schema.Alter(ctx, "projects", func(table *schema.Blueprint) {
		table.String("icon").Default("")
	})
}
