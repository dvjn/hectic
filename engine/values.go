package engine

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	"go.laravel.com/date"
)

// Handler names a function in the config by its path in the project, such
// as "workflows.default.transitions[4].guard". Every VM booting the same
// config finds the same function there. Empty means none.
type Handler string

// Relative is q.now() or q.today() made while the config loads: the moment
// or day a query runs, shifted by Offset.
type Relative struct {
	Base   string // "now" or "today"
	Offset time.Duration
}

// At resolves a relative value at a moment: a time.Time for "now", a
// date.Date for "today", shifted by whole days as date arithmetic is.
func (r Relative) At(now time.Time) any {
	now = now.UTC()
	if r.Base == "today" {
		return date.Of(now).AddDays(int(r.Offset / (24 * time.Hour)))
	}
	return now.Add(r.Offset)
}

func (r Relative) String() string {
	s := "q." + r.Base + "()"
	switch {
	case r.Offset > 0:
		s += " + " + r.Offset.String()
	case r.Offset < 0:
		s += " - " + (-r.Offset).String()
	}
	return s
}

// WorkItem is a work item as functions see it. Field values are what Go reads back
// from Lua: strings, float64, bool, date.Date, time.Time, []string, User,
// WorkItemRef, and lists of users or work items as []any.
type WorkItem struct {
	ID              int64
	Key             string
	Number          int
	Title           string
	Description     string // empty: none
	Type            string
	Status          string
	Tags            []string
	Parent          *WorkItemRef
	Fields          map[string]any
	CreatedAt       time.Time
	UpdatedAt       time.Time
	StatusChangedAt time.Time
	// Proposed makes it the work item a before hook edits: its writable
	// attributes can be assigned, and the call returns it as Edits.
	Proposed bool
}

// Edits is what a before hook left on its proposed work item. Field values are
// what fromWire reads; a field it removed is missing.
type Edits struct {
	Title       string
	Description string
	Tags        []string
	Parent      *WorkItemRef
	Fields      map[string]any
}

// Change is what hooks and guards are told about the change they run on.
// Old is the *WorkItem as it was saved before it.
type Change struct {
	Old        any
	From, To   string
	Transition string
	Comment    string
	Actor      *User
	Source     map[string]any
}

// WorkItemRef names a work item without its attributes. Lua loads them through the
// backend's "work_items.get" the first time one is read.
type WorkItemRef struct {
	ID  int64
	Key string
}

type User struct {
	ID     int64
	Handle string
	Name   string
}

type None struct{}

type Me struct{}

// Op is a comparison from require("hectic.query"): q.ne, q.lt, q.lte, q.gt
// or q.gte.
type Op struct {
	Op    string
	Value any
}

// fromWire turns what Lua sent into Go values: dates, times, durations,
// function references and query values. Declarations stay maps.
func fromWire(v any) (any, error) {
	switch x := v.(type) {
	case []any:
		for i := range x {
			n, err := fromWire(x[i])
			if err != nil {
				return nil, err
			}
			x[i] = n
		}
		return x, nil
	case map[string]any:
		if len(x) == 1 {
			for tag, inner := range x {
				switch tag {
				case "$nil":
					return nil, nil
				case "$fn":
					p, _ := inner.(string)
					return Handler(p), nil
				case "$date":
					s, _ := inner.(string)
					return date.Parse(s)
				case "$time":
					n, _ := inner.(float64)
					sec, frac := math.Modf(n)
					return time.Unix(int64(sec), int64(frac*1e9)).UTC(), nil
				case "$duration":
					n, _ := inner.(float64)
					return time.Duration(n * float64(time.Second)), nil
				case "$work_item":
					m, _ := inner.(map[string]any)
					if m["proposed"] == true {
						return editsFromWire(m)
					}
					id, _ := m["id"].(float64)
					key, _ := m["key"].(string)
					return WorkItemRef{ID: int64(id), Key: key}, nil
				case "$user":
					m, _ := inner.(map[string]any)
					id, _ := m["id"].(float64)
					handle, _ := m["handle"].(string)
					return User{ID: int64(id), Handle: handle}, nil
				case "$relative":
					m, _ := inner.(map[string]any)
					base, _ := m["base"].(string)
					offset, _ := m["offset"].(float64)
					return Relative{Base: base, Offset: time.Duration(offset * float64(time.Second))}, nil
				}
			}
		}
		switch x["$kind"] {
		case "none":
			return None{}, nil
		case "me":
			return Me{}, nil
		case "op":
			op, _ := x["op"].(string)
			val, err := fromWire(x["value"])
			return Op{Op: op, Value: val}, err
		}
		for k := range x {
			n, err := fromWire(x[k])
			if err != nil {
				return nil, err
			}
			x[k] = n
		}
		return x, nil
	}
	return v, nil
}

func toWire(v any) any {
	switch x := v.(type) {
	case date.Date:
		return map[string]any{"$date": x.String()}
	case time.Time:
		return map[string]any{"$time": float64(x.UnixNano()) / 1e9}
	case time.Duration:
		return map[string]any{"$duration": x.Seconds()}
	case Relative:
		return map[string]any{"$relative": map[string]any{"base": x.Base, "offset": x.Offset.Seconds()}}
	case WorkItem:
		return x.wire()
	case *WorkItem:
		if x == nil {
			return nil
		}
		return x.wire()
	case WorkItemRef:
		return map[string]any{"$work_item": map[string]any{"id": x.ID, "key": x.Key}}
	case User:
		return map[string]any{"$user": map[string]any{"id": x.ID, "handle": x.Handle, "name": x.Name}}
	case *User:
		if x == nil {
			return nil
		}
		return toWire(*x)
	case Change:
		m := map[string]any{"source": toWire(x.Source)}
		if x.Old != nil {
			m["old"] = toWire(x.Old)
		}
		for k, v := range map[string]string{"from": x.From, "to": x.To, "transition": x.Transition, "comment": x.Comment} {
			if v != "" {
				m[k] = v
			}
		}
		if x.Actor != nil {
			m["actor"] = toWire(*x.Actor)
		}
		return map[string]any{"$change": m}
	case []WorkItem:
		out := make([]any, len(x))
		for i := range x {
			out[i] = x[i].wire()
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = toWire(x[i])
		}
		return out
	case []string:
		out := make([]any, len(x))
		for i := range x {
			out[i] = x[i]
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = toWire(val)
		}
		return out
	}
	return v
}

func (t WorkItem) wire() map[string]any {
	attrs := map[string]any{
		"full":              true,
		"id":                t.ID,
		"key":               t.Key,
		"number":            t.Number,
		"title":             t.Title,
		"type":              t.Type,
		"status":            t.Status,
		"tags":              toWire(append([]string{}, t.Tags...)),
		"fields":            toWire(t.Fields),
		"created_at":        toWire(t.CreatedAt),
		"updated_at":        toWire(t.UpdatedAt),
		"status_changed_at": toWire(t.StatusChangedAt),
	}
	if t.Fields == nil {
		attrs["fields"] = map[string]any{}
	}
	if t.Description != "" {
		attrs["description"] = t.Description
	}
	if t.Parent != nil {
		attrs["parent"] = toWire(*t.Parent)
	}
	if t.Proposed {
		attrs["proposed"] = true
	}
	return map[string]any{"$work_item": attrs}
}

func editsFromWire(m map[string]any) (Edits, error) {
	var e Edits
	if s, ok := m["title"].(string); ok {
		e.Title = s
	}
	if s, ok := m["description"].(string); ok {
		e.Description = s
	}
	tags, err := fromWire(m["tags"])
	if err != nil {
		return e, err
	}
	e.Tags = []string{}
	switch list := tags.(type) {
	case []any:
		for _, t := range list {
			s, ok := t.(string)
			if !ok {
				return e, fmt.Errorf("tags: must be strings, got %v", t)
			}
			e.Tags = append(e.Tags, s)
		}
	case nil:
	case map[string]any:
		if len(list) > 0 {
			return e, errors.New("tags: must be a list of strings")
		}
	default:
		return e, errors.New("tags: must be a list of strings")
	}
	if p, err := fromWire(m["parent"]); err != nil {
		return e, err
	} else if ref, ok := p.(WorkItemRef); ok {
		e.Parent = &ref
	} else if p != nil {
		return e, errors.New("parent: must be a work item or nil")
	}
	e.Fields = map[string]any{}
	if fv, ok := m["fields"].(map[string]any); ok {
		for k, v := range fv {
			n, err := fromWire(v)
			if err != nil {
				return e, err
			}
			e.Fields[k] = n
		}
	}
	return e, nil
}

// SplitEdits takes a before hook's edits off the end of what it returned.
func SplitEdits(res []any) ([]any, Edits, error) {
	if len(res) > 0 {
		if e, ok := res[len(res)-1].(Edits); ok {
			return res[:len(res)-1], e, nil
		}
	}
	return res, Edits{}, errors.New("engine: the call didn't return its proposed work item")
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
