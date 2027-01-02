package engine

import "slices"

type eventSpec struct {
	before bool
	keys   []string
}

var events = map[string]eventSpec{
	"work_item.create":     {true, []string{"types"}},
	"work_item.update":     {true, []string{"types", "fields"}},
	"work_item.transition": {true, []string{"types", "from", "to", "transition"}},
	"work_item.delete":     {true, []string{"types"}},
}

// Attributes a work_item.update filter can name besides fields.
var workItemUpdateAttributes = []string{"title", "description", "tags", "parent"}

func (d *decoder) automation(p *Project, path string, line int, v any) {
	m, _ := v.(map[string]any)
	switch m["$kind"] {
	case "hook":
		if h := d.hook(p, path, line, v); h != nil {
			p.Hooks = append(p.Hooks, h)
		}
	case "job":
		o := d.object(path, line, v, "")
		job := &Job{Name: o.str("name", true), Description: o.str("description", false), Fn: o.fn("run", true), Line: o.line}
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
	h := &Hook{Phase: o.str("phase", true), Name: o.str("name", true), Description: o.str("description", false), Event: o.str("on", true), Fn: o.fn("run", true), Line: o.line}
	name := "h." + h.Phase
	spec, ok := events[h.Event]
	switch {
	case h.Event == "":
	case !ok:
		o.errf("on", "%s: unknown event %q", name, h.Event)
	case h.Phase == "before" && !spec.before:
		o.errf("on", "%s: %s has no before hooks: time passing can't be rejected", name, h.Event)
	}
	if ok {
		d.filter(p, o, h, spec)
	}
	return h
}

// filter reads the keys of a hook's table besides name, on and run.
func (d *decoder) filter(p *Project, o *obj, h *Hook, spec eventSpec) {
	for _, key := range sortedKeys(o.m) {
		if o.used[key] || key == "$kind" || key == "$line" {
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
	if slices.Contains(spec.keys, "fields") {
		h.Filter.Fields = check("fields", func(n string) bool {
			f := p.Field(n)
			return slices.Contains(workItemUpdateAttributes, n) || (f != nil && f.Kind != Computed)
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
	c.Icon = o.icon()
	c.Description = o.str("description", false)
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
