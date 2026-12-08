package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createDomainClaimsTable(ctx context.Context) error {
	err := schema.Create(ctx, "domain_claims", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("workspace_id").Constrained().CascadeOnDelete()
		table.String("domain")
		table.String("token")
		table.Timestamp("verified_at").Nullable()
		table.Timestamp("failing_since").Nullable()
		table.Timestamp("checked_at").Nullable()
		table.Timestamps()

		table.Unique("workspace_id", "domain")
	})
	if err != nil {
		return err
	}

	// Several workspaces may claim a domain, but only one may hold it verified.
	_, err = db.Exec(ctx, "create unique index domain_claims_domain_verified_unique on domain_claims (domain) where verified_at is not null")
	return err
}
