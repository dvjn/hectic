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
	Types     []*Type
	Fields    []*Field
	Workflows []*Workflow
	Hooks     []*Hook
	Jobs      []*Job
	Commands  []*Command
	Views     []*View
	Filters   []*Filter
	Links     []*LinkKind
	Home      string
	Line      int
}

type Type struct {
	Name     string
	Label    string
	Icon     string
	Children []string
	Workflow string
	// Key is the prefix of this type's own work item keys, numbered on their
	// own: SPRINT-1, SPRINT-2. Empty: the project's key and numbers.
	Key string
}

// LinkKind is a way two work items relate, such as one blocking another.
type LinkKind struct {
	Name  string
	Label string
	// Inverse is the label on the work item linked to, "Blocked By" for
	// "Blocks". Empty: the link reads the same from both.
	Inverse string
}

// LabelFrom is how the link reads on one of its two work items.
func (k *LinkKind) LabelFrom(inverse bool) string {
	if inverse {
		return k.Inverse
	}
	return k.Label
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
}

// Transition allows moves from any of From to any of To. A nil From or To
// means any status ("*").
type Transition struct {
	Name     string
	Label    string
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
	Choices   Query    // work item: the work items its picker offers; nil offers every work item of To's types
	Value     Handler  // computed
}

type Option struct {
	Name  string
	Label string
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
	Layout    Layout
	Query     Query
	Show      []string
	Sort      []string
	Columns   *Grouping
	Swimlanes *Grouping
	Sections  *Grouping
	New       []string // the types it creates, the first by default
	Filters   []string // the quick filters it offers; nil means every one
	// Starts and Ends place a calendar's work items on days, at least one of
	// them set: Starts a date field or a timestamp attribute, Ends a date
	// field. A work item with one of the two is on that day alone.
	Starts string
	Ends   string
	Line   int
}

// Ordered says the view's work items are in the order people give them.
func (v *View) Ordered() bool { return v.Layout == BacklogLayout || v.Layout == BoardLayout }

// Filter is a quick filter: a named narrowing the project's views offer as a
// toggle in their filter bar.
type Filter struct {
	Name  string
	Label string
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
	Where    Query
	Statuses []string // the statuses its where names; a drop can move a card into any of them
	Drop     *Drop    // attributes and fields a drop sets; nil: none
}

type Drop struct {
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

func (p *Project) Link(name string) *LinkKind {
	for _, k := range p.Links {
		if k.Name == name {
			return k
		}
	}
	return nil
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

func (p *Project) View(name string) *View {
	for _, v := range p.Views {
		if v.Name == name {
			return v
		}
	}
	return nil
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
