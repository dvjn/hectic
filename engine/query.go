package engine

import (
	"fmt"
	"slices"
	"time"

	"go.laravel.com/date"
)

type Query []Cond

// Cond is one condition. With Op "in", the value matches any of Values,
// which may include None and Me. The comparisons ("ne", "lt", "lte", "gt",
// "gte") hold their operand in Values[0]. "where" is a query on a linked
// cycle, in Sub.
type Cond struct {
	Key    string
	Op     string
	Values []any
	Sub    Query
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
	vTask
	vCycle
	vState
	vKind
)

type keySpec struct {
	kind  valueKind
	field *Field // for vOption, and vCycle's sub-queries
}

type queryContext struct {
	view bool // q.me() is allowed
}

func (p *Project) taskKeys() map[string]keySpec {
	keys := map[string]keySpec{
		"key":               {kind: vString},
		"title":             {kind: vString},
		"type":              {kind: vType},
		"status":            {kind: vStatus},
		"tags":              {kind: vString},
		"parent":            {kind: vTask},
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
	case TaskKind:
		return keySpec{kind: vTask}
	case Cycle:
		return keySpec{kind: vCycle, field: f}
	}
	return keySpec{kind: vString}
}

// cycleKeys is what a query on cycles can name: the fields of one kind, or
// of every kind when kind is empty.
func (p *Project) cycleKeys(kind string) map[string]keySpec {
	keys := map[string]keySpec{
		"kind":      {kind: vKind},
		"number":    {kind: vNumber},
		"name":      {kind: vString},
		"starts_on": {kind: vDate},
		"ends_on":   {kind: vDate},
		"state":     {kind: vState},
	}
	for _, k := range p.CycleKinds {
		if kind != "" && k.Name != kind {
			continue
		}
		for _, f := range k.Fields {
			keys[f.Name] = fieldSpec(f)
		}
	}
	return keys
}

// TaskQuery checks a query a function passed to tasks.find or tasks.count.
func (p *Project) TaskQuery(v any) (Query, error) {
	d := &decoder{}
	q := d.query(p, "", 0, v, queryContext{})
	return q, d.err()
}

// CycleQuery checks a query a function passed to cycles.find or cycles.count.
func (p *Project) CycleQuery(v any) (Query, error) {
	d := &decoder{}
	q := d.queryWith(p, "", 0, v, queryContext{}, p.cycleKeys(""), false)
	return q, d.err()
}

func (d *decoder) query(p *Project, path string, line int, v any, ctx queryContext) Query {
	return d.queryWith(p, path, line, v, ctx, p.taskKeys(), true)
}

func (d *decoder) queryWith(p *Project, path string, line int, v any, ctx queryContext, keys map[string]keySpec, tasks bool) Query {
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
			if f := p.Field(key); tasks && f != nil && f.Kind == Computed {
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
		if spec.kind == vCycle && x["$kind"] == nil {
			kind := ""
			if spec.field != nil {
				kind = spec.field.CycleKind
			}
			c.Op = "where"
			c.Sub = d.queryWith(p, path, line, x, ctx, p.cycleKeys(kind), false)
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
	case vTask:
		return "a task or a task key"
	case vCycle:
		return "a cycle"
	case vState:
		return `"upcoming", "running" or "past"`
	case vKind:
		return "a kind of cycle"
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
	case vState:
		s, _ := v.(string)
		if s != "upcoming" && s != "running" && s != "past" {
			return fmt.Errorf("must be %s, got %v", want, quoted(v))
		}
	case vKind:
		s, _ := v.(string)
		if p.CycleKind(s) == nil {
			return fmt.Errorf("no kind of cycle named %v", quoted(v))
		}
	case vUser, vTask, vCycle:
		// A user may also be given by handle and a task by key; neither is
		// checked against real data, so one that matches nothing finds nothing.
		if _, ok := v.(string); ok && spec.kind != vCycle {
			return nil
		}
		switch v.(type) {
		case User:
			if spec.kind == vUser {
				return nil
			}
		case TaskRef:
			if spec.kind == vTask {
				return nil
			}
		case map[string]any:
			if spec.kind == vCycle && v.(map[string]any)["$kind"] == nil {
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
