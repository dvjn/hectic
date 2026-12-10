package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// An instance admin manages the install's accounts. A suspended account can't
// sign in, and its sessions end on their next request.
func addAdminToUsersTable(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.Boolean("is_admin").Default(false)
		table.Timestamp("suspended_at").Nullable()
	})
}
