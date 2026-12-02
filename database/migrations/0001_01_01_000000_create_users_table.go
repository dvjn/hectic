package migrations

import (
	"context"

	"go.laravel.com/schema"
	"go.laravel.com/session"
)

func createUsersTable(ctx context.Context) error {
	err := schema.Create(ctx, "users", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("email").Unique()
		table.Timestamp("email_verified_at").Nullable()
		table.String("password").Nullable()
		table.RememberToken()
		table.String("oidc_issuer").Nullable()
		table.String("oidc_subject").Nullable()
		table.Timestamps()

		table.Unique("oidc_issuer", "oidc_subject")
	})
	if err != nil {
		return err
	}

	return session.CreateTable(ctx)
}
