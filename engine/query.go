package engine

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
)

type Query []Cond

// Cond is one condition. With Op "in", the value matches any of Values,
// which may include None, Me and a Range. The comparisons ("ne", "lt", "lte", "gt",
// "gte") hold their operand in Values[0]. "where" is a query on the linked
// work item, in Sub.
type Cond struct {
	Key    string
	Op     string
	Values []any
	Sub    Query
}

// Contains matches the work items whose title or key contains text, ignoring
// case: a search typed into a view or a picker, which no config writes.
func Contains(text string) Cond {
	return Cond{Op: "contains", Values: []any{text}}
}

// A Range matches the values from From to To, both included, with at most one
// of them nil for an open end. It's a value a view's filter bar narrows by,
// which no config writes.
type Range struct {
	From any
	To   any
}

type valueKind int

const (
	vString valueKind = iota
	vNumber
	vDate
	vTime
	vStatus
	vType
	vOption
	vUser
	vWorkItem
)

type keySpec struct {
	kind  valueKind
	field *Field // for vOption
}

type queryContext struct {
	view bool // q.me() is allowed
}

func (p *Project) workItemKeys() map[string]keySpec {
	keys := map[string]keySpec{
		"key":               {kind: vString},
		"title":             {kind: vString},
		"type":              {kind: vType},
		"status":            {kind: vStatus},
		"tags":              {kind: vString},
		"parent":            {kind: vWorkItem},
		"created_at":        {kind: vTime},
		"updated_at":        {kind: vTime},
		"status_changed_at": {kind: vTime},
	}
	for _, f := range p.Fields {
		if f.Kind != Computed {
			keys[f.Name] = fieldSpec(f)
		}
	}
	return keys
}

func fieldSpec(f *Field) keySpec {
	switch f.Kind {
	case Number:
		return keySpec{kind: vNumber}
	case Select:
		return keySpec{kind: vOption, field: f}
	case DateKind:
		return keySpec{kind: vDate}
	case UserKind:
		return keySpec{kind: vUser}
	case WorkItemKind:
		return keySpec{kind: vWorkItem}
	}
	return keySpec{kind: vString}
}

// WorkItemQuery checks a query a function passed to work_items.find or work_items.count.
func (p *Project) WorkItemQuery(v any) (Query, error) {
	d := &decoder{}
	q := d.query(p, "", 0, v, queryContext{})
	return q, d.err()
}

// FindOptions is how work_items.find orders and cuts its result: sort keys as a
// view's `sort` takes them, "-" for descending, and at most Limit work items.
type FindOptions struct {
	Sort  []string
	Limit int
}

// unsortable says why work items can't be sorted by an attribute or field the
// project has, or is empty when they can.
func (p *Project) unsortable(name string) string {
	f := p.Field(name)
	switch {
	case name == "tags" || f != nil && (f.Kind == List || f.Multiple):
		return fmt.Sprintf("can't sort by %s: it holds several values", name)
	case name == "description":
		return "can't sort by description"
	}
	return ""
}

// WorkItemFindOptions checks the options a function passed to work_items.find.
func (p *Project) WorkItemFindOptions(v any) (FindOptions, error) {
	var o FindOptions
	m, ok := asMap(v)
	if !ok {
		return o, fmt.Errorf("options must be a table such as { sort = { \"due\" }, limit = 10 }, got %s", describe(v))
	}
	for _, k := range sortedKeys(m) {
		switch k {
		case "$kind", "$line":
		case "sort":
			list, ok := asList(m[k])
			if !ok {
				if s, isStr := m[k].(string); isStr {
					list, ok = []any{s}, true
				}
			}
			if !ok {
				return o, fmt.Errorf("sort must be a list of names, got %s", describe(m[k]))
			}
			for _, el := range list {
				name, _ := el.(string)
				bare := strings.TrimPrefix(name, "-")
				f := p.Field(bare)
				if !slices.Contains(showable, bare) && (f == nil || f.Kind == Computed) {
					return o, fmt.Errorf("sort: no attribute or stored field named %q", bare)
				}
				if why := p.unsortable(bare); why != "" {
					return o, fmt.Errorf("sort: %s", why)
				}
				o.Sort = append(o.Sort, name)
			}
		case "limit":
			n, ok := m[k].(float64)
			if !ok || n < 1 || n != float64(int(n)) {
				return o, fmt.Errorf("limit must be a whole number from 1, got %s", describe(m[k]))
			}
			o.Limit = int(n)
		default:
			return o, fmt.Errorf("%s: unknown option; work_items.find takes sort and limit", k)
		}
	}
	return o, nil
}

func (d *decoder) query(p *Project, path string, line int, v any, ctx queryContext) Query {
	return d.queryWith(p, path, line, v, ctx, p.workItemKeys(), true)
}

func (d *decoder) queryWith(p *Project, path string, line int, v any, ctx queryContext, keys map[string]keySpec, items bool) Query {
	m, ok := asMap(v)
	if !ok {
		d.addf(line, path, "must be a query table, got %s", describe(v))
		return nil
	}
	q := Query{}
	for _, key := range sortedKeys(m) {
		kp := join(path, key)
		spec, ok := keys[key]
		if !ok {
			if f := p.Field(key); items && f != nil && f.Kind == Computed {
				d.addf(line, kp, "computed fields can't be queried")
			} else {
				d.addf(line, kp, "unknown key")
			}
			continue
		}
		if c, ok := d.cond(p, kp, line, key, spec, m[key], ctx); ok {
			q = append(q, c)
		}
	}
	return q
}

func (d *decoder) cond(p *Project, path string, line int, key string, spec keySpec, v any, ctx queryContext) (Cond, bool) {
	c := Cond{Key: key, Op: "in"}
	switch x := v.(type) {
	case Op:
		if x.Op != "ne" && !comparable(spec.kind) {
			d.addf(line, path, "q.%s compares numbers, dates and times, not %s", x.Op, kindLabel(spec.kind))
			return c, false
		}
		c.Op = x.Op
		c.Values = []any{x.Value}
	case []any:
		if len(x) == 0 {
			d.addf(line, path, "an empty list matches nothing")
			return c, false
		}
		c.Values = x
	case map[string]any:
		if spec.kind == vWorkItem && x["$kind"] == nil {
			c.Op = "where"
			c.Sub = d.queryWith(p, path, line, x, ctx, p.workItemKeys(), true)
			return c, true
		}
		c.Values = []any{x}
	default:
		c.Values = []any{x}
	}
	ok := true
	for i, val := range c.Values {
		vp := path
		if len(c.Values) > 1 {
			vp = index(path, i)
		}
		if err := checkValue(p, spec, val, ctx); err != nil {
			d.addf(line, vp, "%v", err)
			ok = false
		}
	}
	return c, ok
}

func comparable(k valueKind) bool {
	return k == vNumber || k == vDate || k == vTime
}

func kindLabel(k valueKind) string {
	switch k {
	case vString:
		return "text"
	case vNumber:
		return "a number"
	case vDate:
		return "a date"
	case vTime:
		return "a time"
	case vStatus:
		return "a status name"
	case vType:
		return "a type name"
	case vOption:
		return "an option key"
	case vUser:
		return "a user or a handle"
	case vWorkItem:
		return "a work item or a work item key"
	}
	return "a value"
}

func checkValue(p *Project, spec keySpec, v any, ctx queryContext) error {
	switch v.(type) {
	case None:
		return nil
	case Me:
		if spec.kind != vUser {
			return fmt.Errorf("q.me() stands for a user, not %s", kindLabel(spec.kind))
		}
		if !ctx.view {
			return fmt.Errorf("q.me() works only in view queries")
		}
		return nil
	case Op:
		return fmt.Errorf("q comparisons can't go in a list")
	}
	want := kindLabel(spec.kind)
	switch spec.kind {
	case vString:
		if _, ok := v.(string); !ok {
			return fmt.Errorf("must be %s, got %s", want, describe(v))
		}
	case vNumber:
		if _, ok := v.(float64); !ok {
			return fmt.Errorf("must be %s, got %s", want, describe(v))
		}
	case vDate:
		if r, ok := v.(Relative); ok && r.Base == "today" {
			return nil
		}
		if _, ok := v.(date.Date); !ok {
			return fmt.Errorf("must be %s, got %s", want, describe(v))
		}
	case vTime:
		if r, ok := v.(Relative); ok && r.Base == "now" {
			return nil
		}
		if _, ok := v.(time.Time); !ok {
			return fmt.Errorf("must be %s, got %s", want, describe(v))
		}
	case vStatus:
		s, _ := v.(string)
		if !slices.Contains(p.statusNames(), s) {
			return fmt.Errorf("no status named %v", quoted(v))
		}
	case vType:
		s, _ := v.(string)
		if p.Type(s) == nil {
			return fmt.Errorf("no type named %v", quoted(v))
		}
	case vOption:
		s, _ := v.(string)
		if !slices.ContainsFunc(spec.field.Options, func(o Option) bool { return o.Name == s }) {
			return fmt.Errorf("%s has no option %v", spec.field.Name, quoted(v))
		}
	case vUser, vWorkItem:
		// A user may also be given by handle and a work item by key; neither is
		// checked against real data, so one that matches nothing finds nothing.
		if _, ok := v.(string); ok {
			return nil
		}
		switch v.(type) {
		case User:
			if spec.kind == vUser {
				return nil
			}
		case WorkItemRef:
			if spec.kind == vWorkItem {
				return nil
			}
		}
		return fmt.Errorf("must be %s, got %s", want, describe(v))
	}
	return nil
}

func quoted(v any) string {
	if s, ok := v.(string); ok {
		return fmt.Sprintf("%q", s)
	}
	return describe(v)
}
