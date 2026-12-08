package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// A workspace may sign its people in through its own OpenID Connect provider.
// An account may be known to several providers, so its identities move from
// the users table to their own.
func createIdentityProvidersTable(ctx context.Context) error {
	err := schema.Create(ctx, "identity_providers", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("workspace_id").Constrained().CascadeOnDelete()
		table.String("issuer")
		table.String("client_id")
		table.Text("client_secret")
		table.String("join_role").Default("member")
		table.Boolean("require_sso").Default(false)
		table.Boolean("enabled").Default(true)
		table.Timestamps()
		table.Unique("workspace_id")
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "user_identities", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("issuer")
		table.String("subject")
		table.Timestamps()
		table.Unique("issuer", "subject")
		table.Index("user_id")
	})
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `insert into user_identities (user_id, issuer, subject, created_at, updated_at)
		select id, oidc_issuer, oidc_subject, now(), now() from users where oidc_subject is not null`)
	if err != nil {
		return err
	}
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.DropUnique("users_oidc_issuer_oidc_subject_unique")
		table.DropColumn("oidc_issuer", "oidc_subject")
	})
}
