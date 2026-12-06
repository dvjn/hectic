// Package views shows a project's views as their config declares them:
// lists, backlogs, and boards with columns and swimlanes.
package views

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/engine"
	"app/handlers/scope"
	"app/models"
)

// Show renders one view; without a view name it opens the project's home
// view, or a board by status when the config declares no views.
func Show(r *web.Request) *web.Response {
	s, err := scope.Find(r)
	if err != nil {
		return web.Fail(err)
	}
	p := s.Config.Project
	views := scope.Views(p)

	name := r.PathValue("view")
	if name == "" {
		name = cmp.Or(p.Home, views[0].Name)
	}
	i := slices.IndexFunc(views, func(v *engine.View) bool { return v.Name == name })
	if i < 0 {
		return web.Abort(404)
	}
	view := views[i]

	user := models.CurrentUser(r)
	query, skipped := withoutCycles(p, view.Query)
	tasks, err := actions.FindTasks(r, s.Project, query, user)
	if err != nil {
		return web.Fail(err)
	}
	if view.Layout == engine.ListLayout {
		sortTasks(p, tasks, view.Sort)
	}
	rows, err := scope.Tasks(r, s.Project, p, tasks)
	if err != nil {
		return web.Fail(err)
	}
	if err := addComputed(r, s, view, tasks, rows); err != nil {
		return web.Fail(err)
	}
	members, err := scope.Members(r, s.Workspace)
	if err != nil {
		return web.Fail(err)
	}

	props, err := scope.Shell(r, s.Workspace, s)
	if err != nil {
		return web.Fail(err)
	}
	props["schema"] = scope.Schema(p)
	props["members"] = members
	props["tasks"] = rows
	props["view"] = map[string]any{"name": view.Name, "label": view.Label, "layout": view.Layout, "show": view.Show}
	props["skipped"] = skipped
	if view.Layout == engine.BoardLayout {
		board, err := buildBoard(r, s, view, tasks, members, user)
		if err != nil {
			return web.Fail(err)
		}
		props["board"] = board
	}
	return inertia.Render("Views/Show", props)
}

// withoutCycles drops conditions on cycles, which can't run until cycles
// exist, and names what it dropped.
func withoutCycles(p *engine.Project, q engine.Query) (engine.Query, []string) {
	var out engine.Query
	var skipped []string
	for _, c := range q {
		if f := p.Field(c.Key); c.Op == "where" || (f != nil && f.Kind == engine.Cycle) {
			skipped = append(skipped, c.Key)
			continue
		}
		out = append(out, c)
	}
	return out, skipped
}

func addComputed(r *web.Request, s *scope.Project, view *engine.View, tasks []models.Task, rows []map[string]any) error {
	var computed []string
	for _, name := range view.Show {
		if f := s.Config.Project.Field(name); f != nil && f.Kind == engine.Computed {
			computed = append(computed, name)
		}
	}
	if len(computed) == 0 {
		return nil
	}
	for i := range tasks {
		values, err := actions.ComputedFields(r, s.Project, &tasks[i], models.CurrentUser(r))
		if err != nil {
			return err
		}
		fields := rows[i]["fields"].(map[string]any)
		for _, name := range computed {
			if c, ok := values[name]; ok && c.Err == nil {
				fields[name] = c.Value
			}
		}
	}
	return nil
}

// A group is one column or swimlane: which tasks it holds, the statuses a
// drop can move a card into, and the attributes and fields a drop sets.
type group struct {
	Label    string         `json:"label"`
	Statuses []string       `json:"statuses,omitempty"`
	Drop     map[string]any `json:"drop"`
	match    func(t *models.Task) bool
}

func buildBoard(r *web.Request, s *scope.Project, view *engine.View, tasks []models.Task, members []map[string]any, user *models.User) (map[string]any, error) {
	columns, err := groups(r, s, view, view.Columns, tasks, members, user)
	if err != nil {
		return nil, err
	}
	lanes := []group{{match: func(*models.Task) bool { return true }}}
	if view.Swimlanes != nil {
		lanes, err = groups(r, s, view, view.Swimlanes, tasks, members, user)
		if err != nil {
			return nil, err
		}
	}

	cells := make([][][]int64, len(lanes))
	for i := range lanes {
		cells[i] = make([][]int64, len(columns))
		for j := range columns {
			cells[i][j] = []int64{}
		}
	}
	for t := range tasks {
		task := &tasks[t]
		li := slices.IndexFunc(lanes, func(g group) bool { return g.match(task) })
		ci := slices.IndexFunc(columns, func(g group) bool { return g.match(task) })
		if li >= 0 && ci >= 0 {
			cells[li][ci] = append(cells[li][ci], task.ID)
		}
	}
	if view.Swimlanes != nil {
		var keep []int
		for i := range lanes {
			if slices.ContainsFunc(cells[i], func(c []int64) bool { return len(c) > 0 }) || lanes[i].Drop != nil || lanes[i].Statuses != nil {
				keep = append(keep, i)
			}
		}
		var l []group
		var c [][][]int64
		for _, i := range keep {
			l = append(l, lanes[i])
			c = append(c, cells[i])
		}
		lanes, cells = l, c
	}
	return map[string]any{"columns": columns, "lanes": lanes, "swimlanes": view.Swimlanes != nil, "cells": cells}, nil
}

func groups(r *web.Request, s *scope.Project, view *engine.View, g *engine.Grouping, tasks []models.Task, members []map[string]any, user *models.User) ([]group, error) {
	if g == nil {
		return nil, nil
	}
	if g.By == "" {
		return declared(r, s, view, g.Columns, user)
	}
	p := s.Config.Project
	switch g.By {
	case "status":
		var out []group
		seen := map[string]bool{}
		for _, w := range orderedWorkflows(p) {
			for _, st := range w.Statuses {
				if seen[st.Name] {
					continue
				}
				seen[st.Name] = true
				name := st.Name
				out = append(out, group{Label: st.Label, Statuses: []string{name}, match: func(t *models.Task) bool { return t.Status == name }})
			}
		}
		return trimStatuses(out, view, tasks), nil
	case "tags":
		var tags []string
		for _, t := range tasks {
			for _, tag := range t.Tags.V {
				if !slices.Contains(tags, tag) {
					tags = append(tags, tag)
				}
			}
		}
		slices.Sort(tags)
		var out []group
		for _, tag := range tags {
			out = append(out, group{Label: "#" + tag, match: func(t *models.Task) bool { return slices.Contains(t.Tags.V, tag) }})
		}
		return append(out, group{Label: "No Tags", match: func(t *models.Task) bool { return len(t.Tags.V) == 0 }}), nil
	case "parent":
		var ids []int64
		for _, t := range tasks {
			if t.ParentID != nil && !slices.Contains(ids, *t.ParentID) {
				ids = append(ids, *t.ParentID)
			}
		}
		parents, err := model.Query[models.Task]().WhereIn("id", ids).OrderBy("id").Get(r)
		if err != nil {
			return nil, err
		}
		var out []group
		for _, pt := range parents {
			id := pt.ID
			out = append(out, group{Label: pt.Key(s.Project) + " " + pt.Title, Drop: map[string]any{"parent_id": id},
				match: func(t *models.Task) bool { return t.ParentID != nil && *t.ParentID == id }})
		}
		return append(out, group{Label: "No Parent", match: func(t *models.Task) bool { return t.ParentID == nil }}), nil
	}

	f := p.Field(g.By)
	if f == nil {
		return nil, fmt.Errorf("view %s: no field %s", view.Name, g.By)
	}
	none := group{Label: "No " + f.Label, Drop: map[string]any{"fields": map[string]any{f.Name: nil}},
		match: func(t *models.Task) bool { return t.Fields.V[f.Name] == nil }}
	var out []group
	switch f.Kind {
	case engine.Select:
		for _, o := range f.Options {
			name := o.Name
			out = append(out, group{Label: o.Label, Drop: map[string]any{"fields": map[string]any{f.Name: name}},
				match: func(t *models.Task) bool { return t.Fields.V[f.Name] == name }})
		}
	case engine.UserKind:
		for _, m := range members {
			id := m["id"].(int64)
			drop := map[string]any{"fields": map[string]any{f.Name: id}}
			if f.Multiple {
				drop = nil
			}
			out = append(out, group{Label: m["name"].(string), Drop: drop, match: func(t *models.Task) bool { return holds(t.Fields.V[f.Name], id) }})
		}
	default:
		return []group{{Label: f.Label + " (not available yet)", match: func(*models.Task) bool { return true }}}, nil
	}
	return append(out, none), nil
}

// trimStatuses keeps the status columns the view's tasks can be in: those
// its query names, in the order it names them, else every status.
func trimStatuses(columns []group, view *engine.View, tasks []models.Task) []group {
	for _, c := range view.Query {
		if c.Key != "status" || c.Op != "in" {
			continue
		}
		var out []group
		for _, v := range c.Values {
			if i := slices.IndexFunc(columns, func(g group) bool { return g.Statuses[0] == v }); i >= 0 {
				out = append(out, columns[i])
			}
		}
		return out
	}
	return columns
}

// declared columns or lanes each run their `where` with the view's query;
// a task shows in the first one it matches.
func declared(r *web.Request, s *scope.Project, view *engine.View, cols []engine.Column, user *models.User) ([]group, error) {
	base, _ := withoutCycles(s.Config.Project, view.Query)
	var out []group
	for _, c := range cols {
		where, _ := withoutCycles(s.Config.Project, c.Where)
		found, err := actions.FindTasks(r, s.Project, append(slices.Clone(base), where...), user)
		if err != nil {
			return nil, err
		}
		ids := map[int64]bool{}
		for _, t := range found {
			ids[t.ID] = true
		}
		out = append(out, group{Label: c.Label, Statuses: c.Statuses, Drop: dropProps(c.Drop), match: func(t *models.Task) bool { return ids[t.ID] }})
	}
	return out, nil
}

func dropProps(d *engine.Drop) map[string]any {
	if d == nil {
		return nil
	}
	out := map[string]any{}
	if len(d.Fields) > 0 {
		fields := map[string]any{}
		for k, v := range d.Fields {
			switch x := v.(type) {
			case engine.User:
				fields[k] = x.ID
			case engine.TaskRef:
				fields[k] = x.ID
			default:
				fields[k] = v
			}
		}
		out["fields"] = fields
	}
	return out
}

func holds(stored any, id int64) bool {
	switch x := stored.(type) {
	case float64:
		return int64(x) == id
	case []any:
		return slices.ContainsFunc(x, func(v any) bool { return holds(v, id) })
	}
	return false
}

func orderedWorkflows(p *engine.Project) []*engine.Workflow {
	ws := slices.Clone(p.Workflows)
	slices.SortStableFunc(ws, func(a, b *engine.Workflow) int {
		return cmp.Compare(scope.B2i(b.Name == "default"), scope.B2i(a.Name == "default"))
	})
	return ws
}

// sortTasks orders a list view by its sort keys; "-" sorts descending.
func sortTasks(p *engine.Project, tasks []models.Task, keys []string) {
	slices.SortStableFunc(tasks, func(a, b models.Task) int {
		for _, k := range keys {
			desc := strings.HasPrefix(k, "-")
			k = strings.TrimPrefix(k, "-")
			c := compare(p, k, &a, &b)
			if desc {
				c = -c
			}
			if c != 0 {
				return c
			}
		}
		return 0
	})
}

func compare(p *engine.Project, key string, a, b *models.Task) int {
	switch key {
	case "key":
		return cmp.Compare(a.Number, b.Number)
	case "title":
		return cmp.Compare(a.Title, b.Title)
	case "created_at":
		return a.CreatedAt.Compare(b.CreatedAt)
	case "updated_at":
		return a.UpdatedAt.Compare(b.UpdatedAt)
	case "status_changed_at":
		return a.StatusChangedAt.Compare(b.StatusChangedAt)
	}
	f := p.Field(key)
	if f == nil {
		return 0
	}
	av, bv := a.Fields.V[key], b.Fields.V[key]
	if av == nil || bv == nil {
		return cmp.Compare(scope.B2i(av == nil), scope.B2i(bv == nil))
	}
	if f.Kind == engine.Select {
		at := slices.IndexFunc(f.Options, func(o engine.Option) bool { return o.Name == av })
		bt := slices.IndexFunc(f.Options, func(o engine.Option) bool { return o.Name == bv })
		return cmp.Compare(at, bt)
	}
	if x, ok := av.(float64); ok {
		y, _ := bv.(float64)
		return cmp.Compare(x, y)
	}
	return cmp.Compare(fmt.Sprint(av), fmt.Sprint(bv))
}
