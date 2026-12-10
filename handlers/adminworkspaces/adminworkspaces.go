package adminworkspaces

import (
	"context"
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/web"

	"app/handlers/scope"
	"app/models"
)

// Index lists every workspace on the install, a page at a time, narrowed by
// ?q=: its admins, how many members it has and how they sign in. An instance
// admin sees their own role in each, which is all that lets them open one. A
// row's Make Admin picker searches the members of the workspace ?workspace=
// names.
func Index(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageAccounts()); err != nil {
		return web.Fail(err)
	}
	if err := scope.Outside(r); err != nil {
		return web.Fail(err)
	}
	type workspace struct {
		ID      int64  `json:"id"`
		Name    string `json:"name"`
		Slug    string `json:"slug"`
		Admin   string `json:"admin"`
		Admins  int64  `json:"admins"`
		Members int64  `json:"members"`
		// SSO is "on", "off" for a provider switched off, or "none".
		SSO     string                `json:"sso"`
		Domains string                `json:"domains"`
		Role    *models.WorkspaceRole `json:"role"`
	}
	search := scope.Search(r)
	props := inertia.Props{"q": search}
	if id, err := strconv.ParseInt(r.URL.Query().Get("workspace"), 10, 64); err == nil {
		picked, err := model.Query[models.Workspace]().Find(r, id)
		if err != nil {
			return web.Fail(err)
		}
		props["people"] = scope.People(r, &picked)
	}
	props["workspaces"] = inertia.Lazy(func(ctx context.Context) (*pagination.Paginator[workspace], error) {
		workspaces, err := scope.Matching(db.Table("workspaces as ws"), search, "ws.name", "a.name", "a.handle").
			LeftJoinOn("users as a", func(q *db.Query) *db.Query {
				return q.WhereRaw(`a.id = (select fa.user_id from user_workspace fa join users fu on fu.id = fa.user_id
					where fa.workspace_id = ws.id and fa.role = ? order by fu.name, fu.id limit 1)`, models.Admin)
			}).
			LeftJoinOn("user_workspace as me", func(q *db.Query) *db.Query {
				return q.WhereColumn("me.workspace_id", "=", "ws.id").WhereEq("me.user_id", models.CurrentUser(r).ID)
			}).
			Select("ws.id", "ws.name", "ws.slug", "me.role as role").
			SelectRaw(`coalesce(a.name, '') as admin,
			(select count(*) from user_workspace m where m.workspace_id = ws.id and m.role = 'admin') as admins,
			(select count(*) from user_workspace m where m.workspace_id = ws.id) as members,
			coalesce((select case when p.enabled then 'on' else 'off' end from identity_providers p where p.workspace_id = ws.id), 'none') as sso,
			coalesce((select string_agg(c.domain, ', ' order by c.domain) from domain_claims c
				where c.workspace_id = ws.id and c.verified_at is not null), '') as domains`).
			OrderBy("ws.name").
			OrderBy("ws.id").
			Paginate[workspace](ctx, r.Page(scope.PageSize))
		if err != nil {
			return nil, err
		}
		return scope.Page(workspaces, search), nil
	})
	return inertia.Render("Admin/Workspaces", props)
}
