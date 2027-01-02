package views

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/engine"
	"app/handlers/scope"
	"app/models"
)

// reserved are the query params a view page reads for itself, so a field by
// one of these names has no place in the filter bar.
var reserved = []string{"rows", "after", "lane", "column", "section", "month", "q", "pick", "filters"}

// A bar is what the filter bar narrows a view by: for each field it names,
// the values any of which a work item matches, text its title or key
// contains, and the view's quick filters that are on, all of which it
// matches. Its params are the field's name with comma-separated values, ?q=
// for the text and ?filters= for the quick filters.
//
// A value is a status, a type, an option, a handle, a work item's key, or a
// tag or list item, with a backslash before each comma and backslash in it. A
// number or a date is a range with its ends included, either of them left out
// for an open one (3..8, 2027-01-01..), or for a date a name in days. `none`
// stands for no value, `\none` for a tag of that name, and `me` for the viewer.
type bar struct {
	fields []string
	values map[string][]string
	// matches are the values as a query compares with them.
	matches map[string][]any
	// items are the work items the values name, by key.
	items map[string]models.WorkItem
	text  string
	// filters are the quick filters the view offers, and on the names of
	// those that are on.
	filters []*engine.Filter
	on      []string
}

const day = 24 * time.Hour

// days are the dates the bar knows by name, which move with today.
var days = map[string]engine.Range{
	"before-today": {To: engine.Relative{Base: "today", Offset: -day}},
	"today":        {From: engine.Relative{Base: "today"}, To: engine.Relative{Base: "today"}},
	"next-7-days":  {From: engine.Relative{Base: "today"}, To: engine.Relative{Base: "today", Offset: 6 * day}},
}

// barFields are the fields the bar narrows by, those people reach for most
// first: status, type when the project has several, its select and user fields,
// tags, parent when a type has children, then its work item, date, number and
// list fields.
func barFields(p *engine.Project) []string {
	out := []string{"status"}
	if len(p.Types) > 1 {
		out = append(out, "type")
	}
	add := func(kinds ...engine.FieldKind) {
		for _, f := range p.Fields {
			if slices.Contains(kinds, f.Kind) && !slices.Contains(reserved, f.Name) {
				out = append(out, f.Name)
			}
		}
	}
	add(engine.Select, engine.UserKind)
	out = append(out, "tags")
	if slices.ContainsFunc(p.Types, func(t *engine.Type) bool { return len(t.Children) > 0 }) {
		out = append(out, "parent")
	}
	add(engine.WorkItemKind)
	add(engine.DateKind)
	add(engine.Number)
	add(engine.List)
	return out
}

// kindOf is the kind of a field the bar narrows by: tags are a list and the
// parent a work item, and status and type have none.
func kindOf(p *engine.Project, name string) engine.FieldKind {
	switch name {
	case "tags":
		return engine.List
	case "parent":
		return engine.WorkItemKind
	}
	if f := p.Field(name); f != nil {
		return f.Kind
	}
	return ""
}

// barOf reads the bar from the request, keeping only the fields and values
// the project has; a user, a tag and a list item are taken as given.
func barOf(r *web.Request, s *scope.Project, view *engine.View) (bar, error) {
	p := s.Config.Project
	q := r.URL.Query()
	b := bar{
		fields: barFields(p), values: map[string][]string{}, matches: map[string][]any{},
		text: strings.TrimSpace(q.Get("q")), filters: p.FiltersOf(view), on: []string{},
	}
	for name := range strings.SplitSeq(q.Get("filters"), ",") {
		name = strings.TrimSpace(name)
		offered := slices.ContainsFunc(b.filters, func(f *engine.Filter) bool { return f.Name == name })
		if offered && !slices.Contains(b.on, name) {
			b.on = append(b.on, name)
		}
	}

	given := map[string][]string{}
	var keys []string
	for _, name := range b.fields {
		kind := kindOf(p, name)
		given[name] = split(q.Get(name), kind)
		if kind == engine.WorkItemKind {
			keys = append(keys, given[name]...)
		}
	}
	var err error
	if b.items, err = actions.FindWorkItemsByKey(r, s.Project, keys); err != nil {
		return b, err
	}
	for _, name := range b.fields {
		for _, v := range given[name] {
			if slices.Contains(b.values[name], v) {
				continue
			}
			if m, ok := b.match(p, name, v); ok {
				b.values[name] = append(b.values[name], v)
				b.matches[name] = append(b.matches[name], m)
			}
		}
	}
	return b, nil
}

var (
	listed  = regexp.MustCompile(`(?s)(?:[^\\,]|\\.)+`)
	escaped = regexp.MustCompile(`(?s)\\(.)`)
	decimal = regexp.MustCompile(`^-?\d+(\.\d+)?([eE][+-]?\d+)?$`)
)

// split is the values a param lists, as written there. The spaces around a
// list item are part of it.
func split(param string, kind engine.FieldKind) []string {
	// Postgres takes neither in a text.
	if strings.ContainsRune(param, 0) || !utf8.ValidString(param) {
		return nil
	}
	values := listed.FindAllString(param, -1)
	if kind != engine.List {
		for i, v := range values {
			values[i] = strings.TrimSpace(v)
		}
	}
	return values
}

// escape writes a tag or list item as the value split reads it from.
func escape(text string) string {
	if text == "none" {
		return `\none`
	}
	return strings.NewReplacer(`\`, `\\`, `,`, `\,`).Replace(text)
}

// match is what a query compares a field with for v, one of its values in the
// address; false when the field has no such value.
func (b bar) match(p *engine.Project, name, v string) (any, bool) {
	switch name {
	case "status":
		return v, slices.ContainsFunc(p.Workflows, func(w *engine.Workflow) bool {
			return slices.ContainsFunc(w.Statuses, func(s engine.Status) bool { return s.Name == v })
		})
	case "type":
		return v, p.Type(v) != nil
	}
	if v == "none" {
		return engine.None{}, true
	}
	switch kindOf(p, name) {
	case engine.Select:
		return v, slices.ContainsFunc(p.Field(name).Options, func(o engine.Option) bool { return o.Name == v })
	case engine.UserKind:
		if v == "me" {
			return engine.Me{}, true
		}
		return v, v != ""
	case engine.List:
		return escaped.ReplaceAllString(v, "$1"), true
	case engine.WorkItemKind:
		t, ok := b.items[v]
		return engine.WorkItemRef{ID: t.ID}, ok
	case engine.DateKind:
		if r, ok := days[v]; ok {
			return r, true
		}
		return rangeOf(v, func(s string) (any, bool) {
			d, err := date.Parse(s)
			return d, err == nil && d.Year > 0
		})
	case engine.Number:
		return rangeOf(v, func(s string) (any, bool) {
			n, err := strconv.ParseFloat(s, 64)
			return n, err == nil && decimal.MatchString(s)
		})
	}
	return nil, false
}

// rangeOf reads a range such as 3..8, 3.. or ..8, its ends with read.
func rangeOf(v string, read func(string) (any, bool)) (any, bool) {
	from, to, ok := strings.Cut(v, "..")
	if !ok || from == "" && to == "" {
		return nil, false
	}
	var r engine.Range
	if from != "" {
		if r.From, ok = read(from); !ok {
			return nil, false
		}
	}
	if to != "" {
		if r.To, ok = read(to); !ok {
			return nil, false
		}
	}
	return r, true
}

// query is the bar as conditions on a view's query.
func (b bar) query(p *engine.Project) engine.Query {
	var out engine.Query
	for _, name := range b.fields {
		if len(b.matches[name]) > 0 {
			out = append(out, engine.Cond{Key: name, Op: "in", Values: b.matches[name]})
		}
	}
	if b.text != "" {
		out = append(out, engine.Contains(b.text))
	}
	for _, name := range b.on {
		out = append(out, p.Filter(name).Where...)
	}
	return out
}

// props are what the bar shows: its fields, their values, the text, and the
// people and work items its values name.
func (b bar) props(s *scope.Project) *inertia.Prop {
	return inertia.Lazy(func(ctx context.Context) (map[string]any, error) {
		var handles []string
		items := []map[string]any{}
		for _, name := range b.fields {
			for i, v := range b.values[name] {
				switch m := b.matches[name][i].(type) {
				case string:
					if kindOf(s.Config.Project, name) == engine.UserKind && !slices.Contains(handles, v) {
						handles = append(handles, v)
					}
				case engine.WorkItemRef:
					t := b.items[v]
					items = append(items, map[string]any{"id": m.ID, "key": v, "title": t.Title, "type": t.Type})
				}
			}
		}
		people, err := scope.Handles(ctx, s.Workspace, handles)
		if err != nil {
			return nil, err
		}
		filters := []map[string]string{}
		for _, f := range b.filters {
			filters = append(filters, map[string]string{"name": f.Name, "label": f.Label})
		}
		return map[string]any{
			"fields": b.fields, "values": b.values, "q": b.text, "people": people, "items": items,
			"filters": filters, "on": b.on,
		}, nil
	})
}

// heldSize is how many tags a picker offers at a time.
const heldSize = 50

// held is what the bar's picker of tags, or of a list field's items, offers as
// someone types, loaded only when the picker asks for it in a partial reload:
// those the project's work items hold in the field ?pick= names that contain
// ?q=, each with the value that narrows by it.
func held(r *web.Request, s *scope.Project) *inertia.Prop {
	return inertia.Optional(func(ctx context.Context) ([]map[string]string, error) {
		out := []map[string]string{}
		name := r.URL.Query().Get("pick")
		if kindOf(s.Config.Project, name) != engine.List {
			return out, nil
		}
		texts, err := actions.SearchHeldTexts(ctx, s.Project, name, scope.Search(r), heldSize)
		if err != nil {
			return nil, err
		}
		for _, text := range texts {
			out = append(out, map[string]string{"value": escape(text), "label": text})
		}
		return out, nil
	})
}
