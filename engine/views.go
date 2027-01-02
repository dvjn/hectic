package engine

import (
	"slices"
	"strings"
)

var showable = []string{"key", "title", "description", "type", "status", "tags", "parent", "created_at", "updated_at", "status_changed_at"}

func (d *decoder) view(p *Project, path string, line int, name string, v any) *View {
	o := d.decl(path, line, v, "view")
	if o == nil {
		return nil
	}
	view := &View{Name: name, Line: o.line}
	view.Label = o.str("label", true)
	view.Icon = o.icon()
	layout := o.str("layout", true)
	switch Layout(layout) {
	case ListLayout, BoardLayout, BacklogLayout, CalendarLayout:
		view.Layout = Layout(layout)
	case "":
	default:
		o.errf("layout", `must be "list", "board", "backlog" or "calendar", got %q`, layout)
	}
	d.calendar(p, o, view)
	if q := o.get("query"); q != nil {
		view.Query = d.query(p, o.at("query"), o.line, q, queryContext{view: true})
	}
	isName := func(n string) bool { return slices.Contains(showable, n) || p.Field(n) != nil }
	view.Show = o.names("show")
	for _, n := range view.Show {
		if !isName(n) {
			o.errf("show", "no attribute or field named %q", n)
		}
	}
	if c := o.get("card"); c != nil {
		switch {
		case view.Layout != BoardLayout && view.Layout != "":
			o.errf("card", "only boards have cards")
		case view.Show != nil:
			o.errf("card", "a board takes show or card, not both: put what show lists in the card")
		default:
			view.Card = d.card(p, o.at("card"), o.line, c)
		}
	}
	if o.has("sort") && view.Layout != ListLayout && view.Layout != "" {
		if view.Layout == CalendarLayout {
			o.errf("sort", "only list views are sorted; a calendar orders work items by their date")
		} else {
			o.errf("sort", "only list views are sorted; boards and backlogs keep the order people give them")
		}
	}
	for _, n := range o.names("sort") {
		name := strings.TrimPrefix(n, "-")
		why := p.unsortable(name)
		switch {
		case !isName(name):
			o.errf("sort", "no attribute or field named %q", name)
		case why == "":
			view.Sort = append(view.Sort, n)
		case !d.stored:
			o.errf("sort", "%s", why)
		}
	}
	if c := o.get("columns"); c != nil {
		if view.Layout != BoardLayout && view.Layout != "" {
			o.errf("columns", "only boards have columns")
		} else {
			view.Columns = d.grouping(p, o.at("columns"), o.line, c)
		}
	} else if view.Layout == BoardLayout {
		o.errf("columns", "is required for a board")
	}
	if s := o.get("swimlanes"); s != nil {
		if view.Layout != BoardLayout && view.Layout != "" {
			o.errf("swimlanes", "only boards have swimlanes")
		} else {
			view.Swimlanes = d.grouping(p, o.at("swimlanes"), o.line, s)
		}
	}
	if v := o.get("new"); v != nil {
		for i, name := range d.nameList(o.line, o.at("new"), v) {
			if p.Type(name) == nil {
				d.addf(o.line, index(o.at("new"), i), "no type named %q", name)
				continue
			}
			view.New = append(view.New, name)
		}
	}
	if v := o.get("filters"); v != nil {
		view.Filters = []string{}
		for i, name := range d.nameList(o.line, o.at("filters"), v) {
			switch {
			case p.Filter(name) == nil:
				d.addf(o.line, index(o.at("filters"), i), "no filter named %q", name)
			case slices.Contains(view.Filters, name):
				d.addf(o.line, index(o.at("filters"), i), "%q is listed twice", name)
			default:
				view.Filters = append(view.Filters, name)
			}
		}
	}
	if v := o.get("filter_by"); v != nil {
		view.FilterBy = d.filterBy(p, o.at("filter_by"), o.line, v)
	}
	if g := o.get("sections"); g != nil {
		switch view.Layout {
		case BoardLayout:
			o.errf("sections", "boards have columns and swimlanes; sections are for lists and backlogs")
		case CalendarLayout:
			o.errf("sections", "calendars lay work items out by day; sections are for lists and backlogs")
		default:
			view.Sections = d.grouping(p, o.at("sections"), o.line, g)
		}
	}
	o.done()
	return view
}

// filterBy reads the fields a view's filter bar narrows by: names, and in
// `more` those its menu holds.
func (d *decoder) filterBy(p *Project, path string, line int, v any) *FilterBy {
	if name, ok := v.(string); ok {
		v = []any{name}
	}
	o := d.entry(path, line, v, `names, such as { "assignee", more = { "due" } }`)
	if o == nil {
		return nil
	}
	can := p.Filterable()
	seen := map[string]bool{}
	read := func(path string, v any) []string {
		out := []string{}
		for i, name := range d.nameList(line, path, v) {
			at := index(path, i)
			switch f := p.Field(name); {
			case seen[name]:
				d.addf(line, at, "%q is listed twice", name)
			case slices.Contains(can, name):
				seen[name] = true
				out = append(out, name)
			case name == "type":
				d.addf(line, at, "the project has one type, so there's nothing to filter by")
			case name == "parent":
				d.addf(line, at, "no type has children, so there's nothing to filter by")
			case f == nil:
				d.addf(line, at, "no field named %q: use status, type, tags, parent or a field", name)
			case slices.Contains(reserved, name):
				d.addf(line, at, "can't filter by a field named %q: the page's address uses the name", name)
			default:
				d.addf(line, at, "can't filter by %s, a %s field", name, f.Kind)
			}
		}
		return out
	}
	by := &FilterBy{Main: read(path, o.items())}
	if more := o.get("more"); more != nil {
		by.More = read(o.at("more"), more)
	}
	o.done()
	return by
}

// timestamps are the attributes a calendar can place work items by.
var timestamps = []string{"created_at", "updated_at", "status_changed_at"}

// calendar reads a calendar's starts and ends, at least one of them: starts
// names a date field or a timestamp, ends a date field, and only calendars
// take either.
func (d *decoder) calendar(p *Project, o *obj, view *View) {
	if view.Layout != CalendarLayout {
		for _, key := range []string{"starts", "ends"} {
			if o.has(key) {
				o.get(key)
				if view.Layout != "" {
					o.errf(key, "only calendars have %s", key)
				}
			}
		}
		return
	}
	if !o.has("starts") && !o.has("ends") {
		o.errf("starts", "a calendar needs starts, ends or both")
		return
	}
	view.Starts = o.str("starts", false)
	if view.Starts != "" && !slices.Contains(timestamps, view.Starts) {
		f := p.Field(view.Starts)
		switch {
		case f == nil:
			o.errf("starts", "no date field named %q: use a date field, created_at, updated_at or status_changed_at", view.Starts)
			view.Starts = ""
		case f.Kind != DateKind:
			o.errf("starts", "%s is a %s field: use a date field, created_at, updated_at or status_changed_at", f.Name, f.Kind)
			view.Starts = ""
		}
	}
	view.Ends = o.str("ends", false)
	if view.Ends == "" {
		return
	}
	f := p.Field(view.Ends)
	switch {
	case slices.Contains(timestamps, view.Starts):
		o.errf("ends", "needs starts to be a date field, not %s", view.Starts)
	case f == nil:
		o.errf("ends", "no date field named %q", view.Ends)
	case f.Kind != DateKind:
		o.errf("ends", "%s is a %s field: ends must be a date field", f.Name, f.Kind)
	case view.Ends == view.Starts:
		o.errf("ends", "must be a different field from starts")
	default:
		return
	}
	view.Ends = ""
}

func (d *decoder) quickFilter(p *Project, path string, line int, name string, v any) *Filter {
	o := d.decl(path, line, v, "filter")
	if o == nil {
		return nil
	}
	f := &Filter{Name: name, Line: o.line, Label: o.str("label", true), Icon: o.icon()}
	if w := o.get("where"); w != nil {
		f.Where = d.query(p, o.at("where"), o.line, w, queryContext{view: true})
	} else {
		o.errf("where", "is required")
	}
	o.done()
	return f
}

func (d *decoder) grouping(p *Project, path string, line int, v any) *Grouping {
	if m, ok := asMap(v); ok && m["by"] != nil {
		o := d.object(path, line, v, `{ by = "...", show = { ... }, work_items = { ... } }`)
		by := o.str("by", true)
		if by == "" {
			o.done()
			return nil
		}
		g := d.grouping(p, o.at("by"), line, by)
		if g == nil {
			o.done()
			return nil
		}
		linked := by == "parent"
		if f := p.Field(by); f != nil && f.Kind == WorkItemKind {
			linked = true
		}
		if o.has("show") || o.has("work_items") {
			if !linked {
				o.errf("by", "show and work_items are for grouping by parent or a work item field")
			}
		}
		g.Show = o.names("show")
		for _, n := range g.Show {
			if !slices.Contains(showable, n) && p.Field(n) == nil {
				o.errf("show", "no attribute or field named %q", n)
			}
		}
		if t := o.get("work_items"); t != nil {
			g.Targets = d.query(p, o.at("work_items"), line, t, queryContext{view: true})
		}
		o.done()
		return g
	}
	if by, ok := v.(string); ok {
		if by != "status" && by != "tags" && by != "parent" {
			f := p.Field(by)
			if f == nil {
				d.addf(line, path, "no attribute or field named %q", by)
				return nil
			}
			if !slices.Contains([]FieldKind{Select, UserKind, WorkItemKind}, f.Kind) {
				d.addf(line, path, "can't group by %s, a %s field: use status, tags, parent, or a select, user or work item field", by, f.Kind)
				return nil
			}
		}
		return &Grouping{By: by}
	}
	list, ok := asList(v)
	if !ok || len(list) == 0 {
		d.addf(line, path, `must be a name such as "status", or a list of columns, got %s`, describe(v))
		return nil
	}
	g := &Grouping{}
	for i, el := range list {
		cp := index(path, i)
		o := d.object(cp, line, el, `a column: { label = "...", where = { ... } }`)
		if o == nil {
			continue
		}
		c := Column{Label: o.str("label", true), Icon: o.icon()}
		if w := o.get("where"); w != nil {
			c.Where = d.query(p, o.at("where"), line, w, queryContext{view: true})
		} else {
			o.errf("where", "is required")
		}
		c.Statuses = whereStatuses(c.Where)
		if dv := o.get("drop"); dv != nil {
			c.Drop = d.drop(p, o.at("drop"), line, dv)
		} else {
			c.Drop = impliedDrop(c.Where)
		}
		o.done()
		g.Columns = append(g.Columns, c)
	}
	return g
}

var droppableAttributes = []string{"tags", "parent"}

// dropped reads what a drop sets one of droppableAttributes to, false when it
// can't be set to v.
func dropped(name string, v any) (any, bool) {
	_, none := v.(None)
	text, isText := v.(string)
	switch {
	case name == "parent" && none:
		return nil, true
	case name == "parent":
		return text, isText
	case none:
		return []string{}, true
	case isText:
		return []string{text}, true
	}
	list, ok := asList(v)
	tags := make([]string, len(list))
	for i, el := range list {
		if tags[i], isText = el.(string); !isText {
			return nil, false
		}
	}
	return tags, ok
}

func (d *decoder) drop(p *Project, path string, line int, v any) *Drop {
	o := d.object(path, line, v, "a table of what to set")
	if o == nil {
		return nil
	}
	drop := &Drop{}
	if o.has("status") {
		o.get("status")
		o.errf("status", "comes from the column's where: a drop can move a card into any status it names")
	}
	for _, a := range droppableAttributes {
		if !o.has(a) {
			continue
		}
		v, ok := dropped(a, o.get(a))
		switch {
		case ok:
			if drop.Attrs == nil {
				drop.Attrs = map[string]any{}
			}
			drop.Attrs[a] = v
		case d.stored:
		case a == "parent":
			o.errf(a, `must be a work item's key such as "APP-12", or q.none, got %s`, describe(o.m[a]))
		default:
			o.errf(a, "must be a list of tags, or q.none, got %s", describe(o.m[a]))
		}
	}
	if fv := o.get("fields"); fv != nil {
		fo := d.object(o.at("fields"), line, fv, "a table of field values")
		if fo != nil {
			drop.Fields = map[string]any{}
			for _, k := range sortedKeys(fo.m) {
				if k == "$kind" || k == "$line" {
					continue
				}
				f := p.Field(k)
				switch {
				case f == nil:
					fo.errf(k, "no field named %q", k)
				case f.Kind == Computed:
					fo.errf(k, "computed fields can't be set")
				default:
					drop.Fields[k] = fo.get(k)
				}
				fo.used[k] = true
			}
		}
	}
	o.done()
	return drop
}

// whereStatuses are the statuses a column's where names, or nil when it
// doesn't limit status.
func whereStatuses(where Query) []string {
	for _, c := range where {
		if c.Key != "status" || c.Op != "in" {
			continue
		}
		var out []string
		for _, v := range c.Values {
			if s, ok := v.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// impliedDrop: a column whose `where` holds a single value for a field sets
// that value when a card is dropped in it.
func impliedDrop(where Query) *Drop {
	var drop *Drop
	for _, c := range where {
		if c.Op != "in" || len(c.Values) != 1 {
			continue
		}
		switch c.Values[0].(type) {
		case None, Me:
			continue
		}
		if drop == nil {
			drop = &Drop{}
		}
		switch c.Key {
		case "status", "key", "title", "type", "tags", "parent", "created_at", "updated_at", "status_changed_at":
		default:
			if drop.Fields == nil {
				drop.Fields = map[string]any{}
			}
			drop.Fields[c.Key] = c.Values[0]
		}
	}
	if drop != nil && drop.Fields == nil {
		return nil
	}
	return drop
}
