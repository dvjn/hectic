package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createViewPositionsTable holds the order people give work items in a
// backlog or a board, each view its own. A rank is a key between its
// neighbours' keys in byte order, so a move writes one row.
func createViewPositionsTable(ctx context.Context) error {
	return schema.Create(ctx, "view_positions", func(table *schema.Blueprint) {
		table.ForeignID("project_id").Constrained().CascadeOnDelete()
		table.String("view")
		table.ForeignID("work_item_id").References("work_items").CascadeOnDelete()
		table.String("rank").Collation("C")

		table.Primary("work_item_id", "view")
		table.Index("project_id", "view", "rank")
	})
}
