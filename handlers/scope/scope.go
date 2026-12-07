// Package scope finds the workspace and project a request is about, checks
// the user may see them, and builds the props every project page shares.
package scope

import (
	"cmp"
	"errors"
	"maps"
	"slices"
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/actions"
	"app/engine"
	"app/models"
)

type Project struct {
	Workspace *models.Workspace
	Project   *models.Project
	Config    *engine.ProjectConfig
}

// Workspace is the {workspace} in the path, by slug, if the user belongs
// to it.
func Workspace(r *web.Request) (*models.Workspace, error) {
	workspace, err := model.FromRouteBy[models.Workspace](r, "workspace", "slug")
	if err != nil {
		return nil, err
	}
	if err := auth.Authorize(r, models.ViewWorkspace(r, &workspace)); err != nil {
		return nil, err
	}
	return &workspace, nil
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
	if err != nil {
		return nil, err
	}
	return &item, nil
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
	return &Project{Workspace: workspace, Project: &project}, nil
}

// Shell is what the sidebar shows: the workspace's projects, and the views
// of the one open, if any.
func Shell(r *web.Request, workspace *models.Workspace, open *Project) (inertia.Props, error) {
	projects, err := model.Query[models.Project]().WhereEq("workspace_id", workspace.ID).OrderBy("name").Get(r)
	if err != nil {
		return nil, err
	}
	list := make([]map[string]any, len(projects))
	for i, p := range projects {
		list[i] = map[string]any{"key": p.Key, "name": p.Name}
	}
	props := inertia.Props{
		"workspace": map[string]any{"name": workspace.Name, "slug": workspace.Slug},
		"projects":  list,
		"current":   "",
		"views":     []map[string]any{},
		"targets":   []map[string]any{},
		"choices":   map[string][]int64{},
	}
	if open != nil {
		props["current"] = open.Project.Key
		if open.Config != nil {
			props["views"] = viewLinks(Views(open.Config.Project))
			targets, err := Targets(r, open.Project, open.Config.Project)
			if err != nil {
				return nil, err
			}
			props["targets"] = targets
			choices, err := Choices(r, open.Project, open.Config.Project)
			if err != nil {
				return nil, err
			}
			props["choices"] = choices
		}
	}
	return props, nil
}

// Choices are the work items each work item field with a choices query offers, by
// field name. Fields without one offer every target of their types.
func Choices(r *web.Request, project *models.Project, p *engine.Project) (map[string][]int64, error) {
	out := map[string][]int64{}
	for _, f := range p.Fields {
		if f.Kind != engine.WorkItemKind || f.Choices == nil {
			continue
		}
		q := f.Choices
		if len(f.To) > 0 {
			types := make([]any, len(f.To))
			for i, t := range f.To {
				types[i] = t
			}
			q = append(engine.Query{{Key: "type", Op: "in", Values: types}}, q...)
		}
		found, err := actions.FindWorkItems(r, project, q, models.CurrentUser(r))
		if err != nil {
			return nil, err
		}
		ids := make([]int64, len(found))
		for i, t := range found {
			ids[i] = t.ID
		}
		out[f.Name] = ids
	}
	return out, nil
}

// Targets are the work items work item fields can point to by type (sprints,
// milestones, epics), for their pickers, in their workflow's status order:
// each with its status label, to group by.
func Targets(r *web.Request, project *models.Project, p *engine.Project) ([]map[string]any, error) {
	var types []string
	for _, f := range p.Fields {
		if f.Kind == engine.WorkItemKind {
			for _, t := range f.To {
				if !slices.Contains(types, t) {
					types = append(types, t)
				}
			}
		}
	}
	out := []map[string]any{}
	if len(types) == 0 {
		return out, nil
	}
	found, err := model.Query[models.WorkItem]().WhereEq("project_id", project.ID).WhereIn("type", types).OrderBy("id").Get(r)
	if err != nil {
		return nil, err
	}
	position := func(t models.WorkItem) int {
		if w := p.WorkflowFor(t.Type); w != nil {
			return slices.IndexFunc(w.Statuses, func(st engine.Status) bool { return st.Name == t.Status })
		}
		return 0
	}
	slices.SortStableFunc(found, func(a, b models.WorkItem) int { return cmp.Compare(position(a), position(b)) })
	for _, t := range found {
		label := t.Status
		if w := p.WorkflowFor(t.Type); w != nil {
			if i := position(t); i >= 0 {
				label = w.Statuses[i].Label
			}
		}
		out = append(out, map[string]any{"id": t.ID, "key": t.Key(project), "title": t.Title, "type": t.Type, "status": label})
	}
	return out, nil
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
