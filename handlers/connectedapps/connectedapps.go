package connectedapps

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/scope"
	"app/models"
)

// Index lists the apps the signed-in person has let act as them, and how
// to connect another.
func Index(r *web.Request) *web.Response {
	if err := scope.Outside(r); err != nil {
		return web.Fail(err)
	}
	grants, err := model.Query[models.OAuthGrant]().
		With("client").
		WhereEq("user_id", models.CurrentUser(r).ID).
		OrderByDesc("created_at").
		OrderByDesc("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	apps := make([]map[string]any, len(grants))
	for i, g := range grants {
		apps[i] = map[string]any{
			"id":           g.ID,
			"name":         g.Client.Name,
			"logo":         g.Client.Logo,
			"connected_at": g.CreatedAt,
			"last_used_at": g.LastUsedAt,
		}
	}
	return inertia.Render("Account/Apps", inertia.Props{
		"apps": apps,
		"mcp":  actions.MCPResource(r),
	})
}

// Destroy disconnects an app, ending its tokens.
func Destroy(r *web.Request) *web.Response {
	grant, err := model.Query[models.OAuthGrant]().
		WhereEq("user_id", models.CurrentUser(r).ID).
		Find(r, r.PathValue("grant"))
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &grant); err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/account/apps")
}
