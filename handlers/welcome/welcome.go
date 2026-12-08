package welcome

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/handlers/scope"
	"app/models"
)

// Show opens the workspace the signed-in user was in last, or offers to
// create their first.
func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.RedirectRoute("login")
	}
	workspace, err := scope.Home(r)
	if err != nil {
		return web.Fail(err)
	}
	if workspace != nil {
		return web.Redirect("/w/" + workspace.Slug)
	}

	return inertia.Render("Welcome", inertia.Props{"signedInAs": user.Name})
}
