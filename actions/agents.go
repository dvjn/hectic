package actions

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/services"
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

const agentsSetting = "mcp.enabled"

// AgentsSwitch is whether agents can connect to the install through MCP:
// MCP_ENABLED when the environment sets it, else the instance's setting,
// on unless turned off.
type AgentsSwitch struct {
	On bool
	// Locked is the environment variable that sets it, if one does.
	Locked string
}

// LoadAgentsSwitch reads the switch as it stands now, so turning it off
// stops agents from the next request.
func LoadAgentsSwitch(ctx context.Context) (AgentsSwitch, error) {
	if env := services.From(ctx).MCPEnabled; env != nil {
		return AgentsSwitch{On: *env, Locked: "MCP_ENABLED"}, nil
	}
	values, err := db.Select[string](ctx, "select value from instance_settings where key = ?", agentsSetting)
	if err != nil {
		return AgentsSwitch{}, err
	}
	on := true
	if len(values) > 0 {
		on, _ = strconv.ParseBool(values[0])
	}
	return AgentsSwitch{On: on}, nil
}

// SaveAgentsSwitch turns agents on or off for the install. Connected apps
// keep their grants, and work again once agents are back on.
func SaveAgentsSwitch(ctx context.Context, on bool) error {
	now := date.Now(ctx)
	_, err := db.Table("instance_settings").Upsert(ctx,
		[]db.Values{{"key": agentsSetting, "value": strconv.FormatBool(on), "created_at": now, "updated_at": now}},
		[]string{"key"}, []string{"value", "updated_at"})
	return err
}
