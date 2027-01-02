package mcpserver

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.laravel.com/model"

	"app/actions"
	"app/engine"
	"app/handlers/scope"
	"app/models"
)

const (
	defaultPage = 50
	maxPage     = 100
	historySize = 20
)

func addReadTools(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_workspaces",
		Description: "List the workspaces you belong to, by name and slug.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, listWorkspaces)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_projects",
		Description: "List the projects of a workspace that you can open, by key and name.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, listProjects)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_project",
		Description: "Describe a project: its work item types, workflows with their statuses and transitions, fields, commands, views, quick filters and automations (hooks, scheduled jobs, commands and computed fields), and your role on it. A maintainer reads the whole config with get_project_config.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, getProject)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "search_work_items",
		Description: "Find a project's work items, newest first: those a view shows, narrowed by text in the key or title and by quick filters. Pass the returned cursor to get the next page.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, searchWorkItems)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_work_item",
		Description: "Get a work item by key, with its fields, computed fields, parent, children and recent history.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, getWorkItem)
}

type workspaceIn struct {
	Workspace string `json:"workspace" jsonschema:"the workspace's slug"`
}

type projectIn struct {
	Workspace string `json:"workspace" jsonschema:"the workspace's slug"`
	Project   string `json:"project" jsonschema:"the project's key, such as APP"`
}

func listProjects(ctx context.Context, _ *mcp.CallToolRequest, in workspaceIn) (*mcp.CallToolResult, result, error) {
	workspace, err := findWorkspace(ctx, in.Workspace)
	if err != nil {
		return nil, nil, err
	}
	projects, err := models.VisibleProjects(workspace.ID, models.CurrentUser(ctx).ID).OrderBy("name").Get(ctx)
	if err != nil {
		return nil, nil, err
	}
	list := make([]result, len(projects))
	for i, p := range projects {
		list[i] = result{"key": p.Key, "name": p.Name}
	}
	return nil, result{"projects": list}, nil
}

func getProject(ctx context.Context, _ *mcp.CallToolRequest, in projectIn) (*mcp.CallToolResult, result, error) {
	p, err := findProject(ctx, in.Workspace, in.Project, models.Viewer, true)
	if err != nil {
		return nil, nil, err
	}
	out := schema(p.config.Project)
	out["views"] = views(p.config.Project)
	out["filters"] = filters(p.config.Project)
	out["automations"] = automations(p.config.Project)
	out["role"] = p.role
	return nil, out, nil
}

// schema is scope.Schema with no icons past the names of the types', which
// agents have no use for.
func schema(project *engine.Project) result {
	out := scope.Schema(project)
	for _, key := range []string{"workflows", "fields", "commands"} {
		withoutIcons(out[key])
	}
	for i, t := range out["types"].([]map[string]any) {
		t["icon"] = project.Types[i].Icon.Name
	}
	return out
}

func withoutIcons(v any) {
	switch v := v.(type) {
	case map[string]any:
		delete(v, "icon")
		for _, inner := range v {
			withoutIcons(inner)
		}
	case []map[string]any:
		for _, inner := range v {
			withoutIcons(inner)
		}
	}
}

func views(project *engine.Project) []result {
	out := []result{}
	for _, v := range scope.Views(project) {
		view := result{"name": v.Name, "label": v.Label, "layout": v.Layout}
		if v.Starts != "" {
			view["starts"] = v.Starts
		}
		if v.Ends != "" {
			view["ends"] = v.Ends
		}
		if v.Filters != nil {
			view["filters"] = v.Filters
		}
		out = append(out, view)
	}
	return out
}

func filters(project *engine.Project) []result {
	out := []result{}
	for _, f := range project.Filters {
		out = append(out, result{"name": f.Name, "label": f.Label})
	}
	return out
}

// automations is what runs on its own in a project, so an agent knows what
// a change may set off.
func automations(project *engine.Project) result {
	hooks := []result{}
	for _, h := range project.Hooks {
		hook := result{"name": h.Name, "runs": h.Phase + " " + h.Event}
		if h.Description != "" {
			hook["description"] = h.Description
		}
		for key, list := range map[string][]string{
			"types": h.Filter.Types, "from": h.Filter.From, "to": h.Filter.To,
			"transitions": h.Filter.Transitions, "fields": h.Filter.Fields,
		} {
			if len(list) > 0 {
				hook[key] = list
			}
		}
		hooks = append(hooks, hook)
	}
	jobs := []result{}
	for _, j := range project.Jobs {
		job := result{"name": j.Name, "schedule": j.When.Spec}
		if j.Description != "" {
			job["description"] = j.Description
		}
		jobs = append(jobs, job)
	}
	commands := []string{}
	for _, c := range project.Commands {
		commands = append(commands, c.Name)
	}
	computed := []string{}
	for _, f := range project.Fields {
		if f.Kind == engine.Computed {
			computed = append(computed, f.Name)
		}
	}
	return result{"hooks": hooks, "jobs": jobs, "commands": commands, "computed": computed}
}

type searchIn struct {
	Workspace string   `json:"workspace" jsonschema:"the workspace's slug"`
	Project   string   `json:"project" jsonschema:"the project's key, such as APP"`
	Text      string   `json:"text,omitempty" jsonschema:"text the key or title contains"`
	View      string   `json:"view,omitempty" jsonschema:"a view's name, to find only the work items it shows"`
	Filters   []string `json:"filters,omitempty" jsonschema:"quick filters' names, to find only the work items all of them keep; get_project names them"`
	Cursor    string   `json:"cursor,omitempty" jsonschema:"the cursor a previous page returned"`
	Limit     int      `json:"limit,omitempty" jsonschema:"how many to return, at most 100; 50 by default"`
}

func searchWorkItems(ctx context.Context, _ *mcp.CallToolRequest, in searchIn) (*mcp.CallToolResult, result, error) {
	p, err := findProject(ctx, in.Workspace, in.Project, models.Viewer, true)
	if err != nil {
		return nil, nil, err
	}
	var q engine.Query
	if in.View != "" {
		v := p.config.Project.View(in.View)
		if v == nil {
			return nil, nil, fmt.Errorf("no view %q in %s; get_project names them", in.View, p.project.Key)
		}
		q = v.Query
	}
	for _, name := range in.Filters {
		f := p.config.Project.Filter(name)
		if f == nil {
			return nil, nil, fmt.Errorf("no quick filter %q in %s; get_project names them", name, p.project.Key)
		}
		q = append(slices.Clone(q), f.Where...)
	}
	var before int64
	if in.Cursor != "" {
		if before, err = strconv.ParseInt(in.Cursor, 10, 64); err != nil || before <= 0 {
			return nil, nil, fmt.Errorf("cursor %q isn't one a search returned", in.Cursor)
		}
	}
	limit := in.Limit
	if limit <= 0 {
		limit = defaultPage
	}
	limit = min(limit, maxPage)

	items, err := actions.SearchWorkItems(ctx, p.project, q, in.Text, models.CurrentUser(ctx), before, limit+1)
	if err != nil {
		return nil, nil, err
	}
	out := result{}
	if len(items) > limit {
		items = items[:limit]
		out["cursor"] = strconv.FormatInt(items[limit-1].ID, 10)
	}
	rows, err := scope.WorkItems(ctx, p.project, p.config.Project, items)
	if err != nil {
		return nil, nil, err
	}
	list := make([]result, len(rows))
	for i, row := range rows {
		list[i] = brief(row)
	}
	out["work_items"] = list
	return nil, out, nil
}

type workItemIn struct {
	Workspace string `json:"workspace" jsonschema:"the workspace's slug"`
	Project   string `json:"project" jsonschema:"the project's key, such as APP"`
	Key       string `json:"key" jsonschema:"the work item's key, such as APP-12"`
}

func getWorkItem(ctx context.Context, _ *mcp.CallToolRequest, in workItemIn) (*mcp.CallToolResult, result, error) {
	p, err := findProject(ctx, in.Workspace, in.Project, models.Viewer, true)
	if err != nil {
		return nil, nil, err
	}
	item, err := p.workItem(ctx, in.Key)
	if err != nil {
		return nil, nil, err
	}
	out, err := p.describe(ctx, item)
	if err != nil {
		return nil, nil, err
	}

	computed, err := actions.ComputedFields(ctx, p.project, []models.WorkItem{*item}, models.CurrentUser(ctx))
	if err != nil {
		return nil, nil, err
	}
	values := result{}
	for name, c := range computed[0] {
		if c.Err != nil {
			values[name] = result{"error": c.Err.Error()}
		} else if d, ok := c.Value.(time.Duration); ok {
			values[name] = d.String()
		} else {
			values[name] = c.Value
		}
	}
	out["computed"] = values

	children, err := model.Query[models.WorkItem]().WhereEq("parent_id", item.ID).OrderBy("id").Get(ctx)
	if err != nil {
		return nil, nil, err
	}
	kids := make([]result, len(children))
	for i, c := range children {
		kids[i] = result{"key": c.Key(), "title": c.Title, "type": c.Type, "status": c.Status}
	}
	out["children"] = kids

	if out["history"], err = p.history(ctx, item); err != nil {
		return nil, nil, err
	}
	return nil, out, nil
}

// describe is a work item as the pages show it, by key: people by handle
// and work items by key and title.
func (p *place) describe(ctx context.Context, item *models.WorkItem) (result, error) {
	rows, err := scope.WorkItems(ctx, p.project, p.config.Project, []models.WorkItem{*item})
	if err != nil {
		return nil, err
	}
	row := rows[0]
	delete(row, "id")
	delete(row, "number")
	if parent, ok := row["parent"].(map[string]any); ok {
		row["parent"] = result{"key": parent["key"], "title": parent["title"]}
	}
	fields := row["fields"].(map[string]any)
	for name, v := range fields {
		if f := p.config.Project.Field(name); f == nil || f.Kind != engine.UserKind {
			continue
		}
		switch x := v.(type) {
		case map[string]any:
			fields[name] = person(x)
		case []map[string]any:
			people := make([]result, len(x))
			for i, u := range x {
				people[i] = person(u)
			}
			fields[name] = people
		}
	}
	return row, nil
}

func person(u map[string]any) result {
	return result{"handle": atHandle(u["handle"].(string)), "name": u["name"]}
}

// atHandle is a handle as people write it, and as personID reads it back.
func atHandle(handle string) string { return "@" + handle }

// brief is a work item in a list: what tells it apart, without its
// description and fields.
func brief(row map[string]any) result {
	out := result{"key": row["key"], "title": row["title"], "type": row["type"], "status": row["status"], "tags": row["tags"]}
	if parent, ok := row["parent"].(map[string]any); ok {
		out["parent"] = parent["key"]
	}
	return out
}

// history is the work item's latest changes, newest first, with people by
// handle and work items by key, as the other tools take them.
func (p *place) history(ctx context.Context, item *models.WorkItem) ([]result, error) {
	changes, err := model.Query[models.WorkItemChange]().WhereEq("work_item_id", item.ID).OrderByDesc("id").Limit(historySize).Get(ctx)
	if err != nil {
		return nil, err
	}
	people, items := scope.Mentioned(p.config.Project, changes)
	handles, keys := map[int64]string{}, map[int64]string{}
	if len(people) > 0 {
		users, err := model.Query[models.User]().WhereIn("id", people).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, u := range users {
			handles[u.ID] = atHandle(u.Handle)
		}
	}
	if len(items) > 0 {
		found, err := model.Query[models.WorkItem]().WhereEq("project_id", p.project.ID).WhereIn("id", items).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, t := range found {
			keys[t.ID] = t.Key()
		}
	}
	out := make([]result, len(changes))
	for i, c := range changes {
		diff := make(map[string]models.Diff, len(c.Diff.V))
		for key, d := range c.Diff.V {
			switch scope.RefersTo(p.config.Project, key) {
			case engine.UserKind:
				d = models.Diff{Old: named(d.Old, handles), New: named(d.New, handles)}
			case engine.WorkItemKind:
				d = models.Diff{Old: named(d.Old, keys), New: named(d.New, keys)}
			}
			diff[key] = d
		}
		row := result{"kind": c.Kind, "at": c.CreatedAt, "changes": diff}
		if c.FromStatus != nil {
			row["from"] = *c.FromStatus
		}
		if c.ToStatus != nil {
			row["to"] = *c.ToStatus
		}
		if c.Comment != nil {
			row["comment"] = *c.Comment
		}
		if c.ActorID != nil {
			row["by"] = handles[*c.ActorID]
		}
		if src := c.Source.V; src.Kind != "user" {
			row["source"] = strings.TrimSpace(src.Kind + " " + src.Name)
		}
		if app := c.Source.V.App; app != "" {
			row["via"] = app
		}
		out[i] = row
	}
	return out, nil
}

// named is a diff value with each id, alone or in a list, replaced by what it
// names, or "(deleted)" when that's gone.
func named(v any, names map[int64]string) any {
	ids := scope.IDs(v)
	if len(ids) == 0 {
		return v
	}
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = cmp.Or(names[id], "(deleted)")
	}
	if _, list := v.([]any); !list {
		return out[0]
	}
	return out
}
