package mcpserver

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions"
	"app/engine"
	"app/models"
)

// place is a project a tool works in, found for the person the agent acts
// as, with their role and the project's config.
type place struct {
	workspace *models.Workspace
	project   *models.Project
	config    *engine.ProjectConfig
	role      models.ProjectRole
}

// findWorkspace is the workspace by slug, when the person belongs to it and
// its SSO lets an agent in.
func findWorkspace(ctx context.Context, slug string) (*models.Workspace, error) {
	user := models.CurrentUser(ctx)
	workspace, err := model.Query[models.Workspace]().WhereEq("slug", slug).First(ctx)
	if db.IsNotFound(err) {
		return nil, fmt.Errorf("no workspace %q among yours; list_workspaces names them", slug)
	}
	if err != nil {
		return nil, err
	}
	role, err := models.RoleIn(ctx, workspace.ID, user.ID)
	if err != nil {
		return nil, err
	}
	if role == "" {
		return nil, fmt.Errorf("no workspace %q among yours; list_workspaces names them", slug)
	}
	if err := actions.CheckAgentSSO(ctx, &workspace, user, role); err != nil {
		return nil, err
	}
	return &workspace, nil
}

// findProject is the project by key, when the person's role on it is at
// least min. Without loadConfig the config isn't loaded, so a maintainer
// can still read and fix one that doesn't load.
func findProject(ctx context.Context, workspaceSlug, key string, min models.ProjectRole, loadConfig bool) (*place, error) {
	workspace, err := findWorkspace(ctx, workspaceSlug)
	if err != nil {
		return nil, err
	}
	project, err := model.Query[models.Project]().WhereEq("workspace_id", workspace.ID).WhereEq("key", key).First(ctx)
	if err != nil && !db.IsNotFound(err) {
		return nil, err
	}
	role := models.NoAccess
	if err == nil {
		if role, err = models.RoleOn(ctx, &project, models.CurrentUser(ctx).ID); err != nil {
			return nil, err
		}
	}
	if role == models.NoAccess {
		return nil, fmt.Errorf("no project %q in %s; list_projects names them", key, workspace.Slug)
	}
	if !role.AtLeast(min) {
		return nil, fmt.Errorf("that needs the %s role on %s, and you're a %s", min, project.Key, role)
	}

	p := &place{workspace: workspace, project: &project, role: role}
	if loadConfig {
		if p.config, err = actions.LoadedConfig(ctx, &project); err != nil {
			return nil, fmt.Errorf("%s's config doesn't load, so its work items can't be used until a maintainer fixes it: %w", project.Key, err)
		}
	}
	return p, nil
}

// workItem is the project's work item by key ("APP-12"), or by number.
func (p *place) workItem(ctx context.Context, key string) (*models.WorkItem, error) {
	if _, err := strconv.Atoi(key); err == nil {
		key = p.project.Key + "-" + key
	}
	item, err := actions.FindWorkItemByKey(ctx, p.project, key)
	if errors.Is(err, sql.ErrNoRows) || db.IsNotFound(err) {
		return nil, fmt.Errorf("no work item %s in %s", key, p.project.Key)
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// resolve turns the references an agent writes into the ids fields store:
// people by handle and work items by key. Ids pass through.
func (p *place) resolve(ctx context.Context, fields map[string]any) error {
	for name, v := range fields {
		f := p.config.Project.Field(name)
		if f == nil {
			continue
		}
		resolved, err := p.resolveValue(ctx, f, v)
		if err != nil {
			return &actions.Invalid{Problems: map[string]string{"fields." + name: err.Error()}}
		}
		fields[name] = resolved
	}
	return nil
}

func (p *place) resolveValue(ctx context.Context, f *engine.Field, v any) (any, error) {
	if f.Kind != engine.UserKind && f.Kind != engine.WorkItemKind {
		return v, nil
	}
	one := func(x any) (any, error) {
		s, ok := x.(string)
		if !ok {
			return x, nil
		}
		if f.Kind == engine.UserKind {
			return p.personID(ctx, s)
		}
		item, err := p.workItem(ctx, s)
		if err != nil {
			return nil, err
		}
		return item.ID, nil
	}
	list, ok := v.([]any)
	if !ok {
		return one(v)
	}
	out := make([]any, len(list))
	for i, x := range list {
		var err error
		if out[i], err = one(x); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// personID is the workspace member with this handle ("ada" or "@ada").
func (p *place) personID(ctx context.Context, handle string) (int64, error) {
	if len(handle) > 0 && handle[0] == '@' {
		handle = handle[1:]
	}
	ids, err := db.Select[int64](ctx, `
		select u.id from users u join user_workspace w on w.user_id = u.id
		where w.workspace_id = ? and u.handle = ?`, p.workspace.ID, handle)
	if err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, fmt.Errorf("no member @%s in %s", handle, p.workspace.Slug)
	}
	return ids[0], nil
}
