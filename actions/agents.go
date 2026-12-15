package actions

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// agentSSOWindow is how recent a sign-in through a workspace's provider must
// be for an agent to act in a workspace that requires it, as GitLab asks of
// Git activity: losing access at the provider reaches agents within a day.
const agentSSOWindow = 24 * time.Hour

// SSORequiredError is a workspace that wants a recent sign-in through its
// provider before an agent acts in it.
type SSORequiredError struct {
	Workspace *models.Workspace
	SignInURL string
}

func (e *SSORequiredError) Error() string {
	return fmt.Sprintf("%s requires signing in through its SSO at least once a day; sign in at %s, then try again", e.Workspace.Name, e.SignInURL)
}

// RecordSSOSignIn notes that the user just signed in through the workspace's
// provider.
func RecordSSOSignIn(ctx context.Context, workspaceID, userID int64) error {
	_, err := db.Table("user_workspace").
		WhereEq("workspace_id", workspaceID).
		WhereEq("user_id", userID).
		Update(ctx, db.Values{"sso_signed_in_at": date.Now(ctx)})
	if err != nil {
		return fmt.Errorf("record sso sign-in: %w", err)
	}
	return nil
}

// CheckAgentSSO lets an agent act as user in the workspace unless it
// requires its provider and the user hasn't signed in through it within a
// day. Its admins and instance admins may act either way, as in the browser,
// so a broken provider can't lock everyone out.
func CheckAgentSSO(ctx context.Context, workspace *models.Workspace, user *models.User, role models.WorkspaceRole) error {
	if role.Manages() || user.IsAdmin {
		return nil
	}
	required, err := model.Query[models.IdentityProvider]().
		WhereEq("workspace_id", workspace.ID).
		WhereEq("require_sso", true).
		WhereEq("enabled", true).
		Exists(ctx)
	if err != nil || !required {
		return err
	}
	since, err := db.SelectOne[*time.Time](ctx,
		"select sso_signed_in_at from user_workspace where workspace_id = ? and user_id = ?", workspace.ID, user.ID)
	if err != nil {
		return err
	}
	if since != nil && date.Now(ctx).Sub(*since) < agentSSOWindow {
		return nil
	}
	return &SSORequiredError{Workspace: workspace, SignInURL: OAuthIssuer(ctx) + "/auth/oidc/w/" + workspace.Slug}
}
