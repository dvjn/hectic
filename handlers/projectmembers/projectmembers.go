package projectmembers

import (
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/scope"
	"app/models"
)

type Role struct {
	Role models.ProjectRole `json:"role"`
}

func (f *Role) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Role, rule.Required, rule.In(models.Viewer, models.Editor, models.Maintainer)))
}

// Update gives a workspace member a role on the project.
func Update(r *web.Request) *web.Response {
	s, user, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Role]()
	if err != nil {
		return web.Fail(err)
	}
	err = actions.SetProjectRole(r, s.Project, user.ID, form.Role)
	if errors.Is(err, actions.ErrNotAMember) {
		return web.Fail(auth.DenyAsNotFound())
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Back()
}

// Destroy takes back the role the project gave a member.
func Destroy(r *web.Request) *web.Response {
	s, user, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.RemoveProjectRole(r, s.Project, user.ID); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}

func find(r *web.Request) (*scope.Project, *models.User, error) {
	s, err := scope.Locate(r)
	if err != nil {
		return nil, nil, err
	}
	if err := s.Allow(r, models.Maintainer); err != nil {
		return nil, nil, err
	}
	user, err := model.FromRoute[models.User](r, "user")
	if err != nil {
		return nil, nil, err
	}
	return s, &user, nil
}
