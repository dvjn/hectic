package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A type may key its work items on its own (SPRINT-1, SPRINT-2): a work item keeps the
// prefix it was numbered under, and each prefix counts on its own.
func addTypeKeysToWorkItemsTable(ctx context.Context) error {
	err := schema.Alter(ctx, "projects", func(table *schema.Blueprint) {
		table.JSONB("next_type_numbers").Default("{}")
	})
	if err != nil {
		return err
	}
	return schema.Alter(ctx, "work_items", func(table *schema.Blueprint) {
		table.String("prefix").Default("")
		table.DropUnique("work_items_project_id_number_unique")
		table.Unique("project_id", "prefix", "number")
	})
}
