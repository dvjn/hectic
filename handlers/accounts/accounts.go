package accounts

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type FirstAccount struct {
	Name     string `json:"name"`
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

// Rules ask for a password only while passwords are on.
func (f *FirstAccount) Rules(r *web.Request) (validation.Rules, error) {
	passwords, err := actions.LoadPasswordsSwitch(r)
	if err != nil {
		return validation.Rules{}, err
	}
	if !passwords.On {
		f.Password = ""
		return validation.For(f,
			rule.Field(&f.Name, rule.Required, rule.Max(255)),
			rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		), nil
	}
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.Password, rule.Required, rule.Min(8), hash.Password, rule.Confirmed),
	), nil
}

// Store makes the first account on a fresh install without single sign-on,
// and signs it in. Later accounts come from the users:create command.
func Store(r *web.Request) *web.Response {
	install, err := actions.LoadInstallSSO(r)
	if err != nil {
		return web.Fail(err)
	}
	if install.Enabled() {
		return web.Abort(http.StatusNotFound)
	}
	anyone, err := model.Query[models.User]().Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if anyone {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[FirstAccount]()
	if err != nil {
		return web.Fail(err)
	}
	user, err := actions.CreateUser(r, form.Name, form.Email, form.Password, true)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, user, true); err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/")
}
