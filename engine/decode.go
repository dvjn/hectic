package engine

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/date"
)

var (
	snakeCase  = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	projectKey = regexp.MustCompile(`^[A-Z]{2,10}$`)
)

var workItemAttributes = []string{
	"key", "title", "description", "type", "status", "tags", "parent",
	"created_at", "updated_at", "status_changed_at",
}

var kindNames = map[string]string{
	"project":  "h.project{...}",
	"workflow": "h.workflow{...}",
	"view":     "h.view{...}",
	"filter":   "h.filter{...}",
	"command":  "h.command{...}",
	"hook":     "h.before or h.after",
	"job":      "h.schedule",
	"card":     "h.card{...}",
	"row":      "h.row{...}",
	"text":     "h.text{...}",
	"chip":     "h.chip{...}",
	"divider":  "h.divider",
}

// kindOf is the kind of a declaration, or "" for any other value.
func kindOf(v any) string {
	m, _ := v.(map[string]any)
	kind, _ := m["$kind"].(string)
	return kind
}

func describe(v any) string {
	if m, ok := v.(map[string]any); ok {
		if k, ok := m["$kind"].(string); ok {
			if name, ok := kindNames[k]; ok {
				return name
			}
			if kind, ok := strings.CutPrefix(k, "field."); ok {
				return "f." + kind + "{...}"
			}
		}
		return "a table"
	}
	switch x := v.(type) {
	case nil:
		return "nothing"
	case string:
		return "a string"
	case float64:
		return "a number"
	case bool:
		return "a boolean"
	case []any:
		return "a list"
	case Handler:
		return "a function"
	case date.Date:
		return "a date"
	case WorkItemRef:
		return "a work item"
	case User:
		return "a user"
	case None:
		return "q.none"
	case Me:
		return "q.me()"
	case Op:
		return "a q comparison"
	case Relative:
		return x.String()
	}
	return fmt.Sprintf("a %T", v)
}

type decoder struct {
	problems []Problem
	// later are checks that need the whole project decoded first, such as
	// queries naming statuses from fields declared before the workflows.
	later []func()
	// stored is a config saved earlier, which loads even when it says something a
	// save now refuses: that part is left out.
	stored bool
	icons  []string
}

func (d *decoder) addf(line int, path, format string, args ...any) {
	d.problems = append(d.problems, Problem{Line: line, Path: path, Message: fmt.Sprintf(format, args...)})
}

// err joins the problems found into one error, for checks made while a
// function runs, where the caller's line is what matters.
func (d *decoder) err() error {
	if len(d.problems) == 0 {
		return nil
	}
	msgs := make([]string, len(d.problems))
	for i, p := range d.problems {
		msgs[i] = p.Message
		if p.Path != "" {
			msgs[i] = p.Path + ": " + p.Message
		}
	}
	return errors.New(strings.Join(msgs, "; "))
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func index(path string, i int) string {
	return fmt.Sprintf("%s[%d]", path, i+1)
}

// asMap accepts a table with string keys. An empty Lua table can arrive as
// an empty list.
func asMap(v any) (map[string]any, bool) {
	switch x := v.(type) {
	case map[string]any:
		return x, true
	case []any:
		if len(x) == 0 {
			return map[string]any{}, true
		}
	}
	return nil, false
}

// asList accepts a sequence. An empty Lua table can arrive as an empty map.
func asList(v any) ([]any, bool) {
	switch x := v.(type) {
	case []any:
		return x, true
	case map[string]any:
		if len(x) == 0 {
			return []any{}, true
		}
	}
	return nil, false
}

func lineOf(v any, fallback int) int {
	if m, ok := v.(map[string]any); ok {
		if l, ok := m["$line"].(float64); ok {
			return int(l)
		}
	}
	return fallback
}

// obj reads one table, remembering which keys were read so the rest can be
// reported as unknown.
type obj struct {
	d    *decoder
	path string
	line int
	m    map[string]any
	used map[string]bool
}

func (d *decoder) object(path string, line int, v any, want string) *obj {
	m, ok := asMap(v)
	if !ok {
		d.addf(line, path, "must be %s, got %s", want, describe(v))
		return nil
	}
	return &obj{d: d, path: path, line: lineOf(v, line), m: m, used: map[string]bool{"$kind": true, "$line": true}}
}

// entry reads a table that may start with positional items, such as
// { "todo", label = "To Do" }. With no keyed items it arrives as a list.
func (d *decoder) entry(path string, line int, v any, want string) *obj {
	if list, ok := v.([]any); ok && len(list) > 0 {
		m := make(map[string]any, len(list))
		for i, el := range list {
			m[strconv.Itoa(i+1)] = el
		}
		v = m
	}
	return d.object(path, line, v, want)
}

func (d *decoder) decl(path string, line int, v any, kind string) *obj {
	want := kindNames[kind]
	m, ok := v.(map[string]any)
	if !ok || m["$kind"] != kind {
		d.addf(lineOf(v, line), path, "must be %s, got %s", want, describe(v))
		return nil
	}
	return d.object(path, line, v, want)
}

func (o *obj) at(key string) string { return join(o.path, key) }

func (o *obj) has(key string) bool {
	_, ok := o.m[key]
	return ok
}

func (o *obj) get(key string) any {
	o.used[key] = true
	return o.m[key]
}

func (o *obj) errf(key, format string, args ...any) {
	path := o.path
	if key != "" {
		path = o.at(key)
	}
	o.d.addf(o.line, path, format, args...)
}

func (o *obj) str(key string, required bool) string {
	v := o.get(key)
	if v == nil {
		if required {
			o.errf(key, "is required")
		}
		return ""
	}
	s, ok := v.(string)
	if !ok {
		o.errf(key, "must be a string, got %s", describe(v))
		return ""
	}
	if s == "" && required {
		o.errf(key, "must not be empty")
	}
	return s
}

// icon reads an icon and its color.
func (o *obj) icon() Icon {
	said := Icon{Name: o.str("icon", false), Color: o.str("color", false)}
	icon := said.Known()
	if icon.Name != said.Name && !o.d.stored {
		o.errf("icon", "no icon named %q: use a name from https://lucide.dev/icons", said.Name)
	}
	if icon.Color != said.Color && !o.d.stored {
		o.errf("color", "no color named %q: use %s", said.Color, colorList)
	}
	if icon.Name != "" {
		o.d.icons = append(o.d.icons, icon.Name)
	}
	return icon
}

func (o *obj) boolean(key string) bool {
	v := o.get(key)
	if v == nil {
		return false
	}
	b, ok := v.(bool)
	if !ok {
		o.errf(key, "must be true or false, got %s", describe(v))
	}
	return b
}

func (o *obj) number(key string) *float64 {
	v := o.get(key)
	if v == nil {
		return nil
	}
	n, ok := v.(float64)
	if !ok {
		o.errf(key, "must be a number, got %s", describe(v))
		return nil
	}
	return &n
}

func (o *obj) fn(key string, required bool) Handler {
	v := o.get(key)
	if v == nil {
		if required {
			o.errf(key, "is required")
		}
		return ""
	}
	f, ok := v.(Handler)
	if !ok {
		o.errf(key, "must be a function, got %s", describe(v))
	}
	return f
}

// names reads a name or a list of names. nil means the key is absent.
func (o *obj) names(key string) []string {
	v := o.get(key)
	if v == nil {
		return nil
	}
	return o.d.nameList(o.line, o.at(key), v)
}

func (d *decoder) nameList(line int, path string, v any) []string {
	if s, ok := v.(string); ok {
		return []string{s}
	}
	list, ok := asList(v)
	if !ok {
		d.addf(line, path, "must be a name or a list of names, got %s", describe(v))
		return []string{}
	}
	out := make([]string, 0, len(list))
	for i, el := range list {
		s, ok := el.(string)
		if !ok {
			d.addf(line, index(path, i), "must be a name, got %s", describe(el))
			continue
		}
		out = append(out, s)
	}
	return out
}

func (o *obj) positional() (string, bool) {
	v, ok := o.m["1"]
	o.used["1"] = true
	if !ok {
		return "", false
	}
	s, isStr := v.(string)
	if !isStr {
		o.errf("", "must start with a name, got %s", describe(v))
		return "", false
	}
	return s, true
}

// items are all the table's positional items.
func (o *obj) items() []any {
	var out []any
	for i := 1; o.has(strconv.Itoa(i)); i++ {
		out = append(out, o.get(strconv.Itoa(i)))
	}
	return out
}

func (o *obj) done() {
	for _, k := range sortedKeys(o.m) {
		if !o.used[k] {
			if _, err := strconv.Atoi(k); err == nil {
				o.errf("", "has an unexpected item %s", k)
			} else {
				o.errf(k, "unknown key")
			}
		}
	}
}

func (o *obj) byName(key string, required bool, what string, each func(name, path string, v any)) {
	v := o.get(key)
	if v == nil {
		if required {
			o.errf(key, "is required")
		}
		return
	}
	m, ok := asMap(v)
	if !ok {
		o.errf(key, "must be a table of %s by name, got %s", what, describe(v))
		return
	}
	for _, name := range sortedKeys(m) {
		path := o.at(key) + "." + name
		if !snakeCase.MatchString(name) {
			o.d.addf(lineOf(m[name], o.line), path, "name must be lowercase snake_case")
			continue
		}
		each(name, path, m[name])
	}
}

func (o *obj) list(key string, required bool) []any {
	v := o.get(key)
	if v == nil {
		if required {
			o.errf(key, "is required")
		}
		return nil
	}
	list, ok := asList(v)
	if !ok {
		o.errf(key, "must be a list, got %s", describe(v))
		return nil
	}
	return list
}

func decodeProject(v any, stored bool) (*Project, []Problem) {
	d := &decoder{stored: stored}
	p := d.project(v)
	sortProblems(d.problems)
	return p, d.problems
}

func (d *decoder) project(v any) *Project {
	o := d.decl("", 0, v, "project")
	if o == nil {
		return nil
	}
	p := &Project{Line: o.line}
	if p.Key = o.str("key", true); p.Key != "" && !projectKey.MatchString(p.Key) {
		o.errf("key", "must be 2 to 10 uppercase letters, got %q", p.Key)
	}
	p.Name = o.str("name", true)
	p.Icon = o.icon()

	o.byName("types", true, "types", func(name, path string, v any) {
		if t := d.typ(path, o.line, name, v); t != nil {
			p.Types = append(p.Types, t)
		}
	})
	if o.has("types") && len(p.Types) == 0 && len(d.problems) == 0 {
		o.errf("types", "must declare at least one type")
	}
	o.byName("fields", false, "fields", func(name, path string, v any) {
		if slices.Contains(workItemAttributes, name) {
			d.addf(lineOf(v, o.line), path, "%q is a work item attribute and can't be a field name", name)
			return
		}
		if f := d.field(p, path, o.line, name, v, workItemField); f != nil {
			p.Fields = append(p.Fields, f)
		}
	})
	d.inverses(p)
	o.byName("workflows", true, "workflows", func(name, path string, v any) {
		if w := d.workflow(p, path, o.line, name, v); w != nil {
			p.Workflows = append(p.Workflows, w)
		}
	})
	if o.has("workflows") && p.Workflow("default") == nil {
		o.errf("workflows", "must include a workflow named default")
	}
	d.checkTypes(p, o)
	d.checkFieldStatuses(p, o)

	for i, a := range o.list("automations", false) {
		d.automation(p, index(o.at("automations"), i), o.line, a)
	}
	o.byName("filters", false, "filters", func(name, path string, v any) {
		if f := d.quickFilter(p, path, o.line, name, v); f != nil {
			p.Filters = append(p.Filters, f)
		}
	})
	if c := o.get("card"); c != nil {
		p.Card = d.card(p, o.at("card"), o.line, c)
	}
	o.byName("views", false, "views", func(name, path string, v any) {
		if view := d.view(p, path, o.line, name, v); view != nil {
			p.Views = append(p.Views, view)
		}
	})
	if len(p.Views) == 0 {
		p.Views = builtInViews(p.Card)
	}
	if p.Home = o.str("home", false); p.Home != "" && p.View(p.Home) == nil {
		o.errf("home", "no view named %q", p.Home)
	}
	for _, check := range d.later {
		check()
	}
	p.Icons = d.icons
	o.done()
	return p
}

// inverses pairs each field that names an inverse with the field it names: each
// gets the other as its Inverse, and the one named takes its types turned around.
func (d *decoder) inverses(p *Project) {
	var named []*Field
	for _, f := range p.Fields {
		if f.Inverse != "" {
			named = append(named, f)
		}
	}
	by := map[string]string{} // a named field → the field that names it
	for _, f := range named {
		path := "fields." + f.Name + ".inverse"
		g := p.Field(f.Inverse)
		switch {
		case g == nil:
			d.addf(f.Line, path, "no field named %q", f.Inverse)
		case g.Kind != WorkItemKind:
			d.addf(f.Line, path, "%q must be a field of work items, f.work_item{...}", g.Name)
		case by[g.Name] != "":
			d.addf(f.Line, path, "%q is the inverse of %q already", g.Name, by[g.Name])
		case g == f:
			if f.Types != nil && f.To != nil && !sameNames(f.Types, f.To) {
				d.addf(f.Line, path, "a field that is its own inverse points to the types that have it: leave out to")
			}
			if f.Types == nil {
				f.Types = f.To
			}
			f.To = f.Types
		case slices.Contains(named, g):
			d.addf(f.Line, path, "%q has an inverse of its own: write inverse on one of the two", g.Name)
		case g.Types != nil || g.To != nil:
			d.addf(g.Line, "fields."+g.Name, "takes its types and to from %q, whose inverse it is: leave them out", f.Name)
		default:
			g.Inverse, g.Types, g.To = f.Name, f.To, f.Types
		}
		by[f.Inverse] = f.Name
	}
}

func sameNames(a, b []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

func (d *decoder) typ(path string, line int, name string, v any) *Type {
	o := d.object(path, line, v, `a table: { label = "..." }`)
	if o == nil {
		return nil
	}
	t := &Type{Name: name}
	t.Label = o.str("label", true)
	t.Icon = o.icon()
	t.Children = o.names("children")
	if t.Workflow = o.str("workflow", false); t.Workflow == "" {
		t.Workflow = "default"
	}
	if t.Key = o.str("key", false); t.Key != "" && !projectKey.MatchString(t.Key) {
		o.errf("key", "must be 2 to 10 uppercase letters, got %q", t.Key)
	}
	o.done()
	return t
}

// checkFieldStatuses checks each field's statuses against the workflows of the
// types that have the field.
func (d *decoder) checkFieldStatuses(p *Project, o *obj) {
	for _, f := range p.Fields {
		for _, s := range f.Statuses {
			found := false
			for _, t := range p.Types {
				if f.Types != nil && !slices.Contains(f.Types, t.Name) {
					continue
				}
				if w := p.Workflow(t.Workflow); w != nil {
					if _, ok := w.Status(s); ok {
						found = true
					}
				}
			}
			if !found {
				d.addf(f.Line, o.at("fields")+"."+f.Name+".statuses", "no status named %q in the workflows of the types that have this field", s)
			}
		}
	}
}

func (d *decoder) checkTypes(p *Project, o *obj) {
	for _, t := range p.Types {
		path := o.at("types") + "." + t.Name
		for _, c := range t.Children {
			if p.Type(c) == nil {
				o.d.addf(o.line, path+".children", "no type named %q", c)
			}
		}
		// A missing default workflow is reported once, under workflows.
		if t.Workflow != "default" && p.Workflow(t.Workflow) == nil {
			o.d.addf(o.line, path+".workflow", "no workflow named %q", t.Workflow)
		}
	}
	// A type can't be its own ancestor.
	state := map[string]int{}
	var visit func(name string, trail []string)
	visit = func(name string, trail []string) {
		switch state[name] {
		case 1:
			start := slices.Index(trail, name)
			o.d.addf(o.line, o.at("types"), "the hierarchy loops: %s", strings.Join(append(trail[start:], name), " → "))
			return
		case 2:
			return
		}
		state[name] = 1
		if t := p.Type(name); t != nil {
			for _, c := range t.Children {
				if p.Type(c) != nil {
					visit(c, append(trail, name))
				}
			}
		}
		state[name] = 2
	}
	for _, t := range p.Types {
		visit(t.Name, nil)
	}
}

func (d *decoder) workflow(p *Project, path string, line int, name string, v any) *Workflow {
	o := d.decl(path, line, v, "workflow")
	if o == nil {
		return nil
	}
	w := &Workflow{Name: name, Line: o.line}
	for i, s := range o.list("statuses", true) {
		sp := index(o.at("statuses"), i)
		so := d.entry(sp, o.line, s, `an entry: { "todo", label = "To Do" }`)
		if so == nil {
			continue
		}
		sname, ok := so.positional()
		if !ok {
			so.errf("", `must start with the status name: { "todo", label = "To Do" }`)
		} else if !snakeCase.MatchString(sname) {
			so.errf("", "status name %q must be lowercase snake_case", sname)
		} else if _, dup := w.Status(sname); dup {
			so.errf("", "status %q is declared twice", sname)
		}
		label, icon := so.str("label", true), so.icon()
		so.done()
		if ok {
			w.Statuses = append(w.Statuses, Status{Name: sname, Label: label, Icon: icon})
		}
	}
	if o.has("statuses") && len(w.Statuses) == 0 && len(o.list("statuses", false)) == 0 {
		o.errf("statuses", "must have at least one status")
	}
	if w.Initial = o.str("initial", true); w.Initial != "" {
		if _, ok := w.Status(w.Initial); !ok && len(w.Statuses) > 0 {
			o.errf("initial", "no status named %q", w.Initial)
		}
	}

	statusList := func(tp string, v any) []string {
		if v == nil {
			o.d.addf(o.line, tp, "is required")
			return []string{}
		}
		if v == "*" {
			return nil
		}
		list := d.nameList(o.line, tp, v)
		for _, s := range list {
			if s == "*" {
				o.d.addf(o.line, tp, `"*" must be on its own, not in a list`)
			} else if _, ok := w.Status(s); !ok {
				o.d.addf(o.line, tp, "no status named %q", s)
			}
		}
		return list
	}
	askable := func(tp, key string, names, to []string) {
		for _, n := range names {
			if n == "description" || n == "tags" || n == "comment" {
				continue
			}
			f := p.Field(n)
			switch {
			case f == nil:
				o.d.addf(o.line, tp+"."+key, "no field named %q", n)
			case f.Kind == Computed:
				o.d.addf(o.line, tp+"."+key, "%q is computed and can't be asked for or required", n)
			case f.Statuses != nil:
				// What a move asks for or requires is set in the status it moves to.
				targets := to
				if targets == nil {
					for _, st := range w.Statuses {
						targets = append(targets, st.Name)
					}
				}
				for _, st := range targets {
					if !slices.Contains(f.Statuses, st) {
						o.d.addf(o.line, tp+"."+key, "%q doesn't apply in %q, which this transition moves to", n, st)
					}
				}
			}
		}
	}

	for i, t := range o.list("transitions", true) {
		tp := index(o.at("transitions"), i)
		to := d.entry(tp, o.line, t, `a table: { from = "todo", to = "doing" }`)
		if to == nil {
			continue
		}
		tr := &Transition{}
		if n, ok := to.positional(); ok {
			switch {
			case !snakeCase.MatchString(n):
				to.errf("", "transition name %q must be lowercase snake_case", n)
			case w.Transition(n) != nil:
				to.errf("", "transition %q is declared twice", n)
			}
			tr.Name = n
			tr.Label, tr.Icon = to.str("label", true), to.icon()
		} else {
			for key, what := range map[string]string{"label": "a label", "icon": "an icon", "color": "a color"} {
				if to.get(key) != nil {
					to.errf(key, "only named transitions take %s", what)
				}
			}
		}
		tr.From = statusList(to.at("from"), to.get("from"))
		tr.To = statusList(to.at("to"), to.get("to"))
		tr.Ask = to.names("ask")
		tr.Requires = to.names("requires")
		askable(tp, "ask", tr.Ask, tr.To)
		askable(tp, "requires", tr.Requires, tr.To)
		tr.Guard = to.fn("guard", false)
		to.done()
		w.Transitions = append(w.Transitions, tr)
	}
	o.done()
	return w
}

type fieldPlace int

const (
	workItemField fieldPlace = iota
	commandInput
)

var fieldKinds = []FieldKind{Text, Number, Select, DateKind, List, UserKind, WorkItemKind, Computed}

func (d *decoder) field(p *Project, path string, line int, name string, v any, place fieldPlace) *Field {
	m, _ := v.(map[string]any)
	kindTag, _ := m["$kind"].(string)
	kind, isField := strings.CutPrefix(kindTag, "field.")
	if !isField || !slices.Contains(fieldKinds, FieldKind(kind)) {
		d.addf(lineOf(v, line), path, "must be a field such as f.text{...} or f.select{...}, got %s", describe(v))
		return nil
	}
	o := d.object(path, line, v, "a field")
	f := &Field{Name: name, Kind: FieldKind(kind), Line: o.line}
	f.Label = o.str("label", true)
	f.Icon = o.icon()

	if f.Kind == Computed {
		if place != workItemField {
			o.errf("", "computed fields are only for work items")
		}
		f.Value = o.fn("value", true)
		o.done()
		return f
	}

	f.Required = o.boolean("required")
	if place == workItemField {
		if f.Types = o.names("types"); f.Types != nil {
			for _, t := range f.Types {
				if p.Type(t) == nil {
					o.errf("types", "no type named %q", t)
				}
			}
		}
		// Checked against the workflows once they're read, in checkFieldStatuses.
		if f.Statuses = o.names("statuses"); f.Statuses != nil && f.Required {
			o.errf("statuses", "can't be combined with required: a transition's requires says what must be filled on the way in")
		}
	}
	if place != commandInput {
		o.fn("automations", false)
	}

	switch f.Kind {
	case Text:
		f.Multiline = o.boolean("multiline")
	case Number:
		f.Min, f.Max = o.number("min"), o.number("max")
		f.Integer = o.boolean("integer")
		if f.Min != nil && f.Max != nil && *f.Min > *f.Max {
			o.errf("min", "is greater than max")
		}
	case List:
		f.Min, f.Max = o.number("min"), o.number("max")
		for key, n := range map[string]*float64{"min": f.Min, "max": f.Max} {
			if n != nil && (*n < 0 || *n != math.Trunc(*n)) {
				o.errf(key, "must be a whole number of items, 0 or more")
			}
		}
		if f.Min != nil && f.Max != nil && *f.Min > *f.Max {
			o.errf("min", "is greater than max")
		}
	case Select:
		for i, opt := range o.list("options", true) {
			op := index(o.at("options"), i)
			oo := d.entry(op, o.line, opt, `an entry: { "api", label = "API" }`)
			if oo == nil {
				continue
			}
			key, ok := oo.positional()
			switch {
			case !ok:
				oo.errf("", `must start with the option's key: { "api", label = "API" }`)
			case !snakeCase.MatchString(key):
				oo.errf("", "option key %q must be lowercase snake_case", key)
			case slices.ContainsFunc(f.Options, func(x Option) bool { return x.Name == key }):
				oo.errf("", "option %q is declared twice", key)
			}
			label, icon := oo.str("label", true), oo.icon()
			oo.done()
			if ok {
				f.Options = append(f.Options, Option{Name: key, Label: label, Icon: icon})
			}
		}
		if o.has("options") && len(f.Options) == 0 && len(o.list("options", false)) == 0 {
			o.errf("options", "must have at least one option")
		}
	case UserKind:
		f.Multiple = o.boolean("multiple")
	case WorkItemKind:
		f.Multiple = o.boolean("multiple")
		if place == workItemField {
			f.Inverse = o.str("inverse", false)
		}
		f.To = o.names("to")
		for _, t := range f.To {
			if p.Type(t) == nil {
				o.errf("to", "no type named %q", t)
			}
		}
		if c := o.get("choices"); c != nil {
			path, line := o.at("choices"), o.line
			d.later = append(d.later, func() { f.Choices = d.query(p, path, line, c, queryContext{view: true}) })
		}
	}
	o.done()
	return f
}
