package adminagents

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/scope"
	"app/models"
)

// Edit shows whether agents can connect to the install, and where.
func Edit(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageAccounts()); err != nil {
		return web.Fail(err)
	}
	if err := scope.Outside(r); err != nil {
		return web.Fail(err)
	}
	agents, err := actions.LoadAgentsSwitch(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Agents", inertia.Props{
		"agents": map[string]any{"enabled": agents.On, "locked": agents.Locked, "mcp": actions.MCPResource(r)},
	})
}

type Switch struct {
	Enabled bool `json:"enabled"`
}

// Update turns agents on or off, unless the environment sets it.
func Update(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageAccounts()); err != nil {
		return web.Fail(err)
	}
	agents, err := actions.LoadAgentsSwitch(r)
	if err != nil {
		return web.Fail(err)
	}
	if agents.Locked != "" {
		return web.Abort(http.StatusForbidden)
	}
	form, err := r.Bind[Switch]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.SaveAgentsSwitch(r, form.Enabled); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
