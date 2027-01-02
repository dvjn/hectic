package accountsignin

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/scope"
	"app/models"
)

// Edit shows the ways the signed-in person signs in: their password, while
// passwords are on, and their SSO.
func Edit(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	passwords, err := actions.LoadPasswordsSwitch(r)
	if err != nil {
		return web.Fail(err)
	}
	connections, providers, err := actions.SSOConnections(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	if !passwords.On && len(connections) == 0 && len(providers) == 0 {
		return web.Abort(http.StatusNotFound)
	}
	if err := scope.Outside(r); err != nil {
		return web.Fail(err)
	}

	connected := make([]map[string]any, len(connections))
	for i, c := range connections {
		connected[i] = map[string]any{"id": c.ID, "name": c.Name, "connected_at": c.CreatedAt}
	}
	available := make([]map[string]any, len(providers))
	for i, p := range providers {
		available[i] = map[string]any{"name": p.Name, "workspace": p.Workspace}
	}
	return inertia.Render("Account/SignIn", inertia.Props{
		"hasPassword": user.Password != nil,
		"connected":   connected,
		"available":   available,
	})
}
