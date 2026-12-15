package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addSSOSignedInAtToUserWorkspace records when a member last signed in
// through the workspace's own provider, so access that carries no session,
// such as an agent's token, can ask for a recent sign-in.
func addSSOSignedInAtToUserWorkspace(ctx context.Context) error {
	return schema.Alter(ctx, "user_workspace", func(table *schema.Blueprint) {
		table.Timestamp("sso_signed_in_at").Nullable()
	})
}
