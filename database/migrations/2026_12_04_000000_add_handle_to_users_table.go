package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func addHandleToUsersTable(ctx context.Context) error {
	err := schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.String("handle").Length(32).Nullable()
	})
	if err != nil {
		return err
	}

	_, err = db.Exec(ctx, `
		with cleaned as (
			select id, trim(both '_-' from regexp_replace(lower(split_part(email, '@', 1)), '[^a-z0-9_-]+', '_', 'g')) as handle
			from users
		), base as (
			select id, case when length(handle) < 2 then 'user' else left(handle, 28) end as handle from cleaned
		), numbered as (
			select id, handle, row_number() over (partition by handle order by id) as n from base
		)
		update users set handle = numbered.handle || case when n > 1 then n::text else '' end
		from numbered where users.id = numbered.id`)
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.String("handle").Length(32).Change()
		table.Unique("handle")
	})
}
