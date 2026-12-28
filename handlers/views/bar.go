package views

import (
	"context"
	"slices"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/engine"
	"app/handlers/scope"
)

// reserved are the query params a view page reads for itself, so a field by
// one of these names has no place in the filter bar.
var reserved = []string{"rows", "after", "lane", "column", "section", "month", "q", "pick", "filters"}

// A bar is what the filter bar narrows a view by: for each field it names,
// the values any of which a work item matches, text its title or key
// contains, and the view's quick filters that are on, all of which it
// matches. Its params are the field's name with comma-separated values, `me`
// and `none` standing for the viewer and no value, ?q= for the text and
// ?filters= for the quick filters.
type bar struct {
	fields []string
	values map[string][]string
	text   string
	// filters are the quick filters the view offers, and on the names of
	// those that are on.
	filters []*engine.Filter
	on      []string
}

// barFields are the fields the bar narrows by: status, type when the
// project has several, and its select and user fields.
func barFields(p *engine.Project) []string {
	out := []string{"status"}
	if len(p.Types) > 1 {
		out = append(out, "type")
	}
	for _, f := range p.Fields {
		if (f.Kind == engine.Select || f.Kind == engine.UserKind) && !slices.Contains(reserved, f.Name) {
			out = append(out, f.Name)
		}
	}
	return out
}

// barOf reads the bar from the request, keeping only the fields and values
// the project has; a user is taken by handle as given.
func barOf(r *web.Request, p *engine.Project, view *engine.View) bar {
	q := r.URL.Query()
	b := bar{fields: barFields(p), values: map[string][]string{}, text: strings.TrimSpace(q.Get("q")), filters: p.FiltersOf(view), on: []string{}}
	for name := range strings.SplitSeq(q.Get("filters"), ",") {
		name = strings.TrimSpace(name)
		offered := slices.ContainsFunc(b.filters, func(f *engine.Filter) bool { return f.Name == name })
		if offered && !slices.Contains(b.on, name) {
			b.on = append(b.on, name)
		}
	}
	for _, name := range b.fields {
		var keep []string
		for v := range strings.SplitSeq(q.Get(name), ",") {
			v = strings.TrimSpace(v)
			if v != "" && !slices.Contains(keep, v) && known(p, name, v) {
				keep = append(keep, v)
			}
		}
		if len(keep) > 0 {
			b.values[name] = keep
		}
	}
	return b
}

func known(p *engine.Project, name, v string) bool {
	switch name {
	case "status":
		return slices.ContainsFunc(p.Workflows, func(w *engine.Workflow) bool {
			return slices.ContainsFunc(w.Statuses, func(s engine.Status) bool { return s.Name == v })
		})
	case "type":
		return p.Type(v) != nil
	}
	if v == "none" || isUser(p, name) {
		return true
	}
	return slices.ContainsFunc(p.Field(name).Options, func(o engine.Option) bool { return o.Name == v })
}

// query is the bar as conditions on a view's query.
func (b bar) query(p *engine.Project) engine.Query {
	var out engine.Query
	for _, name := range b.fields {
		if len(b.values[name]) == 0 {
			continue
		}
		c := engine.Cond{Key: name, Op: "in"}
		for _, v := range b.values[name] {
			switch {
			case v == "none":
				c.Values = append(c.Values, engine.None{})
			case v == "me" && isUser(p, name):
				c.Values = append(c.Values, engine.Me{})
			default:
				c.Values = append(c.Values, v)
			}
		}
		out = append(out, c)
	}
	if b.text != "" {
		out = append(out, engine.Contains(b.text))
	}
	for _, name := range b.on {
		out = append(out, p.Filter(name).Where...)
	}
	return out
}

func isUser(p *engine.Project, name string) bool {
	f := p.Field(name)
	return f != nil && f.Kind == engine.UserKind
}

// props are what the bar shows: its fields, their values, the text, and the
// people its user values name.
func (b bar) props(s *scope.Project) *inertia.Prop {
	return inertia.Lazy(func(ctx context.Context) (map[string]any, error) {
		var handles []string
		for _, name := range b.fields {
			if isUser(s.Config.Project, name) {
				for _, v := range b.values[name] {
					if v != "me" && v != "none" && !slices.Contains(handles, v) {
						handles = append(handles, v)
					}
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
			"fields": b.fields, "values": b.values, "q": b.text, "people": people,
			"filters": filters, "on": b.on,
		}, nil
	})
}
