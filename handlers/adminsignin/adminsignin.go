package adminsignin

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/scope"
	"app/models"
)

// Edit shows whether accounts sign in with passwords and emailed codes, and
// the mailer that sends the codes.
func Edit(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageAccounts()); err != nil {
		return web.Fail(err)
	}
	if err := scope.Outside(r); err != nil {
		return web.Fail(err)
	}
	ways, err := actions.LoadSignInMethods(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/SignIn", inertia.Props{
		"passwords": map[string]any{"enabled": ways.Passwords.On, "locked": ways.Passwords.Locked},
		"codes":     map[string]any{"enabled": ways.Codes.On, "locked": ways.Codes.Locked},
		// Codes go out though they're off, since there's no other way in.
		"fallback": ways.EmailsCodes() && !ways.Codes.On,
		"mailer":   config.From(r).Mail.Mailer,
	})
}

type Switches struct {
	Passwords bool `json:"passwords"`
	Codes     bool `json:"codes"`
}

// Update turns passwords and emailed codes on or off, apart from what the
// environment sets.
func Update(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageAccounts()); err != nil {
		return web.Fail(err)
	}
	ways, err := actions.LoadSignInMethods(r)
	if err != nil {
		return web.Fail(err)
	}
	if ways.Passwords.Locked != "" && ways.Codes.Locked != "" {
		return web.Abort(http.StatusForbidden)
	}
	form, err := r.Bind[Switches]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.SaveSignInMethods(r, models.CurrentUser(r), form.Passwords, form.Codes); err != nil {
		return scope.Fail(err)
	}
	return web.Back()
}
