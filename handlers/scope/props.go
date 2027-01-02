package scope

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/actions"
	"app/engine"
	"app/models"
)

// Schema is the part of a project's config the pages need: types,
// workflows and fields, in the shapes the frontend reads.
func Schema(p *engine.Project) map[string]any {
	types := make([]map[string]any, len(p.Types))
	for i, t := range p.Types {
		types[i] = map[string]any{"name": t.Name, "label": t.Label, "icon": t.Icon, "children": nonNil(t.Children), "workflow": t.Workflow}
	}

	workflows := make([]map[string]any, len(p.Workflows))
	for i, w := range p.Workflows {
		statuses := make([]map[string]any, len(w.Statuses))
		for j, s := range w.Statuses {
			statuses[j] = map[string]any{"name": s.Name, "label": s.Label, "icon": s.Icon}
		}
		transitions := make([]map[string]any, len(w.Transitions))
		for j, t := range w.Transitions {
			transitions[j] = map[string]any{
				"name": t.Name, "label": t.Label, "icon": t.Icon, "from": orAll(t.From), "to": orAll(t.To),
				"ask": nonNil(t.Ask), "requires": nonNil(t.Requires),
			}
		}
		workflows[i] = map[string]any{"name": w.Name, "initial": w.Initial, "statuses": statuses, "transitions": transitions}
	}

	return map[string]any{
		"key": p.Key, "name": p.Name, "types": types, "workflows": workflows, "fields": fieldProps(p.Fields),
		"commands": commandProps(p.Commands),
	}
}

func fieldProps(list []*engine.Field) []map[string]any {
	fields := make([]map[string]any, len(list))
	for i, f := range list {
		fields[i] = fieldProp(f)
	}
	return fields
}

func fieldProp(f *engine.Field) map[string]any {
	options := make([]map[string]any, len(f.Options))
	for j, o := range f.Options {
		options[j] = map[string]any{"name": o.Name, "label": o.Label, "icon": o.Icon}
	}
	return map[string]any{
		"name": f.Name, "label": f.Label, "icon": f.Icon, "kind": f.Kind, "types": orAll(f.Types), "statuses": orAll(f.Statuses), "required": f.Required,
		"multiline": f.Multiline, "options": options, "multiple": f.Multiple,
		"min": f.Min, "max": f.Max, "integer": f.Integer, "to": orAll(f.To), "inverse": f.Inverse,
	}
}

func commandProps(list []*engine.Command) []map[string]any {
	out := make([]map[string]any, len(list))
	for i, c := range list {
		cmd := map[string]any{"name": c.Name, "icon": c.Icon, "description": c.Description, "types": orAll(c.Types), "input": nil}
		if c.Input != nil {
			cmd["input"] = fieldProp(c.Input)
		}
		out[i] = cmd
	}
	return out
}

// Members are the workspace's people, one group each in a view grouped by a
// user field.
func Members(ctx context.Context, workspace *models.Workspace) ([]map[string]any, error) {
	users, err := model.Query[models.User]().
		WhereRaw("exists (select 1 from user_workspace w where w.user_id = users.id and w.workspace_id = ?)", workspace.ID).
		OrderBy("name").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, len(users))
	for i, u := range users {
		out[i] = userProps(u)
	}
	return out, nil
}

// WorkItems are work items as the pages show them: user and work item fields hold the
// people and work items they point to, not ids.
func WorkItems(ctx context.Context, project *models.Project, p *engine.Project, items []models.WorkItem) ([]map[string]any, error) {
	var userIDs, workItemIDs []int64
	for _, t := range items {
		if t.ParentID != nil {
			workItemIDs = append(workItemIDs, *t.ParentID)
		}
		for name, v := range t.Fields.V {
			if f := p.Field(name); f != nil && (f.Kind == engine.UserKind || f.Kind == engine.WorkItemKind) {
				ids := IDs(v)
				if f.Kind == engine.UserKind {
					userIDs = append(userIDs, ids...)
				} else {
					workItemIDs = append(workItemIDs, ids...)
				}
			}
		}
	}

	users := map[int64]map[string]any{}
	if len(userIDs) > 0 {
		found, err := model.Query[models.User]().WhereIn("id", userIDs).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, u := range found {
			users[u.ID] = userProps(u)
		}
	}
	refs := map[int64]map[string]any{}
	if len(workItemIDs) > 0 {
		found, err := model.Query[models.WorkItem]().WhereIn("id", workItemIDs).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, t := range found {
			refs[t.ID] = map[string]any{"id": t.ID, "number": t.Number, "key": t.Key(), "title": t.Title, "type": t.Type}
		}
	}

	out := make([]map[string]any, len(items))
	for i, t := range items {
		fields := map[string]any{}
		for name, v := range t.Fields.V {
			f := p.Field(name)
			if f == nil {
				continue
			}
			switch f.Kind {
			case engine.UserKind, engine.WorkItemKind:
				lookup := users
				if f.Kind == engine.WorkItemKind {
					lookup = refs
				}
				var list []map[string]any
				for _, id := range IDs(v) {
					if x, ok := lookup[id]; ok {
						list = append(list, x)
					}
				}
				if f.Multiple {
					fields[name] = list
				} else if len(list) > 0 {
					fields[name] = list[0]
				}
			default:
				fields[name] = v
			}
		}
		row := map[string]any{
			"id": t.ID, "number": t.Number, "key": t.Key(), "title": t.Title, "description": t.Description,
			"type": t.Type, "status": t.Status, "tags": nonNil(t.Tags.V), "fields": fields,
			"createdAt": t.CreatedAt, "updatedAt": t.UpdatedAt, "statusChangedAt": t.StatusChangedAt,
		}
		if t.ParentID != nil {
			row["parent"] = refs[*t.ParentID]
		}
		out[i] = row
	}
	return out, nil
}

// AddComputed puts the computed fields among names in the items' rows.
func (s *Project) AddComputed(ctx context.Context, names []string, items []models.WorkItem, rows []map[string]any) error {
	var computed []string
	for _, name := range names {
		if f := s.Config.Project.Field(name); f != nil && f.Kind == engine.Computed {
			computed = append(computed, name)
		}
	}
	if len(computed) == 0 {
		return nil
	}
	values, err := actions.ComputedFields(ctx, s.Project, items, models.CurrentUser(ctx), computed...)
	if err != nil {
		return err
	}
	for i := range items {
		fields := rows[i]["fields"].(map[string]any)
		for name, c := range values[i] {
			if c.Err == nil {
				fields[name] = ComputedValue(c.Value)
			}
		}
	}
	return nil
}

// ComputedValue is a computed field's value as the pages show it: a date, a time
// and a duration, in seconds, say what they are, since as JSON they'd read as
// text and numbers.
func ComputedValue(v any) any {
	switch x := v.(type) {
	case date.Date:
		return map[string]any{"kind": "date", "value": x}
	case time.Time:
		return map[string]any{"kind": "time", "value": x}
	case time.Duration:
		return map[string]any{"kind": "duration", "value": x.Seconds()}
	}
	return v
}

func userProps(u models.User) map[string]any {
	return map[string]any{"id": u.ID, "handle": u.Handle, "name": u.Name}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// orAll keeps a list that means "every one" as null: JSON would otherwise
// send an empty list, which means none.
func orAll(s []string) any {
	if s == nil {
		return nil
	}
	return s
}
