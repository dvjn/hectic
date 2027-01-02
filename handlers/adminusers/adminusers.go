package adminusers

import (
	"cmp"
	"crypto/rand"
	"net/http"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/scope"
	"app/mails"
	"app/models"
)

// Index lists the install's accounts, a page at a time, narrowed by ?q=.
func Index(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageAccounts()); err != nil {
		return web.Fail(err)
	}
	if err := scope.Outside(r); err != nil {
		return web.Fail(err)
	}
	type account struct {
		ID        int64  `json:"id"`
		Name      string `json:"name"`
		Handle    string `json:"handle"`
		Email     string `json:"email"`
		Admin     bool   `json:"admin"`
		Suspended bool   `json:"suspended"`
		Password  bool   `json:"password"`
		SSO       bool   `json:"sso"`
	}
	search := scope.Search(r)
	users, err := scope.Matching(db.Table("users as u"), search, "u.name", "u.handle", "u.email").
		Select("u.id", "u.name", "u.handle", "u.email", "u.is_admin as admin").
		SelectRaw(`u.suspended_at is not null as suspended, u.password is not null as password,
			exists (select 1 from user_identities i where i.user_id = u.id) as sso`).
		OrderBy("u.name").
		OrderBy("u.id").
		Paginate[account](r, r.Page(scope.PageSize))
	if err != nil {
		return web.Fail(err)
	}
	methods, err := actions.LoadSignInMethods(r.Context())
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Users", inertia.Props{
		"users": scope.Page(users, search),
		"codes": methods.EmailsCodes(),
		"q":     search,
		"me":    models.CurrentUser(r).ID,
	})
}

type NewAccount struct {
	Name  string `json:"name"`
	Email string `json:"email" transform:"lowercase"`
	Admin bool   `json:"admin"`
}

func (f *NewAccount) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255), model.Unique[models.User]()),
	)
}

// Store creates an account with a generated password, shown once. With
// passwords off, it has none, and its owner is emailed that it's there.
func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageAccounts()); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[NewAccount]()
	if err != nil {
		return web.Fail(err)
	}
	passwords, err := actions.LoadPasswordsSwitch(r)
	if err != nil {
		return web.Fail(err)
	}
	local, _, _ := strings.Cut(form.Email, "@")
	password := ""
	if passwords.On {
		password = rand.Text()
	}
	user, err := actions.CreateUser(r, cmp.Or(form.Name, local), form.Email, password, form.Admin)
	if err != nil {
		return web.Fail(err)
	}
	if !passwords.On {
		if err := mail.To(user).Send(r, mails.Invite{Name: user.Name, By: models.CurrentUser(r).Name}); err != nil {
			return web.Fail(err)
		}
		inertia.Flash(r, "invited", form.Email)
		return web.Back()
	}
	inertia.Flash(r, "password", map[string]string{"email": form.Email, "password": password})
	return web.Back()
}

type Change struct {
	Admin     *bool `json:"admin"`
	Suspended *bool `json:"suspended"`
}

func (f *Change) Rules() validation.Rules {
	return validation.For(f)
}

// Update makes an account an admin or not, or suspends or restores it. Admins
// can't change their own account here, so there's always one admin left.
func Update(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageAccounts()); err != nil {
		return web.Fail(err)
	}
	user, err := model.FromRoute[models.User](r, "user")
	if err != nil {
		return web.Fail(err)
	}
	if user.ID == models.CurrentUser(r).ID {
		return web.Abort(http.StatusForbidden)
	}
	form, err := r.Validate[Change]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Admin != nil {
		user.IsAdmin = *form.Admin
	}
	if form.Suspended != nil {
		user.SuspendedAt = nil
		if *form.Suspended {
			now := date.Now(r)
			user.SuspendedAt = &now
		}
	}
	if err := model.Save(r, &user); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
