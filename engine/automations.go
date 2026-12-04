package engine

import "slices"

type eventSpec struct {
	before bool
	keys   []string
}

var events = map[string]eventSpec{
	"task.create":     {true, []string{"types"}},
	"task.update":     {true, []string{"types", "fields"}},
	"task.transition": {true, []string{"types", "from", "to", "transition"}},
	"task.delete":     {true, []string{"types"}},
	"cycle.create":    {true, []string{"kind"}},
	"cycle.update":    {true, []string{"kind", "fields"}},
	"cycle.delete":    {true, []string{"kind"}},
	"cycle.start":     {false, []string{"kind"}},
	"cycle.end":       {false, []string{"kind"}},
}

// Attributes a task.update or cycle.update filter can name besides fields.
var (
	taskUpdateAttributes  = []string{"title", "description", "tags", "parent"}
	cycleUpdateAttributes = []string{"starts_on", "ends_on"}
)

func (d *decoder) automation(p *Project, path string, line int, v any) {
	m, _ := v.(map[string]any)
	switch m["$kind"] {
	case "hook":
		if h := d.hook(p, path, line, v); h != nil {
			p.Hooks = append(p.Hooks, h)
		}
	case "job":
		o := d.object(path, line, v, "")
		job := &Job{Fn: o.fn("fn", true), Line: o.line}
		when := o.str("when", true)
		s, err := ParseSchedule(when)
		if err != nil {
			o.errf("", "%v", err)
		}
		job.When = s
		o.done()
		p.Jobs = append(p.Jobs, job)
	case "command":
		if c := d.command(p, path, line, v); c != nil {
			p.Commands = append(p.Commands, c)
		}
	default:
		d.addf(lineOf(v, line), path, "must be h.before, h.after, h.schedule or h.command, got %s", describe(v))
	}
}

func (d *decoder) hook(p *Project, path string, line int, v any) *Hook {
	o := d.object(path, line, v, "")
	h := &Hook{Phase: o.str("phase", true), Event: o.str("event", true), Fn: o.fn("fn", true), Line: o.line}
	name := "h." + h.Phase
	spec, ok := events[h.Event]
	switch {
	case !ok:
		o.errf("", "%s: unknown event %q", name, h.Event)
	case h.Phase == "before" && !spec.before:
		o.errf("", "%s: %s has no before hooks: time passing can't be rejected", name, h.Event)
	}
	if fv := o.get("filter"); fv != nil && ok {
		fo := d.object(o.at("filter"), o.line, fv, "a filter table")
		if fo != nil {
			d.filter(p, fo, h, spec)
		}
	}
	o.done()
	return h
}

func (d *decoder) filter(p *Project, o *obj, h *Hook, spec eventSpec) {
	for _, key := range sortedKeys(o.m) {
		if key == "$kind" || key == "$line" {
			continue
		}
		if !slices.Contains(spec.keys, key) {
			o.used[key] = true
			o.errf(key, "doesn't apply to %s", h.Event)
		}
	}
	statuses := p.statusNames()
	check := func(key string, valid func(string) bool, what string) []string {
		names := o.names(key)
		for _, n := range names {
			if !valid(n) {
				o.errf(key, "no %s named %q", what, n)
			}
		}
		return names
	}
	if slices.Contains(spec.keys, "types") {
		h.Filter.Types = check("types", func(n string) bool { return p.Type(n) != nil }, "type")
	}
	if slices.Contains(spec.keys, "from") {
		h.Filter.From = check("from", func(n string) bool { return slices.Contains(statuses, n) }, "status")
		h.Filter.To = check("to", func(n string) bool { return slices.Contains(statuses, n) }, "status")
		h.Filter.Transitions = check("transition", func(n string) bool {
			for _, w := range p.Workflows {
				if w.Transition(n) != nil {
					return true
				}
			}
			return false
		}, "transition")
	}
	if slices.Contains(spec.keys, "kind") {
		h.Filter.Kinds = check("kind", func(n string) bool { return p.CycleKind(n) != nil }, "kind of cycle")
	}
	if slices.Contains(spec.keys, "fields") {
		h.Filter.Fields = check("fields", func(n string) bool {
			if h.Event == "task.update" {
				f := p.Field(n)
				return slices.Contains(taskUpdateAttributes, n) || (f != nil && f.Kind != Computed)
			}
			if slices.Contains(cycleUpdateAttributes, n) {
				return true
			}
			for _, k := range p.CycleKinds {
				if k.Field(n) != nil {
					return true
				}
			}
			return false
		}, "field or attribute")
	}
	o.done()
}

func (d *decoder) command(p *Project, path string, line int, v any) *Command {
	o := d.decl(path, line, v, "command")
	if o == nil {
		return nil
	}
	c := &Command{Line: o.line}
	if c.Name = o.str("name", true); c.Name != "" && slices.ContainsFunc(p.Commands, func(x *Command) bool { return x.Name == c.Name }) {
		o.errf("name", "another command is named %q", c.Name)
	}
	if c.Types = o.names("types"); c.Types != nil {
		for _, t := range c.Types {
			if p.Type(t) == nil {
				o.errf("types", "no type named %q", t)
			}
		}
	}
	if in := o.get("input"); in != nil {
		c.Input = d.field(p, o.at("input"), o.line, "input", in, commandInput)
	}
	c.Run = o.fn("run", true)
	o.done()
	return c
}

func (p *Project) statusNames() []string {
	var out []string
	for _, w := range p.Workflows {
		for _, s := range w.Statuses {
			if !slices.Contains(out, s.Name) {
				out = append(out, s.Name)
			}
		}
	}
	return out
}
