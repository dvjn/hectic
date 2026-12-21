package adminuserpasswords

import (
	"crypto/rand"

	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/handlers/scope"
	"app/models"
)

// Store gives an account a new generated password, shown once, which signs
// it out everywhere.
func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageAccounts()); err != nil {
		return web.Fail(err)
	}
	if off := scope.WithoutPasswords(r); off != nil {
		return off
	}
	user, err := model.FromRoute[models.User](r, "user")
	if err != nil {
		return web.Fail(err)
	}
	password := rand.Text()
	hashed, err := hash.Make(r, password)
	if err != nil {
		return web.Fail(err)
	}
	user.Password = &hashed
	if err := model.Save(r, &user); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "password", map[string]string{"email": user.Email, "password": password})
	return web.Back()
}
