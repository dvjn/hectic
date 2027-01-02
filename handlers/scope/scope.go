// Package scope finds the workspace and project a request is about, checks
// the user may see them, and shares what the sidebar shows with the page.
package scope

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/actions"
	"app/engine"
	"app/handlers/oidcsessions"
	"app/models"
)

type Project struct {
	Workspace *models.Workspace
	Project   *models.Project
	Config    *engine.ProjectConfig
	// Role is what the signed-in user may do in the project.
	Role models.ProjectRole
}

// Allow fails unless the user's role on the project is at least min.
func (s *Project) Allow(r *web.Request, min models.ProjectRole) error {
	return auth.Authorize(r, models.OnProject(s.Role, min))
}

// Workspace is the {workspace} in the path, by slug, if the user belongs
// to it.
func Workspace(r *web.Request) (*models.Workspace, error) {
	workspace, err := model.FromRouteBy[models.Workspace](r, "workspace", "slug")
	if err != nil {
		return nil, err
	}
	role, err := models.RoleIn(r, workspace.ID, models.CurrentUser(r).ID)
	if err != nil {
		return nil, err
	}
	if role == "" {
		return nil, auth.DenyAsNotFound()
	}
	if err := requireSSO(r, &workspace, role); err != nil {
		return nil, err
	}
	if last, _ := r.Session().Value[int64](lastWorkspaceKey); last != workspace.ID {
		r.Session().Put(lastWorkspaceKey, workspace.ID)
	}
	shareWorkspace(r, &workspace, role)
	return &workspace, nil
}

const lastWorkspaceKey = "last_workspace"

// Home is the workspace the user opened last this session, else their first
// by name, or nil when they belong to none.
func Home(r *web.Request) (*models.Workspace, error) {
	mine := func() *model.Builder[models.Workspace] { return models.WorkspacesOf(models.CurrentUser(r).ID) }
	if last, ok := r.Session().Value[int64](lastWorkspaceKey); ok {
		workspace, err := mine().WhereEq("id", last).First(r)
		if err == nil {
			return &workspace, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}
	workspace, err := mine().OrderBy("name").First(r)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &workspace, nil
}

// Outside shares the sidebar of a page outside any workspace, such as
// Account: the user's home workspace and its projects, so the way back stays
// at hand. It shares none when they belong to none, or when home wants a
// sign-in through its provider first.
func Outside(r *web.Request) error {
	workspace, err := Home(r)
	if err != nil || workspace == nil {
		return err
	}
	role, err := models.RoleIn(r, workspace.ID, models.CurrentUser(r).ID)
	if err != nil {
		return err
	}
	if err := requireSSO(r, workspace, role); err != nil {
		if errors.As(err, new(signInThrough)) {
			return nil
		}
		return err
	}
	shareWorkspace(r, workspace, role)
	return nil
}

// Around shares the sidebar of an error page: that of the workspace and project
// in its path, as far as the user can open them, or else that of a page
// outside any workspace. A project they can't open looks like a missing one.
func Around(r *web.Request) error {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if parts[0] != "w" || len(parts) < 2 {
		return Outside(r)
	}
	r.SetPathValue("workspace", parts[1])
	if _, err := Workspace(r); err != nil {
		return Outside(r)
	}
	if len(parts) > 2 {
		r.SetPathValue("project", parts[2])
		if _, err := Locate(r); err != nil && web.StatusOf(err) != http.StatusNotFound {
			return err
		}
	}
	return nil
}

// Missing names what a not found page couldn't find.
func Missing(r *web.Request, name string) {
	inertia.Share(r, "missing", name)
}

// requireSSO sends someone who hasn't signed in through the workspace's
// provider this session to it, when the workspace requires that and the
// provider is on. Its admins and instance admins may come in either way, so a
// broken provider can't lock everyone out.
func requireSSO(r *web.Request, workspace *models.Workspace, role models.WorkspaceRole) error {
	if role.Manages() || models.CurrentUser(r).IsAdmin {
		return nil
	}
	required, err := model.Query[models.IdentityProvider]().
		WhereEq("workspace_id", workspace.ID).
		WhereEq("require_sso", true).
		WhereEq("enabled", true).
		Exists(r)
	if err != nil || !required {
		return err
	}
	signedIn, _ := r.Session().Value[[]int64](oidcsessions.SignedInKey)
	if slices.Contains(signedIn, workspace.ID) {
		return nil
	}
	return signInThrough{workspace.Slug}
}

type signInThrough struct{ slug string }

func (signInThrough) Error() string { return "the workspace requires its single sign-on" }

func (e signInThrough) Respond(r *web.Request) *web.Response {
	return inertia.Location("/auth/oidc/w/" + e.slug + "?login_hint=" + url.QueryEscape(models.CurrentUser(r).Email))
}

// Find is the {workspace} and {project} in the path, with the project's
// loaded config.
func Find(r *web.Request) (*Project, error) {
	s, err := Locate(r)
	if err != nil {
		return nil, err
	}
	s.Config, err = actions.LoadedConfig(r, s.Project)
	if err != nil {
		return nil, err
	}
	return s, nil
}

// WorkItem is the work item the request's {item} names, by its key ("SPRINT-4"), or
// by number for a work item under the project's own key.
func (s *Project) WorkItem(r *web.Request) (*models.WorkItem, error) {
	key := r.PathValue("item")
	if _, err := strconv.Atoi(key); err == nil {
		key = s.Project.Key + "-" + key
	}
	item, err := actions.FindWorkItemByKey(r, s.Project, key)
	if errors.Is(err, sql.ErrNoRows) {
		now, lookup := actions.KeyNow(r, s.Project, key)
		if lookup != nil {
			return nil, lookup
		}
		if now != "" && r.Method == http.MethodGet {
			return nil, movedTo("/w/" + s.Workspace.Slug + "/" + s.Project.Key + "/items/" + now)
		}
		Missing(r, key)
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// movedTo sends a page at a work item's old key to its key now, for good.
// Browsers don't keep it: a config can give the old key back, and the redirect
// they kept would then loop with the one from the newer key.
type movedTo string

func (movedTo) Error() string { return "the work item's key changed" }

// StatusCode keeps the redirect out of the log, as a failure of the client's.
func (movedTo) StatusCode() int { return http.StatusNotFound }

func (to movedTo) Respond(r *web.Request) *web.Response {
	if r.URL.RawQuery != "" {
		to += movedTo("?" + r.URL.RawQuery)
	}
	return web.Redirect(string(to)).
		WithStatus(http.StatusMovedPermanently).
		WithHeader("Cache-Control", "no-store")
}

// Locate finds the project without loading its config, which may not load.
func Locate(r *web.Request) (*Project, error) {
	workspace, err := Workspace(r)
	if err != nil {
		return nil, err
	}
	project, err := model.Query[models.Project]().
		WhereEq("workspace_id", workspace.ID).
		WhereEq("key", r.PathValue("project")).
		First(r)
	if err != nil {
		return nil, err
	}
	role, err := models.RoleOn(r, &project, models.CurrentUser(r).ID)
	if err != nil {
		return nil, err
	}
	s := &Project{Workspace: workspace, Project: &project, Role: role}
	if err := s.Allow(r, models.Viewer); err != nil {
		return nil, err
	}
	s.share(r)
	return s, nil
}

// shareWorkspace shares the sidebar of a workspace page: the workspace and its
// projects, with none open.
func shareWorkspace(r *web.Request, workspace *models.Workspace, role models.WorkspaceRole) {
	inertia.Share(r, "workspace", map[string]any{"name": workspace.Name, "slug": workspace.Slug, "role": role})
	inertia.Share(r, "projects", inertia.Lazy(func(ctx context.Context) ([]map[string]any, error) {
		projects, err := models.VisibleProjects(workspace.ID, models.CurrentUser(r).ID).OrderBy("name").Get(ctx)
		if err != nil {
			return nil, err
		}
		list := make([]map[string]any, len(projects))
		for i, p := range projects {
			list[i] = map[string]any{"key": p.Key, "name": p.Name}
		}
		return list, nil
	}))
	inertia.Share(r, "current", "")
	inertia.Share(r, "views", []map[string]any{})
}

// share opens the project in the sidebar. Its views come from the config the
// handler loaded, read when the page renders, or else from the config in
// effect; a config that doesn't load has none.
func (s *Project) share(r *web.Request) {
	inertia.Share(r, "current", s.Project.Key)
	inertia.Share(r, "role", s.Role)
	inertia.Share(r, "views", inertia.Lazy(func(ctx context.Context) ([]map[string]any, error) {
		config := s.Config
		if config == nil {
			var err error
			config, err = actions.LoadedConfig(ctx, s.Project)
			if errors.As(err, new(*engine.Error)) {
				return []map[string]any{}, nil
			}
			if err != nil {
				return nil, err
			}
		}
		return viewLinks(Views(config.Project)), nil
	}))
	inertia.Share(r, "found", found(r, s))
	inertia.Share(r, "preview", preview(r, s))
}

// found is what the command palette offers for ?find=: the project's work
// items whose key or title holds it, newest first and an exact key before the
// rest, loaded only when the palette asks for it in a partial reload.
func found(r *web.Request, s *Project) *inertia.Prop {
	return inertia.Optional(func(ctx context.Context) (map[string]any, error) {
		find := strings.TrimSpace(r.URL.Query().Get("find"))
		out := map[string]any{"find": find, "items": []map[string]any{}}
		if find == "" {
			return out, nil
		}
		items, err := actions.SearchWorkItems(ctx, s.Project, nil, find, models.CurrentUser(r), 0, 20)
		if err != nil {
			return nil, err
		}
		slices.SortStableFunc(items, func(a, b models.WorkItem) int {
			return cmp.Compare(B2i(!strings.EqualFold(a.Key(), find)), B2i(!strings.EqualFold(b.Key(), find)))
		})
		list := make([]map[string]any, len(items))
		for i, t := range items {
			list[i] = map[string]any{"id": t.ID, "key": t.Key(), "title": t.Title, "type": t.Type}
		}
		out["items"] = list
		return out, nil
	})
}

// preview is the work item ?preview= names by key, as the card its links show
// on hover: loaded only when one opens, and null when there's no such work item.
func preview(r *web.Request, s *Project) *inertia.Prop {
	return inertia.Optional(func(ctx context.Context) (any, error) {
		if s.Config == nil {
			return nil, nil
		}
		item, err := actions.FindWorkItemByKey(ctx, s.Project, r.URL.Query().Get("preview"))
		if errors.Is(err, sql.ErrNoRows) || db.IsNotFound(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		p := s.Config.Project
		rows, err := WorkItems(ctx, s.Project, p, []models.WorkItem{item})
		if err != nil {
			return nil, err
		}
		out := map[string]any{"key": item.Key(), "title": item.Title, "type": item.Type, "status": item.Status}
		if t := p.Type(item.Type); t != nil {
			out["type"] = t.Label
		}
		if w := p.WorkflowFor(item.Type); w != nil {
			for _, status := range w.Statuses {
				if status.Name == item.Status {
					out["status"] = status.Label
				}
			}
		}
		people := []map[string]any{}
		for _, f := range p.Fields {
			if f.Kind != engine.UserKind {
				continue
			}
			var names []any
			switch v := rows[0]["fields"].(map[string]any)[f.Name].(type) {
			case map[string]any:
				names = append(names, v["name"])
			case []map[string]any:
				for _, u := range v {
					names = append(names, u["name"])
				}
			}
			if len(names) > 0 {
				people = append(people, map[string]any{"field": f.Label, "names": names})
			}
		}
		out["people"] = people
		return out, nil
	})
}

// Fail sends a change the project's rules refused back to its form, with
// each problem on its field; other errors fail as usual.
func Fail(err error) *web.Response {
	var invalid *actions.Invalid
	if errors.As(err, &invalid) {
		var fields validation.Errors
		for _, key := range slices.Sorted(maps.Keys(invalid.Problems)) {
			fields.Add(key, invalid.Problems[key])
		}
		return web.InvalidErrors(fields)
	}
	return web.Fail(err)
}

// Views are the config's views, or a board by status and a list
// when it declares none.
func Views(p *engine.Project) []*engine.View {
	if len(p.Views) > 0 {
		views := slices.Clone(p.Views)
		slices.SortStableFunc(views, func(a, b *engine.View) int {
			return cmp.Compare(B2i(b.Name == p.Home), B2i(a.Name == p.Home))
		})
		return views
	}
	return []*engine.View{
		{Name: "board", Label: "Board", Layout: engine.BoardLayout, Columns: &engine.Grouping{By: "status"}, Show: []string{"tags"}},
		{Name: "list", Label: "List", Layout: engine.ListLayout, Show: []string{"type", "status"}},
	}
}

// B2i is 1 for true, for sorting.
func B2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func viewLinks(views []*engine.View) []map[string]any {
	out := make([]map[string]any, len(views))
	for i, v := range views {
		out[i] = map[string]any{"name": v.Name, "label": v.Label, "layout": v.Layout}
	}
	return out
}

// WithoutPasswords is a not-found response while the install has passwords
// turned off, for the pages and actions that set or reset one; nil while
// they're on.
func WithoutPasswords(r *web.Request) *web.Response {
	passwords, err := actions.LoadPasswordsSwitch(r)
	if err != nil {
		return web.Fail(err)
	}
	if !passwords.On {
		return web.Abort(http.StatusNotFound)
	}
	return nil
}
