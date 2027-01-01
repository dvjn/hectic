package scope

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/engine"
	"app/models"
)

// Matches is what a work item picker offers as someone types, loaded only when
// the picker asks for it in a partial reload. ?pick= names the picker:
// "field:sprint" for a field, "input:Split" for a command's input,
// "parent:story" for the parent of a story, and "link" for any work item. ?q= is the text typed. A work item
// never matches for itself: pass it as except.
func Matches(r *web.Request, s *Project, except ...int64) *inertia.Prop {
	return inertia.Optional(func(ctx context.Context) (map[string]any, error) {
		pick, q := r.URL.Query().Get("pick"), r.URL.Query().Get("q")
		out := map[string]any{"pick": pick, "q": q, "items": []map[string]any{}}
		query, ok := pickQuery(s.Config.Project, pick)
		if !ok {
			return out, nil
		}
		found, err := actions.SearchWorkItems(ctx, s.Project, query, q, models.CurrentUser(r), 0, 50)
		if err != nil {
			return nil, err
		}
		found = slices.DeleteFunc(found, func(t models.WorkItem) bool { return slices.Contains(except, t.ID) })
		p := s.Config.Project
		position := func(t models.WorkItem) int {
			if w := p.WorkflowFor(t.Type); w != nil {
				return slices.IndexFunc(w.Statuses, func(st engine.Status) bool { return st.Name == t.Status })
			}
			return 0
		}
		slices.SortStableFunc(found, func(a, b models.WorkItem) int { return cmp.Compare(position(a), position(b)) })
		items := make([]map[string]any, 0, 20)
		for _, t := range found[:min(len(found), 20)] {
			label := t.Status
			if i := position(t); i >= 0 && p.WorkflowFor(t.Type) != nil {
				label = p.WorkflowFor(t.Type).Statuses[i].Label
			}
			items = append(items, map[string]any{"id": t.ID, "key": t.Key(), "title": t.Title, "type": t.Type, "status": label})
		}
		out["items"] = items
		return out, nil
	})
}

// pickQuery is the query for the work items a picker may hold.
func pickQuery(p *engine.Project, pick string) (engine.Query, bool) {
	kind, name, _ := strings.Cut(pick, ":")
	switch kind {
	case "field":
		return fieldQuery(p.Field(name))
	case "input":
		for _, c := range p.Commands {
			if c.Name == name {
				return fieldQuery(c.Input)
			}
		}
	case "link":
		return engine.Query{}, true
	case "parent":
		var types []any
		for _, t := range p.Types {
			if slices.Contains(t.Children, name) {
				types = append(types, t.Name)
			}
		}
		if len(types) > 0 {
			return engine.Query{{Key: "type", Op: "in", Values: types}}, true
		}
	}
	return nil, false
}

func fieldQuery(f *engine.Field) (engine.Query, bool) {
	if f == nil || f.Kind != engine.WorkItemKind {
		return nil, false
	}
	var q engine.Query
	if len(f.To) > 0 {
		types := make([]any, len(f.To))
		for i, t := range f.To {
			types[i] = t
		}
		q = append(q, engine.Cond{Key: "type", Op: "in", Values: types})
	}
	return append(q, f.Choices...), true
}
