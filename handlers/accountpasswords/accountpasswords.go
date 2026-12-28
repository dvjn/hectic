package accountpasswords

import (
	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/scope"
	"app/models"
)

func Edit(r *web.Request) *web.Response {
	if off := scope.WithoutPasswords(r); off != nil {
		return off
	}
	if err := scope.Outside(r); err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Account/Password", inertia.Props{
		"hasPassword": models.CurrentUser(r).Password != nil,
	})
}

type NewPassword struct {
	CurrentPassword string `json:"current_password"`
	Password        string `json:"password"`
}

func (f *NewPassword) Rules(r *web.Request) (validation.Rules, error) {
	rules := []validation.FieldRules{
		rule.Field(&f.Password, rule.Required, rule.Min(8), hash.Password, rule.Confirmed),
	}
	// An account that signs in through single sign-on may set its first
	// password without one to confirm.
	if models.CurrentUser(r).Password != nil {
		rules = append(rules, rule.Field(&f.CurrentPassword, rule.Required, auth.CurrentPassword))
	}
	return validation.For(f, rules...), nil
}

// Update changes the signed-in account's password, which signs it out on
// its other devices.
func Update(r *web.Request) *web.Response {
	if off := scope.WithoutPasswords(r); off != nil {
		return off
	}
	form, err := r.Validate[NewPassword]()
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.UpdatePassword(r, form.Password); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
