package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createJobRunsTable(ctx context.Context) error {
	return schema.Create(ctx, "job_runs", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("project_id").Constrained().CascadeOnDelete()
		table.String("job")
		table.Timestamp("ran_at")
		table.Timestamps()

		table.Unique("project_id", "job")
	})
}
