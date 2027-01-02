package scope

import (
	"strings"

	"app/engine"
	"app/models"
)

// Mentioned are the ids changes name: the people who made them and those in
// their user fields, and the work items in their parents and work item fields.
func Mentioned(p *engine.Project, changes []models.WorkItemChange) (people, items []int64) {
	for _, c := range changes {
		if c.ActorID != nil {
			people = append(people, *c.ActorID)
		}
		for key, d := range c.Diff.V {
			switch RefersTo(p, key) {
			case engine.UserKind:
				people = append(append(people, IDs(d.Old)...), IDs(d.New)...)
			case engine.WorkItemKind:
				items = append(append(items, IDs(d.Old)...), IDs(d.New)...)
			}
		}
	}
	return people, items
}

// RefersTo is what the ids under a diff's key stand for: engine.UserKind,
// engine.WorkItemKind, or another kind for values that aren't ids.
func RefersTo(p *engine.Project, key string) engine.FieldKind {
	if key == "parent" {
		return engine.WorkItemKind
	}
	if f := p.Field(strings.TrimPrefix(key, "fields.")); f != nil {
		return f.Kind
	}
	return ""
}

// IDs are the ids a diff value holds: one, a list, or none.
func IDs(v any) []int64 {
	switch x := v.(type) {
	case float64:
		return []int64{int64(x)}
	case int64:
		return []int64{x}
	case []any:
		var out []int64
		for _, e := range x {
			out = append(out, IDs(e)...)
		}
		return out
	}
	return nil
}
