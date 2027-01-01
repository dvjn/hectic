package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createWorkItemLinksTable holds the links between a project's work items. Kind
// is a name from the project's config; a link whose kind the config no longer
// declares stays, unseen, and shows again if the kind comes back.
func createWorkItemLinksTable(ctx context.Context) error {
	return schema.Create(ctx, "work_item_links", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("project_id").Constrained().CascadeOnDelete()
		table.String("kind")
		table.ForeignID("from_id").References("work_items").CascadeOnDelete()
		table.ForeignID("to_id").References("work_items").CascadeOnDelete()
		table.Timestamp("created_at")

		table.Unique("from_id", "to_id", "kind")
		table.Index("to_id")
	})
}
