package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createWorkItemsTable(ctx context.Context) error {
	err := schema.Alter(ctx, "projects", func(table *schema.Blueprint) {
		table.Integer("next_work_item_number").Default(1)
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "work_items", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("project_id").Constrained().CascadeOnDelete()
		table.Integer("number")
		table.String("type")
		table.String("status")
		table.Text("title")
		table.Text("description").Nullable()
		table.JSONB("tags").Default("[]")
		table.ForeignID("parent_id").Nullable().References("work_items").RestrictOnDelete()
		table.JSONB("fields").Default("{}")
		table.ForeignID("created_by").Nullable().References("users").NullOnDelete()
		table.Timestamps()
		table.Timestamp("status_changed_at")

		table.Unique("project_id", "number")
		table.Index("project_id", "status")
		table.Index("parent_id")
	})
	if err != nil {
		return err
	}
	for _, column := range []string{"tags", "fields"} {
		if _, err := db.Exec(ctx, "create index work_items_"+column+"_gin on work_items using gin ("+column+" jsonb_path_ops)"); err != nil {
			return err
		}
	}

	return schema.Create(ctx, "work_item_changes", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("project_id").Constrained().CascadeOnDelete()
		table.BigInteger("work_item_id")
		table.UUID("chain_id")
		table.Integer("depth")
		table.String("kind")
		table.String("from_status").Nullable()
		table.String("to_status").Nullable()
		table.String("transition").Nullable()
		table.JSONB("diff").Default("{}")
		table.JSONB("snapshot").Nullable()
		table.Text("comment").Nullable()
		table.ForeignID("actor_id").Nullable().References("users").NullOnDelete()
		table.JSONB("source")
		table.JSONB("error").Nullable()
		table.Timestamp("created_at")

		table.Index("work_item_id", "id")
		table.Index("chain_id")
	})
}
