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

// Edit shows whether accounts sign in with passwords, and the mailer that
// sends sign-in codes.
func Edit(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageAccounts()); err != nil {
		return web.Fail(err)
	}
	if err := scope.Outside(r); err != nil {
		return web.Fail(err)
	}
	passwords, err := actions.LoadPasswordsSwitch(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/SignIn", inertia.Props{
		"passwords": map[string]any{"enabled": passwords.On, "locked": passwords.Locked},
		"mailer":    config.From(r).Mail.Mailer,
	})
}

type Switch struct {
	Enabled bool `json:"enabled"`
}

// Update turns passwords on or off, unless the environment sets it.
func Update(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageAccounts()); err != nil {
		return web.Fail(err)
	}
	passwords, err := actions.LoadPasswordsSwitch(r)
	if err != nil {
		return web.Fail(err)
	}
	if passwords.Locked != "" {
		return web.Abort(http.StatusForbidden)
	}
	form, err := r.Bind[Switch]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.SavePasswordsSwitch(r, form.Enabled); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
