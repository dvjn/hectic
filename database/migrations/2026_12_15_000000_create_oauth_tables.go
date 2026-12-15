package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createOAuthTables makes the install an OAuth authorization server for its
// MCP endpoint. Clients are public: they register themselves or name
// themselves by their metadata document's URL, with no secret. Codes and
// tokens are kept as SHA-256 hashes.
func createOAuthTables(ctx context.Context) error {
	err := schema.Create(ctx, "oauth_clients", func(table *schema.Blueprint) {
		table.ID()
		table.String("client_id").Length(2048).Unique()
		table.String("name")
		table.JSONB("redirect_uris")
		table.Text("logo").Nullable()
		table.Timestamp("metadata_expires_at").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "oauth_grants", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignID("oauth_client_id").Constrained().CascadeOnDelete()
		table.Timestamp("last_used_at").Nullable()
		table.Timestamps()

		table.Unique("user_id", "oauth_client_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "oauth_codes", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("oauth_grant_id").Constrained().CascadeOnDelete()
		table.String("code_hash").Unique()
		table.Text("redirect_uri")
		table.String("code_challenge")
		table.Timestamp("expires_at")
		table.Timestamp("created_at").UseCurrent()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "oauth_tokens", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("oauth_grant_id").Constrained().CascadeOnDelete()
		table.String("kind")
		table.String("token_hash").Unique()
		table.Timestamp("expires_at").Index()
		table.Timestamp("created_at").UseCurrent()
	})
}
