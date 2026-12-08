package adminworkspaceadmins

import (
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type NewAdmin struct {
	User int64 `json:"user"`
}

func (f *NewAdmin) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.User, rule.Required))
}

// Store makes one of the workspace's members an admin, for when its admins
// have gone.
func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageAccounts()); err != nil {
		return web.Fail(err)
	}
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[NewAdmin]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.ChangeRole(r, &workspace, form.User, models.Admin); errors.Is(err, actions.ErrNotAMember) {
		return web.Invalid("user", "Not a member. Add them to the workspace first.")
	} else if err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
