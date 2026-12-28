package account

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/scope"
	"app/models"
)

func Edit(r *web.Request) *web.Response {
	if err := scope.Outside(r); err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	return inertia.Render("Account/Profile", inertia.Props{
		"account": map[string]any{"name": user.Name, "handle": user.Handle, "email": user.Email},
	})
}

type Profile struct {
	Name   string `json:"name"`
	Handle string `json:"handle"`
}

func (f *Profile) Rules(r *web.Request) (validation.Rules, error) {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Handle, rule.Required, rule.Regex(`^[a-z0-9_-]{2,32}$`).Message("Use 2–32 of a–z, 0–9, _ and -."), model.Unique[models.User]().Ignore(models.CurrentUser(r))),
	), nil
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Profile]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	old := user.Handle
	user.Name, user.Handle = form.Name, form.Handle
	if err := model.Save(r, user); err != nil {
		return web.Fail(err)
	}
	if old != user.Handle {
		// Configs name people by handle, so the old one now finds no one.
		naming, err := actions.ProjectsNaming(r, user, old)
		if err != nil {
			return web.Fail(err)
		}
		if len(naming) > 0 {
			inertia.Flash(r, "renamed", map[string]any{"old": old, "projects": naming})
		}
	}
	return web.Back()
}
