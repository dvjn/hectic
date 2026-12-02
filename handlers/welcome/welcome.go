package welcome

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
	"app/services"
)

func Show(r *web.Request) *web.Response {
	var signedInAs *string
	if user := models.CurrentUser(r); user != nil {
		signedInAs = &user.Name
	}

	return inertia.Render("Welcome", inertia.Props{
		"oidcEnabled": services.From(r).OIDC.Enabled(),
		"signedInAs":  signedInAs,
	})
}
