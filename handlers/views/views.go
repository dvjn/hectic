// Package views shows a project's views as their config declares them:
// lists and backlogs, split into sections or not, boards with columns and
// swimlanes, and calendars.
package views

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/engine"
	"app/handlers/scope"
	"app/models"
)

const (
	// rowPage is how many rows a list or backlog sends at a time.
	rowPage = 100
	// groupPage is how many work items a board cell or a section sends at a
	// time.
	groupPage = 50
)

// Show renders one view; without a view name it opens the project's home
// view, or a board by status when the config declares no views.
//
// A view finds and orders all its work items but sends only a page of them:
// a list's first ?rows= (100 by default), then the next 100 after ?after=;
// a board's first 50 of each cell, then the next 50 of one cell, named by
// ?lane=, ?column= and ?after=; a list in sections, the first 50 of each
// section, then the next 50 of the one ?section= names, after ?after=.
//
// The filter bar narrows a view (see bar).
//
// A calendar shows the weeks of the month ?month= names (2026-12), or this
// month, and sends only the work items on those days; an unreadable month is
// not found. Its work items with no date page like a list's rows.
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
		scope.Missing(r, "View "+name)
		return web.Abort(404)
	}
	view := views[i]
	b, err := barOf(r, s, view)
	if err != nil {
		return web.Fail(err)
	}
	query := slices.Concat(view.Query, b.query(p))

	var days *actions.Days
	var month date.Date
	if view.Layout == engine.CalendarLayout {
		var ok bool
		if month, ok = monthOf(r); !ok {
			return web.Abort(404)
		}
		days = weeks(view, month)
	}

	props := inertia.Props{}
	props["schema"] = scope.Schema(p)
	viewProps := map[string]any{"name": view.Name, "label": view.Label, "layout": view.Layout, "show": view.Show, "new": view.New}
	if days != nil {
		viewProps["starts"] = view.Starts
		viewProps["ends"] = view.Ends
		props["calendar"] = map[string]any{
			"month": month.Format("2006-01"), "from": days.From, "to": days.To,
			"today": date.Of(date.Now(r).UTC()),
		}
	}
	if view.Sections != nil {
		viewProps["sectionShow"] = view.Sections.Show
	}
	props["view"] = viewProps
	props["bar"] = b.props(s)

	// The work items, board and sections come from one load, run only when a
	// response includes them: a picker's partial reload for matches skips it.
	load := sync.OnceValues(func() (*page, error) {
		if days != nil {
			return loadCalendar(r, s, view, query, *days, extentOf(r))
		}
		return loadPage(r, s, view, query, extentOf(r))
	})
	props["items"] = inertia.Lazy(func(context.Context) ([]map[string]any, error) {
		pg, err := load()
		if err != nil {
			return nil, err
		}
		return pg.rows, nil
	}).Merge().MatchOn("id")
	if view.Layout == engine.BoardLayout {
		props["board"] = inertia.Lazy(func(context.Context) (map[string]any, error) {
			pg, err := load()
			if err != nil {
				return nil, err
			}
			return pg.board, nil
		})
		props["cell"] = inertia.Optional(func(context.Context) (map[string]any, error) {
			pg, err := load()
			if err != nil {
				return nil, err
			}
			return pg.cell, nil
		})
	} else if view.Sections != nil {
		props["sections"] = inertia.Lazy(func(context.Context) ([]section, error) {
			pg, err := load()
			if err != nil {
				return nil, err
			}
			return pg.sections, nil
		})
		props["section"] = inertia.Optional(func(context.Context) (map[string]any, error) {
			pg, err := load()
			if err != nil {
				return nil, err
			}
			return pg.section, nil
		})
	} else {
		props["paging"] = inertia.Lazy(func(context.Context) (paging, error) {
			pg, err := load()
			if err != nil {
				return paging{}, err
			}
			return pg.paging, nil
		})
	}
	props["matches"] = scope.Matches(r, s)
	props["people"] = scope.ProjectPeople(r, s)
	props["held"] = held(r, s)
	return inertia.Render("Views/Show", props)
}

// extent is how much of a view a request asks for: a list's first rows, or
// the rows after after; on a board, with a cell, the cards of that cell after
// after; in sections, with a section, that section's rows after after.
type extent struct {
	rows    int
	after   int
	more    bool
	cell    *[2]int
	section *int
}

func extentOf(r *web.Request) extent {
	q := r.URL.Query()
	number := func(key string) (int, bool) {
		n, err := strconv.Atoi(q.Get(key))
		return n, err == nil && n >= 0
	}
	e := extent{rows: rowPage}
	if n, ok := number("rows"); ok && n > rowPage {
		e.rows = (n + rowPage - 1) / rowPage * rowPage
	}
	e.after, e.more = number("after")
	lane, okLane := number("lane")
	column, okColumn := number("column")
	if okLane && okColumn {
		e.cell = &[2]int{lane, column}
	}
	if n, ok := number("section"); ok {
		e.section = &n
	}
	return e
}

// monthOf is the first day of the month the request names, or of this month
// in UTC, as q.today() reads it; false when it names no month.
func monthOf(r *web.Request) (date.Date, bool) {
	m := r.URL.Query().Get("month")
	if m == "" {
		today := date.Of(date.Now(r).UTC())
		return date.Date{Year: today.Year, Month: today.Month, Day: 1}, true
	}
	t, err := time.Parse("2006-01", m)
	if err != nil {
		return date.Date{}, false
	}
	return date.Of(t), true
}

// weeks are the days of a calendar's month grid: the weeks, Monday to
// Sunday, that hold the month starting on first.
func weeks(view *engine.View, first date.Date) *actions.Days {
	last := first.AddMonths(1).AddDays(-1)
	return &actions.Days{
		Starts: view.Starts,
		Ends:   view.Ends,
		From:   first.AddDays(-mondays(first.Weekday())),
		To:     last.AddDays(6 - mondays(last.Weekday())),
	}
}

// mondays is how many days past Monday a weekday is.
func mondays(d time.Weekday) int { return (int(d) + 6) % 7 }

type page struct {
	rows     []map[string]any
	board    map[string]any
	cell     map[string]any
	paging   paging
	sections []section
	section  map[string]any
}

// paging is how many of a list's rows the page holds after this response,
// of how many.
type paging struct {
	Rows  int `json:"rows"`
	Total int `json:"total"`
}

// loadPage loads the view's work items that match query: the view's own,
// narrowed by the filter bar.
func loadPage(r *web.Request, s *scope.Project, view *engine.View, query engine.Query, e extent) (*page, error) {
	p := s.Config.Project
	user := models.CurrentUser(r)
	var items []models.WorkItem
	var err error
	if view.Ordered() {
		items, err = actions.FindWorkItemsInOrder(r, s.Project, query, user, view.Name)
	} else {
		items, err = actions.FindWorkItems(r, s.Project, query, user)
	}
	if err != nil {
		return nil, err
	}
	if view.Layout == engine.ListLayout {
		sortWorkItems(p, items, view.Sort)
	}

	pg := &page{}
	var sent []models.WorkItem
	if view.Layout == engine.BoardLayout {
		var cells [][][]int64
		if pg.board, cells, err = buildBoard(r, s, view, query, items, user); err != nil {
			return nil, err
		}
		sent = boardPage(pg, items, cells, e)
	} else if view.Sections != nil {
		var all [][]int64
		if pg.sections, all, err = buildSections(r, s, view, query, items, user); err != nil {
			return nil, err
		}
		sent = sectionsPage(pg, items, all, e)
	} else {
		from, to := 0, min(e.rows, len(items))
		if e.more {
			from, to = min(e.after, len(items)), min(e.after+rowPage, len(items))
		}
		sent = items[from:to]
		pg.paging = paging{Rows: to, Total: len(items)}
	}

	if pg.rows, err = scope.WorkItems(r, s.Project, p, sent); err != nil {
		return nil, err
	}
	if err := addComputed(r, s, view.Show, sent, pg.rows); err != nil {
		return nil, err
	}
	return pg, nil
}

// loadCalendar loads the work items on the calendar's days, and a page of
// those with neither date: the first ?rows= of them, or, after ?after=, the
// next 100 alone.
func loadCalendar(r *web.Request, s *scope.Project, view *engine.View, query engine.Query, days actions.Days, e extent) (*page, error) {
	user := models.CurrentUser(r)
	var sent []models.WorkItem
	pg := &page{}
	if !e.more {
		dated, err := actions.FindWorkItemsOn(r, s.Project, query, user, days)
		if err != nil {
			return nil, err
		}
		sent = dated
	}
	if q := withoutDates(s.Config.Project, view, query); q != nil {
		undated, err := actions.FindWorkItems(r, s.Project, q, user)
		if err != nil {
			return nil, err
		}
		from, to := 0, min(e.rows, len(undated))
		if e.more {
			from, to = min(e.after, len(undated)), min(e.after+rowPage, len(undated))
		}
		sent = append(sent, undated[from:to]...)
		pg.paging = paging{Rows: to, Total: len(undated)}
	}

	var err error
	if pg.rows, err = scope.WorkItems(r, s.Project, s.Config.Project, sent); err != nil {
		return nil, err
	}
	if err := addComputed(r, s, view.Show, sent, pg.rows); err != nil {
		return nil, err
	}
	return pg, nil
}

// boardPage puts the cards the response sends in the board's cells: the
// first page of each, or the asked-for page of one, and returns their work
// items.
func boardPage(pg *page, items []models.WorkItem, cells [][][]int64, e extent) []models.WorkItem {
	keep := map[int64]bool{}
	if e.cell != nil {
		lane, column := e.cell[0], e.cell[1]
		ids := []int64{}
		if lane < len(cells) && column < len(cells[lane]) {
			all := cells[lane][column]
			ids = after(all, e.after)
		}
		for _, id := range ids {
			keep[id] = true
		}
		pg.cell = map[string]any{"lane": lane, "column": column, "items": ids}
	}
	out := make([][]cell, len(cells))
	for i, lane := range cells {
		out[i] = make([]cell, len(lane))
		for j, all := range lane {
			first := all[:min(groupPage, len(all))]
			out[i][j] = cell{WorkItems: first, Count: len(all)}
			if e.cell == nil {
				for _, id := range first {
					keep[id] = true
				}
			}
		}
	}
	pg.board["cells"] = out
	return kept(items, keep)
}

// sectionsPage puts the rows the response sends in their sections: the
// first page of each, or the asked-for page of one, and returns their work
// items.
func sectionsPage(pg *page, items []models.WorkItem, all [][]int64, e extent) []models.WorkItem {
	keep := map[int64]bool{}
	for i, ids := range all {
		first := ids[:min(groupPage, len(ids))]
		pg.sections[i].WorkItems = first
		if e.section == nil {
			for _, id := range first {
				keep[id] = true
			}
		}
	}
	if e.section != nil {
		i := *e.section
		ids := []int64{}
		if i < len(all) {
			ids = after(all[i], e.after)
		}
		for _, id := range ids {
			keep[id] = true
		}
		pg.section = map[string]any{"section": i, "items": ids}
	}
	return kept(items, keep)
}

// after is the page of a group's ids that follows the first n.
func after(ids []int64, n int) []int64 {
	return ids[min(n, len(ids)):min(n+groupPage, len(ids))]
}

func kept(items []models.WorkItem, keep map[int64]bool) []models.WorkItem {
	var out []models.WorkItem
	for _, t := range items {
		if keep[t.ID] {
			out = append(out, t)
		}
	}
	return out
}

// A cell is the cards of one column in one swimlane: the ids of those sent,
// and how many it holds.
type cell struct {
	WorkItems []int64 `json:"items"`
	Count     int     `json:"count"`
}

// addComputed puts the computed fields among show in the items' rows.
func addComputed(r *web.Request, s *scope.Project, show []string, items []models.WorkItem, rows []map[string]any) error {
	var computed []string
	for _, name := range show {
		if f := s.Config.Project.Field(name); f != nil && f.Kind == engine.Computed {
			computed = append(computed, name)
		}
	}
	if len(computed) == 0 {
		return nil
	}
	values, err := actions.ComputedFields(r, s.Project, items, models.CurrentUser(r), computed...)
	if err != nil {
		return err
	}
	for i := range items {
		fields := rows[i]["fields"].(map[string]any)
		for name, c := range values[i] {
			if c.Err == nil {
				fields[name] = scope.ComputedValue(c.Value)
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
	// User is the person the group stands for, when grouped by a user field,
	// so a work item started in the group can show who it's for.
	User  map[string]any `json:"user,omitempty"`
	match func(t *models.WorkItem) bool
}

// A section holds the ids of the rows it sends, in the view's order, how
// many it holds in all, and the sum of the view's first number field over all
// of them.
type section struct {
	group
	WorkItems []int64  `json:"items"`
	Count     int      `json:"count"`
	Sum       *float64 `json:"sum,omitempty"`
}

// buildSections puts each work item in the first section it matches, keeping the
// view's order within each, and returns the sections and the ids of every
// work item in each.
func buildSections(r *web.Request, s *scope.Project, view *engine.View, query engine.Query, items []models.WorkItem, user *models.User) ([]section, [][]int64, error) {
	gs, err := groups(r, s, view, query, view.Sections, items, user)
	if err != nil {
		return nil, nil, err
	}
	var total *engine.Field
	for _, f := range s.Config.Project.Fields {
		if f.Kind == engine.Number && slices.Contains(view.Show, f.Name) {
			total = f
			break
		}
	}
	out := make([]section, len(gs))
	all := make([][]int64, len(gs))
	for i, g := range gs {
		out[i] = section{group: g}
		all[i] = []int64{}
		if total != nil {
			out[i].Sum = new(float64)
		}
	}
	for t := range items {
		item := &items[t]
		i := slices.IndexFunc(gs, func(g group) bool { return g.match(item) })
		if i < 0 {
			continue
		}
		out[i].Count++
		all[i] = append(all[i], item.ID)
		if total != nil {
			if v, ok := item.Fields.V[total.Name].(float64); ok {
				*out[i].Sum += v
			}
		}
	}
	return out, all, nil
}

// buildBoard returns the board's columns and lanes, and the ids of every
// work item in each of its cells.
func buildBoard(r *web.Request, s *scope.Project, view *engine.View, query engine.Query, items []models.WorkItem, user *models.User) (map[string]any, [][][]int64, error) {
	columns, err := groups(r, s, view, query, view.Columns, items, user)
	if err != nil {
		return nil, nil, err
	}
	lanes := []group{{match: func(*models.WorkItem) bool { return true }}}
	if view.Swimlanes != nil {
		lanes, err = groups(r, s, view, query, view.Swimlanes, items, user)
		if err != nil {
			return nil, nil, err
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
	return map[string]any{"columns": columns, "lanes": lanes, "swimlanes": view.Swimlanes != nil}, cells, nil
}

func groups(r *web.Request, s *scope.Project, view *engine.View, query engine.Query, g *engine.Grouping, items []models.WorkItem, user *models.User) ([]group, error) {
	if g == nil {
		return nil, nil
	}
	if g.By == "" {
		return declared(r, s, query, g.Columns, user)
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
		return append(out, group{Label: "No Parent", Drop: map[string]any{"parent_id": nil}, match: func(t *models.WorkItem) bool { return t.ParentID == nil }}), nil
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
		members, err := scope.Members(r, s.Workspace)
		if err != nil {
			return nil, err
		}
		for _, m := range members {
			id := m["id"].(int64)
			drop := map[string]any{"fields": map[string]any{f.Name: id}}
			if f.Multiple {
				drop = nil
			}
			out = append(out, group{Label: m["name"].(string), Drop: drop, User: m, match: func(t *models.WorkItem) bool { return holds(t.Fields.V[f.Name], id) }})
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
		if err := addComputed(r, s, g.Show, found, list); err != nil {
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
func declared(r *web.Request, s *scope.Project, query engine.Query, cols []engine.Column, user *models.User) ([]group, error) {
	wheres := make([]engine.Query, len(cols))
	for i, c := range cols {
		wheres[i] = c.Where
	}
	first, err := actions.FirstMatches(r, s.Project, query, wheres, user)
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

// withoutDates is query narrowed to the work items with none of the
// calendar's date fields set; nil when it places work items by a timestamp,
// which every work item has.
func withoutDates(p *engine.Project, view *engine.View, query engine.Query) engine.Query {
	out := slices.Clone(query)
	for _, key := range []string{view.Starts, view.Ends} {
		if key == "" {
			continue
		}
		if p.Field(key) == nil {
			return nil
		}
		out = append(out, engine.Cond{Key: key, Op: "in", Values: []any{engine.None{}}})
	}
	return out
}
