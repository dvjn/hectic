package welcome

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/services"
)

// Show opens the signed-in user's first workspace, or offers to sign in or
// to create one.
func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	var signedInAs *string
	if user != nil {
		signedInAs = &user.Name
		workspace, err := model.Query[models.Workspace]().
			WhereRaw("exists (select 1 from user_workspace w where w.workspace_id = workspaces.id and w.user_id = ?)", user.ID).
			OrderBy("name").
			First(r)
		if err == nil {
			return web.Redirect("/w/" + workspace.Slug)
		}
	}

	return inertia.Render("Welcome", inertia.Props{
		"oidcEnabled": services.From(r).OIDC.Enabled(),
		"signedInAs":  signedInAs,
	})
}
