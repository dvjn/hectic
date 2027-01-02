// Package accountidentities connects SSO to the signed-in person's account.
package accountidentities

import (
	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/oidcsessions"
	"app/handlers/scope"
	"app/models"
)

// Confirmed is a change that an account with a password confirms with it, so
// nobody else at an unlocked laptop can give themselves a way in.
type Confirmed struct {
	CurrentPassword string `json:"current_password"`
}

func (f *Confirmed) Rules(r *web.Request) (validation.Rules, error) {
	ways, err := actions.LoadSignInMethods(r)
	if err != nil {
		return validation.Rules{}, err
	}
	if !ways.ConfirmsPassword(models.CurrentUser(r)) {
		return validation.For(f), nil
	}
	return validation.For(f, rule.Field(&f.CurrentPassword, rule.Required, auth.CurrentPassword)), nil
}

type Provider struct {
	// Workspace is the slug of the workspace whose provider to connect, or
	// empty for the install's.
	Workspace string `json:"workspace"`
}

// Store goes to a provider, to connect whoever signs in there.
func Store(r *web.Request) *web.Response {
	if _, err := r.Validate[Confirmed](); err != nil {
		return web.Fail(err)
	}
	form, err := r.Bind[Provider]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Workspace == "" {
		return oidcsessions.Connect(r, 0)
	}
	workspace, err := models.WorkspacesOf(models.CurrentUser(r).ID).WhereEq("slug", form.Workspace).First(r)
	if err != nil {
		return web.Fail(err)
	}
	return oidcsessions.Connect(r, workspace.ID)
}

// Destroy disconnects an identity.
func Destroy(r *web.Request) *web.Response {
	identity, err := model.Query[models.UserIdentity]().
		WhereEq("user_id", models.CurrentUser(r).ID).
		Find(r, r.PathValue("identity"))
	if err != nil {
		return web.Fail(err)
	}
	if _, err := r.Validate[Confirmed](); err != nil {
		return web.Fail(err)
	}
	if err := actions.DisconnectIdentity(r, &identity); err != nil {
		return scope.Fail(err)
	}
	return web.Redirect(oidcsessions.SettingsPath)
}
