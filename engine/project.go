package engine

import (
	"cmp"
	"slices"
)

// Project is a loaded and checked configuration. Collections declared by name
// in Lua are sorted by name here; lists keep their order.
type Project struct {
	Key       string
	Name      string
	Icon      Icon
	Types     []*Type
	Fields    []*Field
	Workflows []*Workflow
	Hooks     []*Hook
	Jobs      []*Job
	Commands  []*Command
	Views     []*View
	Filters   []*Filter
	// Card is what its boards and previews draw for a work item, unless a board
	// has its own; nil: the app's.
	Card Card
	Home string
	// Icons are the names of every icon used in it.
	Icons []string
	Line  int
}

type Type struct {
	Name  string
	Label string
	// Icon is shown beside the label, here and wherever else there's one.
	Icon     Icon
	Children []string
	Workflow string
	// Key is the prefix of this type's own work item keys, numbered on their
	// own: SPRINT-1, SPRINT-2. Empty: the project's key and numbers.
	Key string
}

type Workflow struct {
	Name        string
	Initial     string
	Statuses    []Status
	Transitions []*Transition
	Line        int
}

type Status struct {
	Name  string
	Label string
	Icon  Icon
}

// Transition allows moves from any of From to any of To. A nil From or To
// means any status ("*").
type Transition struct {
	Name     string
	Label    string
	Icon     Icon
	From     []string
	To       []string
	Ask      []string
	Requires []string
	Guard    Handler
}

type FieldKind string

const (
	Text         FieldKind = "text"
	Number       FieldKind = "number"
	Select       FieldKind = "select"
	DateKind     FieldKind = "date"
	List         FieldKind = "list"
	UserKind     FieldKind = "user"
	WorkItemKind FieldKind = "work_item"
	Computed     FieldKind = "computed"
)

type Field struct {
	Name     string
	Kind     FieldKind
	Label    string
	Icon     Icon
	Types    []string // nil: every type
	Statuses []string // nil: every status
	Required bool
	Line     int

	Multiline bool     // text
	Min, Max  *float64 // number; list item counts
	Integer   bool     // number
	Options   []Option // select
	Multiple  bool     // user, work item
	To        []string // work item: the types it can point to
	// Work item: the field on the work items it points to that points back, which
	// may be the field itself. Both of a pair have each other's name.
	Inverse string
	Choices Query   // work item: the work items its picker offers; nil offers every work item of To's types
	Value   Handler // computed
}

type Option struct {
	Name  string
	Label string
	Icon  Icon
}

type Hook struct {
	Name        string
	Description string
	Phase       string // "before" or "after"
	Event       string
	Filter      HookFilter
	Fn          Handler
	Line        int
}

type HookFilter struct {
	Types       []string
	From        []string
	To          []string
	Transitions []string
	Fields      []string
}

type Job struct {
	Name        string
	Description string
	When        Schedule
	Fn          Handler
	Line        int
}

type Command struct {
	Name        string
	Icon        Icon
	Description string
	Types       []string
	Input       *Field
	Run         Handler
	Line        int
}

type Layout string

const (
	ListLayout     Layout = "list"
	BoardLayout    Layout = "board"
	BacklogLayout  Layout = "backlog"
	CalendarLayout Layout = "calendar"
)

type View struct {
	Name      string
	Label     string
	Icon      Icon
	Layout    Layout
	Query     Query
	Show      []string
	Card      Card // a board's own
	Sort      []string
	Columns   *Grouping
	Swimlanes *Grouping
	Sections  *Grouping
	New       []string // the types it creates, the first by default
	Filters   []string // the quick filters it offers; nil means every one
	// FilterBy are the fields its filter bar narrows by; nil means every one
	// that can be, in the order of Filterable.
	FilterBy *FilterBy
	// Starts and Ends place a calendar's work items on days, at least one of
	// them set: Starts a date field or a timestamp attribute, Ends a date
	// field. A work item with one of the two is on that day alone.
	Starts string
	Ends   string
	Line   int
}

// Ordered says the view's work items are in the order people give them.
func (v *View) Ordered() bool { return v.Layout == BacklogLayout || v.Layout == BoardLayout }

// FilterBy are the fields a view's filter bar narrows by: Main on the bar, and
// More in its menu.
type FilterBy struct {
	Main []string
	More []string
}

// Filter is a quick filter: a named narrowing the project's views offer as a
// toggle in their filter bar.
type Filter struct {
	Name  string
	Label string
	Icon  Icon
	Where Query
	Line  int
}

// Grouping is a board's columns or swimlanes, or a list's sections: by an
// attribute or field, or declared one by one.
type Grouping struct {
	By      string
	Columns []Column
	// Show is what a group's heading shows of the work item it stands for, when
	// grouped by parent or a work item field.
	Show []string
	// Targets narrows which work items become groups, when grouped by parent or
	// a work item field. Nil: those the view's work items point to, and the open work items
	// of the types the field points to.
	Targets Query
}

type Column struct {
	Label    string
	Icon     Icon
	Where    Query
	Statuses []string // the statuses its where names; a drop can move a card into any of them
	Drop     *Drop    // attributes and fields a drop sets; nil: none
}

type Drop struct {
	// Attrs are the tags it sets, a []string, and the parent, a work item's key,
	// or nil to take the work item out of its parent.
	Attrs  map[string]any
	Fields map[string]any
}

func (p *Project) Type(name string) *Type {
	for _, t := range p.Types {
		if t.Name == name {
			return t
		}
	}
	return nil
}

// TypeIcon is the icon of a type by name, or the zero Icon when it has none.
func (p *Project) TypeIcon(name string) Icon {
	if t := p.Type(name); t != nil {
		return t.Icon
	}
	return Icon{}
}

func (p *Project) Field(name string) *Field {
	for _, f := range p.Fields {
		if f.Name == name {
			return f
		}
	}
	return nil
}

func (p *Project) Workflow(name string) *Workflow {
	for _, w := range p.Workflows {
		if w.Name == name {
			return w
		}
	}
	return nil
}

// KeyFor is the prefix of a type's work item keys: its own key, or the
// project's.
func (p *Project) KeyFor(t *Type) string {
	return cmp.Or(t.Key, p.Key)
}

func (p *Project) Filter(name string) *Filter {
	for _, f := range p.Filters {
		if f.Name == name {
			return f
		}
	}
	return nil
}

// FiltersOf are the quick filters a view offers: those it names, in its order,
// or every one.
func (p *Project) FiltersOf(v *View) []*Filter {
	if v.Filters == nil {
		return p.Filters
	}
	out := make([]*Filter, len(v.Filters))
	for i, name := range v.Filters {
		out[i] = p.Filter(name)
	}
	return out
}

// reserved are the query params a view's page reads for itself, so a field by
// one of these names has no place in the filter bar.
var reserved = []string{"rows", "after", "lane", "column", "section", "month", "q", "pick", "filters"}

// mainFilters is how many fields are on the filter bar of a view that doesn't
// choose them.
const mainFilters = 5

// Filterable are the fields a filter bar can narrow by, those people reach for
// most first: status, type when the project has several, its select and user
// fields, tags, parent when a type has children, then its work item, date,
// number and list fields.
func (p *Project) Filterable() []string {
	out := []string{"status"}
	if len(p.Types) > 1 {
		out = append(out, "type")
	}
	add := func(kinds ...FieldKind) {
		for _, f := range p.Fields {
			if slices.Contains(kinds, f.Kind) && !slices.Contains(reserved, f.Name) {
				out = append(out, f.Name)
			}
		}
	}
	add(Select, UserKind)
	out = append(out, "tags")
	if slices.ContainsFunc(p.Types, func(t *Type) bool { return len(t.Children) > 0 }) {
		out = append(out, "parent")
	}
	add(WorkItemKind)
	add(DateKind)
	add(Number)
	add(List)
	return out
}

// FilterByOf are the fields a view's filter bar narrows by: those it names, or
// every one.
func (p *Project) FilterByOf(v *View) FilterBy {
	if v.FilterBy != nil {
		return *v.FilterBy
	}
	all := p.Filterable()
	n := min(len(all), mainFilters)
	return FilterBy{Main: all[:n], More: all[n:]}
}

func (p *Project) View(name string) *View {
	for _, v := range p.Views {
		if v.Name == name {
			return v
		}
	}
	return nil
}

// builtInViews are the views of a project that declares none: a board by status,
// with the project's card if it has one, and a list.
func builtInViews(card Card) []*View {
	var show []string
	if card == nil {
		show = []string{"tags"}
	}
	return []*View{
		{Name: "board", Label: "Board", Layout: BoardLayout, Columns: &Grouping{By: "status"}, Show: show},
		{Name: "list", Label: "List", Layout: ListLayout, Show: []string{"type", "status"}},
	}
}

// Applies reports whether a work item of the type, in the status, has this field.
// Elsewhere it never holds a value.
func (f *Field) Applies(typ, status string) bool {
	return (f.Types == nil || slices.Contains(f.Types, typ)) && (f.Statuses == nil || slices.Contains(f.Statuses, status))
}

func (p *Project) WorkflowFor(typ string) *Workflow {
	if t := p.Type(typ); t != nil {
		return p.Workflow(t.Workflow)
	}
	return nil
}

// WorkflowsOf are the workflows of the types a query names, or every workflow,
// with the default first.
func (p *Project) WorkflowsOf(q Query) []*Workflow {
	ws := slices.Clone(p.Workflows)
	for _, c := range q {
		if c.Key != "type" || c.Op != "in" {
			continue
		}
		ws = slices.DeleteFunc(ws, func(w *Workflow) bool {
			return !slices.ContainsFunc(c.Values, func(t any) bool {
				name, _ := t.(string)
				f := p.WorkflowFor(name)
				return f != nil && f.Name == w.Name
			})
		})
	}
	if i := slices.IndexFunc(ws, func(w *Workflow) bool { return w.Name == "default" }); i > 0 {
		first := ws[i]
		ws = slices.Insert(slices.Delete(ws, i, i+1), 0, first)
	}
	return ws
}

func (w *Workflow) Status(name string) (Status, bool) {
	for _, s := range w.Statuses {
		if s.Name == name {
			return s, true
		}
	}
	return Status{}, false
}

func (w *Workflow) Transition(name string) *Transition {
	for _, t := range w.Transitions {
		if t.Name == name {
			return t
		}
	}
	return nil
}

// Match finds the transition a move from one status to another goes through:
// the named one when name is given, else the first that matches. A move to
// the current status is not a transition.
func (w *Workflow) Match(from, to, name string) *Transition {
	if from == to {
		return nil
	}
	if _, ok := w.Status(to); !ok {
		return nil
	}
	for _, t := range w.Transitions {
		if name != "" && t.Name != name {
			continue
		}
		if t.allows(from, to) {
			return t
		}
	}
	return nil
}

func (t *Transition) allows(from, to string) bool {
	return anyOrContains(t.From, from) && anyOrContains(t.To, to)
}

func anyOrContains(list []string, s string) bool {
	if list == nil {
		return true
	}
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
