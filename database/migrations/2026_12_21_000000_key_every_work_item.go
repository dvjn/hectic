package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// Every work item stores its key's prefix, the project's key included, and
// each prefix a project has numbered under keeps its counter in next_numbers,
// so a renamed key can carry its work items and a used key is never numbered
// from the start again.
func keyEveryWorkItem(ctx context.Context) error {
	err := schema.Alter(ctx, "projects", func(table *schema.Blueprint) {
		table.JSONB("next_numbers").Default("{}")
	})
	if err != nil {
		return err
	}
	for _, sql := range []string{
		`update work_items set prefix = projects.key from projects where work_items.project_id = projects.id and work_items.prefix = ''`,
		`update projects set next_numbers = next_type_numbers || jsonb_build_object(key, next_work_item_number)`,
		`update projects set next_numbers = next_numbers || used.numbers
		   from (select project_id, jsonb_object_agg(prefix, next) as numbers
		           from (select w.project_id, w.prefix, greatest(max(w.number) + 1, coalesce((p.next_numbers ->> w.prefix)::int, 1)) as next
		                   from work_items w join projects p on p.id = w.project_id
		                  group by w.project_id, w.prefix, p.next_numbers) counted
		          group by project_id) used
		  where projects.id = used.project_id`,
	} {
		if _, err := db.Exec(ctx, sql); err != nil {
			return err
		}
	}
	return schema.Alter(ctx, "projects", func(table *schema.Blueprint) {
		table.DropColumn("next_work_item_number", "next_type_numbers")
	})
}
