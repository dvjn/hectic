// Package views shows a project's views as their config declares them:
// lists and backlogs, split into sections or not, and boards with columns
// and swimlanes.
package views

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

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

	props, err := scope.Shell(r, s.Workspace, s)
	if err != nil {
		return web.Fail(err)
	}
	props["schema"] = scope.Schema(p)
	viewProps := map[string]any{"name": view.Name, "label": view.Label, "layout": view.Layout, "show": view.Show, "new": view.New}
	if view.Sections != nil {
		viewProps["sectionShow"] = view.Sections.Show
	}
	props["view"] = viewProps

	// The work items, board and sections come from one load, run only when a
	// response includes them: a picker's partial reload for matches skips it.
	load := sync.OnceValues(func() (*page, error) { return loadPage(r, s, view) })
	props["members"] = inertia.Lazy(func(context.Context) ([]map[string]any, error) {
		pg, err := load()
		if err != nil {
			return nil, err
		}
		return pg.members, nil
	})
	props["items"] = inertia.Lazy(func(context.Context) ([]map[string]any, error) {
		pg, err := load()
		if err != nil {
			return nil, err
		}
		return pg.rows, nil
	})
	if view.Layout == engine.BoardLayout {
		props["board"] = inertia.Lazy(func(context.Context) (map[string]any, error) {
			pg, err := load()
			if err != nil {
				return nil, err
			}
			return pg.board, nil
		})
	}
	if view.Sections != nil {
		props["sections"] = inertia.Lazy(func(context.Context) ([]section, error) {
			pg, err := load()
			if err != nil {
				return nil, err
			}
			return pg.sections, nil
		})
	}
	props["matches"] = scope.Matches(r, s)
	return inertia.Render("Views/Show", props)
}

type page struct {
	members  []map[string]any
	rows     []map[string]any
	board    map[string]any
	sections []section
}

func loadPage(r *web.Request, s *scope.Project, view *engine.View) (*page, error) {
	p := s.Config.Project
	user := models.CurrentUser(r)
	items, err := actions.FindWorkItems(r, s.Project, view.Query, user)
	if err != nil {
		return nil, err
	}
	if view.Layout == engine.ListLayout {
		sortWorkItems(p, items, view.Sort)
	}
	pg := &page{}
	if pg.rows, err = scope.WorkItems(r, s.Project, p, items); err != nil {
		return nil, err
	}
	if err := addComputed(r, s, view, items, pg.rows); err != nil {
		return nil, err
	}
	if pg.members, err = scope.Members(r, s.Workspace); err != nil {
		return nil, err
	}
	if view.Layout == engine.BoardLayout {
		if pg.board, err = buildBoard(r, s, view, items, pg.members, user); err != nil {
			return nil, err
		}
	}
	if view.Sections != nil {
		if pg.sections, err = buildSections(r, s, view, items, pg.members, user); err != nil {
			return nil, err
		}
	}
	return pg, nil
}

func addComputed(r *web.Request, s *scope.Project, view *engine.View, items []models.WorkItem, rows []map[string]any) error {
	var computed []string
	for _, name := range view.Show {
		if f := s.Config.Project.Field(name); f != nil && f.Kind == engine.Computed {
			computed = append(computed, name)
		}
	}
	if len(computed) == 0 {
		return nil
	}
	for i := range items {
		values, err := actions.ComputedFields(r, s.Project, &items[i], models.CurrentUser(r))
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

// A group is one column, swimlane or section: which work items it holds, the
// statuses a drop can move a work item into, and the attributes and fields a
// drop sets.
type group struct {
	Label    string         `json:"label"`
	Statuses []string       `json:"statuses,omitempty"`
	Drop     map[string]any `json:"drop"`
	// WorkItem is the work item the group stands for, when grouped by parent or a
	// work item field, for its heading.
	WorkItem map[string]any `json:"item,omitempty"`
	match    func(t *models.WorkItem) bool
}

type section struct {
	group
	WorkItems []int64 `json:"items"`
}

// buildSections puts each work item in the first section it matches, keeping the
// view's order within each.
func buildSections(r *web.Request, s *scope.Project, view *engine.View, items []models.WorkItem, members []map[string]any, user *models.User) ([]section, error) {
	gs, err := groups(r, s, view, view.Sections, items, members, user)
	if err != nil {
		return nil, err
	}
	out := make([]section, len(gs))
	for i, g := range gs {
		out[i] = section{group: g, WorkItems: []int64{}}
	}
	for t := range items {
		item := &items[t]
		if i := slices.IndexFunc(gs, func(g group) bool { return g.match(item) }); i >= 0 {
			out[i].WorkItems = append(out[i].WorkItems, item.ID)
		}
	}
	return out, nil
}

func buildBoard(r *web.Request, s *scope.Project, view *engine.View, items []models.WorkItem, members []map[string]any, user *models.User) (map[string]any, error) {
	columns, err := groups(r, s, view, view.Columns, items, members, user)
	if err != nil {
		return nil, err
	}
	lanes := []group{{match: func(*models.WorkItem) bool { return true }}}
	if view.Swimlanes != nil {
		lanes, err = groups(r, s, view, view.Swimlanes, items, members, user)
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
	for t := range items {
		item := &items[t]
		li := slices.IndexFunc(lanes, func(g group) bool { return g.match(item) })
		ci := slices.IndexFunc(columns, func(g group) bool { return g.match(item) })
		if li >= 0 && ci >= 0 {
			cells[li][ci] = append(cells[li][ci], item.ID)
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

func groups(r *web.Request, s *scope.Project, view *engine.View, g *engine.Grouping, items []models.WorkItem, members []map[string]any, user *models.User) ([]group, error) {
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
		for _, w := range orderedWorkflows(p, view) {
			for _, st := range w.Statuses {
				if seen[st.Name] {
					continue
				}
				seen[st.Name] = true
				name := st.Name
				out = append(out, group{Label: st.Label, Statuses: []string{name}, match: func(t *models.WorkItem) bool { return t.Status == name }})
			}
		}
		return trimStatuses(out, view, items), nil
	case "tags":
		var tags []string
		for _, t := range items {
			for _, tag := range t.Tags.V {
				if !slices.Contains(tags, tag) {
					tags = append(tags, tag)
				}
			}
		}
		slices.Sort(tags)
		var out []group
		for _, tag := range tags {
			out = append(out, group{Label: "#" + tag, match: func(t *models.WorkItem) bool { return slices.Contains(t.Tags.V, tag) }})
		}
		return append(out, group{Label: "No Tags", match: func(t *models.WorkItem) bool { return len(t.Tags.V) == 0 }}), nil
	case "parent":
		var held []int64
		for _, t := range items {
			if t.ParentID != nil {
				held = append(held, *t.ParentID)
			}
		}
		parents, rows, err := targets(r, s, g, held, nil, user)
		if err != nil {
			return nil, err
		}
		var out []group
		for _, pt := range parents {
			id := pt.ID
			out = append(out, group{Label: pt.Title, Drop: map[string]any{"parent_id": id}, WorkItem: rows[id],
				match: func(t *models.WorkItem) bool { return t.ParentID != nil && *t.ParentID == id }})
		}
		return append(out, group{Label: "No Parent", match: func(t *models.WorkItem) bool { return t.ParentID == nil }}), nil
	}

	f := p.Field(g.By)
	if f == nil {
		return nil, fmt.Errorf("view %s: no field %s", view.Name, g.By)
	}
	none := group{Label: "No " + f.Label, Drop: map[string]any{"fields": map[string]any{f.Name: nil}},
		match: func(t *models.WorkItem) bool { return t.Fields.V[f.Name] == nil }}
	var out []group
	switch f.Kind {
	case engine.Select:
		for _, o := range f.Options {
			name := o.Name
			out = append(out, group{Label: o.Label, Drop: map[string]any{"fields": map[string]any{f.Name: name}},
				match: func(t *models.WorkItem) bool { return t.Fields.V[f.Name] == name }})
		}
	case engine.UserKind:
		for _, m := range members {
			id := m["id"].(int64)
			drop := map[string]any{"fields": map[string]any{f.Name: id}}
			if f.Multiple {
				drop = nil
			}
			out = append(out, group{Label: m["name"].(string), Drop: drop, match: func(t *models.WorkItem) bool { return holds(t.Fields.V[f.Name], id) }})
		}
	case engine.WorkItemKind:
		var held []int64
		for _, t := range items {
			held = append(held, ids(t.Fields.V[f.Name])...)
		}
		found, rows, err := targets(r, s, g, held, f.To, user)
		if err != nil {
			return nil, err
		}
		for _, pt := range found {
			id := pt.ID
			drop := map[string]any{"fields": map[string]any{f.Name: id}}
			if f.Multiple {
				drop = nil
			}
			out = append(out, group{Label: pt.Title, Drop: drop, WorkItem: rows[id],
				match: func(t *models.WorkItem) bool { return holds(t.Fields.V[f.Name], id) }})
		}
	default:
		// Config loading refuses grouping by any other kind of field.
		return nil, fmt.Errorf("view %s: can't group by %s, a %s field", view.Name, f.Name, f.Kind)
	}
	return append(out, none), nil
}

// targets are the work items a grouping by parent or a work item field makes groups
// for: those the view's work items point to (held), and either the grouping's
// own `work items` query or, by default, the open work items of the types the field
// points to. A work item is open while its status has a way out. rows are their
// props for the groups' headings.
func targets(r *web.Request, s *scope.Project, g *engine.Grouping, held []int64, to []string, user *models.User) ([]models.WorkItem, map[int64]map[string]any, error) {
	var found []models.WorkItem
	var err error
	p := s.Config.Project
	switch {
	case g.Targets != nil:
		found, err = actions.FindWorkItems(r, s.Project, g.Targets, user)
	case len(to) > 0:
		found, err = openOfTypes(r, s, to)
	}
	if err != nil {
		return nil, nil, err
	}
	var missing []int64
	for _, id := range held {
		if !slices.ContainsFunc(found, func(t models.WorkItem) bool { return t.ID == id }) && !slices.Contains(missing, id) {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		more, err := model.Query[models.WorkItem]().WhereEq("project_id", s.Project.ID).WhereIn("id", missing).Get(r)
		if err != nil {
			return nil, nil, err
		}
		found = append(found, more...)
	}
	slices.SortFunc(found, func(a, b models.WorkItem) int { return cmp.Compare(a.ID, b.ID) })
	rows := map[int64]map[string]any{}
	if len(g.Show) > 0 && len(found) > 0 {
		list, err := scope.WorkItems(r, s.Project, p, found)
		if err != nil {
			return nil, nil, err
		}
		for i, t := range found {
			rows[t.ID] = list[i]
		}
	}
	return found, rows, nil
}

// openOfTypes are the project's open work items of the given types.
func openOfTypes(r *web.Request, s *scope.Project, types []string) ([]models.WorkItem, error) {
	var conds []string
	var args []any
	for _, name := range types {
		w := s.Config.Project.WorkflowFor(name)
		if w == nil {
			continue
		}
		var statuses []any
		for _, st := range w.Statuses {
			if open(w, st.Name) {
				statuses = append(statuses, st.Name)
			}
		}
		if len(statuses) > 0 {
			conds = append(conds, "(type = ? and status in ("+strings.Repeat("?, ", len(statuses)-1)+"?))")
			args = append(append(args, name), statuses...)
		}
	}
	if len(conds) == 0 {
		return nil, nil
	}
	return model.Query[models.WorkItem]().WhereEq("project_id", s.Project.ID).
		WhereRaw("("+strings.Join(conds, " or ")+")", args...).OrderBy("id").Get(r)
}

func open(w *engine.Workflow, status string) bool {
	if w == nil {
		return false
	}
	return slices.ContainsFunc(w.Transitions, func(t *engine.Transition) bool {
		return t.From == nil || slices.Contains(t.From, status)
	})
}

// trimStatuses keeps the status columns the view's work items can be in: those
// its query names, in the order it names them, else every status.
func trimStatuses(columns []group, view *engine.View, items []models.WorkItem) []group {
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
// a work item shows in the first one it matches.
func declared(r *web.Request, s *scope.Project, view *engine.View, cols []engine.Column, user *models.User) ([]group, error) {
	wheres := make([]engine.Query, len(cols))
	for i, c := range cols {
		wheres[i] = c.Where
	}
	first, err := actions.FirstMatches(r, s.Project, view.Query, wheres, user)
	if err != nil {
		return nil, err
	}
	out := make([]group, len(cols))
	for i, c := range cols {
		out[i] = group{Label: c.Label, Statuses: c.Statuses, Drop: dropProps(c.Drop), match: func(t *models.WorkItem) bool {
			at, ok := first[t.ID]
			return ok && at == i
		}}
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
			case engine.WorkItemRef:
				fields[k] = x.ID
			default:
				fields[k] = v
			}
		}
		out["fields"] = fields
	}
	return out
}

func ids(stored any) []int64 {
	switch x := stored.(type) {
	case float64:
		return []int64{int64(x)}
	case []any:
		var out []int64
		for _, v := range x {
			out = append(out, ids(v)...)
		}
		return out
	}
	return nil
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

// orderedWorkflows are the workflows of the types the view's query names, or
// every workflow, with the default first.
func orderedWorkflows(p *engine.Project, view *engine.View) []*engine.Workflow {
	ws := slices.Clone(p.Workflows)
	for _, c := range view.Query {
		if c.Key != "type" || c.Op != "in" {
			continue
		}
		ws = slices.DeleteFunc(ws, func(w *engine.Workflow) bool {
			return !slices.ContainsFunc(c.Values, func(t any) bool {
				name, _ := t.(string)
				f := p.WorkflowFor(name)
				return f != nil && f.Name == w.Name
			})
		})
	}
	slices.SortStableFunc(ws, func(a, b *engine.Workflow) int {
		return cmp.Compare(scope.B2i(b.Name == "default"), scope.B2i(a.Name == "default"))
	})
	return ws
}

// sortWorkItems orders a list view by its sort keys; "-" sorts descending.
func sortWorkItems(p *engine.Project, items []models.WorkItem, keys []string) {
	slices.SortStableFunc(items, func(a, b models.WorkItem) int {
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

func compare(p *engine.Project, key string, a, b *models.WorkItem) int {
	switch key {
	case "key":
		return cmp.Or(cmp.Compare(a.Prefix, b.Prefix), cmp.Compare(a.Number, b.Number))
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
