package workspacememberships

import (
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Destroy takes the signed-in user out of the workspace and its projects.
// Its last admin can't leave: the workspace would have none.
func Destroy(r *web.Request) *web.Response {
	workspace, err := model.FromRouteBy[models.Workspace](r, "workspace", "slug")
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	role, err := models.RoleIn(r, workspace.ID, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	if role == "" {
		return web.Fail(auth.DenyAsNotFound())
	}
	if err := actions.RemoveMember(r, &workspace, user.ID); errors.Is(err, actions.ErrLastAdmin) {
		return web.Invalid("leave", err.Error())
	} else if err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/workspaces")
}
