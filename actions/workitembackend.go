package actions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/engine"
	"app/models"
)

// Computed is a computed field's value for one work item, or the error its
// function raised.
type Computed struct {
	Value any
	Err   error
}

// ComputedFields runs the computed fields that apply to the work item's type,
// each on every read. viewer is whoever is reading, for q.me() in queries.
func ComputedFields(ctx context.Context, project *models.Project, item *models.WorkItem, viewer *models.User) (map[string]Computed, error) {
	cfg, err := LoadedConfig(ctx, project)
	if err != nil {
		return nil, err
	}
	workers, err := Workers(ctx, project)
	if err != nil {
		return nil, err
	}
	values, err := workItemValues(ctx, project, cfg, []models.WorkItem{*item})
	if err != nil {
		return nil, err
	}

	out := map[string]Computed{}
	for _, f := range cfg.Project.Fields {
		if f.Kind != engine.Computed || !f.Applies(item.Type, item.Status) {
			continue
		}
		res, err := workers.Call(ctx, Backend(ctx, project, viewer), f.Value, values[0])
		var v any
		if len(res) > 0 {
			v = res[0]
		}
		out[f.Name] = Computed{Value: v, Err: err}
	}
	return out, nil
}

// Backend answers the data calls a project's functions make.
func Backend(ctx context.Context, project *models.Project, viewer *models.User) engine.Backend {
	clock := engine.Clock(ctx)
	return func(name string, args []any) (any, error) {
		switch name {
		case "work_items.find":
			q, _ := args[0].(engine.Query)
			var opts engine.FindOptions
			if len(args) > 1 {
				opts, _ = args[1].(engine.FindOptions)
			}
			items, err := FindWorkItemsBy(ctx, project, q, viewer, opts)
			if err != nil {
				return nil, err
			}
			return projectWorkItemValues(ctx, project, items)
		case "work_items.count":
			q, _ := args[0].(engine.Query)
			return CountWorkItems(ctx, project, q, viewer)
		case "work_items.get":
			id, _ := args[0].(float64)
			item, err := model.Query[models.WorkItem]().WhereEq("project_id", project.ID).WhereEq("id", int64(id)).First(ctx)
			if errors.Is(err, sql.ErrNoRows) {
				return nil, nil
			}
			if err != nil {
				return nil, err
			}
			values, err := projectWorkItemValues(ctx, project, []models.WorkItem{item})
			if err != nil {
				return nil, err
			}
			return values[0], nil
		case "work_item.links":
			id, _ := args[0].(float64)
			name, _ := args[1].(string)
			inverse, _ := args[2].(bool)
			return linkedValues(ctx, project, int64(id), name, inverse)
		case "users.get":
			handle, _ := args[0].(string)
			user, err := model.Query[models.User]().
				WhereEq("handle", handle).
				WhereRaw("exists (select 1 from user_workspace w where w.user_id = users.id and w.workspace_id = ?)", project.WorkspaceID).
				First(ctx)
			if errors.Is(err, sql.ErrNoRows) {
				return nil, fmt.Errorf("no user with handle %q in this workspace", handle)
			}
			if err != nil {
				return nil, err
			}
			return engine.User{ID: user.ID, Handle: user.Handle, Name: user.Name}, nil
		case "work_item.transition", "work_item.update", "work_items.create":
			return nil, fmt.Errorf("%s can't be called here: only after hooks, scheduled jobs and commands make changes", writeNames[name])
		}
		return clock(name, args)
	}
}

// linkedValues are the work items linked to one by the named link, for item:links.
func linkedValues(ctx context.Context, project *models.Project, id int64, name string, inverse bool) ([]engine.WorkItem, error) {
	cfg, err := LoadedConfig(ctx, project)
	if err != nil {
		return nil, err
	}
	k := cfg.Project.Link(name)
	if k == nil {
		return nil, fmt.Errorf("no link named %q", name)
	}
	if inverse && k.Inverse == "" {
		return nil, fmt.Errorf("the %q link has no inverse: it reads the same from both work items", name)
	}
	links, err := WorkItemLinks(ctx, cfg.Project, &models.WorkItem{ID: id})
	if err != nil {
		return nil, err
	}
	var items []models.WorkItem
	for _, l := range links {
		if l.Kind == k && l.Inverse == inverse {
			items = append(items, l.Item)
		}
	}
	return workItemValues(ctx, project, cfg, items)
}

var writeNames = map[string]string{
	"work_item.transition": "item:transition", "work_item.update": "item:update", "work_items.create": "work_items.create",
}

// writer serves the calls that change work items, for an after hook. Each is a
// full change in the hook's chain.
func (r *hooks) writer(ctx context.Context, read engine.Backend) engine.Backend {
	if up, ok := ctx.Value(chainKey{}).(*chain); ok {
		nested := *up
		nested.nested = true
		ctx = context.WithValue(ctx, chainKey{}, &nested)
	}
	actor := r.chain.actor
	load := func(arg any) (*models.WorkItem, error) {
		id, _ := arg.(float64)
		item, err := model.Query[models.WorkItem]().WhereEq("project_id", r.project.ID).WhereEq("id", int64(id)).First(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("the work item no longer exists")
		}
		return &item, err
	}
	result := func(item *models.WorkItem) (any, error) {
		values, err := workItemValues(ctx, r.project, r.cfg, []models.WorkItem{*item})
		if err != nil {
			return nil, err
		}
		return values[0], nil
	}
	return func(name string, args []any) (any, error) {
		switch name {
		case "work_item.transition":
			item, err := load(arg(args, 0))
			if err != nil {
				return nil, err
			}
			to, _ := arg(args, 1).(string)
			opts, _ := arg(args, 2).(map[string]any)
			via, _ := opts["via"].(string)
			comment, _ := opts["comment"].(string)
			if err := TransitionWorkItem(ctx, r.project, actor, item, Move{To: to, Via: via, Comment: comment, Fields: inputFields(opts["fields"])}); err != nil {
				return nil, plain(err)
			}
			return result(item)
		case "work_item.update":
			item, err := load(arg(args, 0))
			if err != nil {
				return nil, err
			}
			attrs, _ := arg(args, 1).(map[string]any)
			opts, _ := arg(args, 2).(map[string]any)
			edit, err := editFromAttrs(attrs)
			if err != nil {
				return nil, err
			}
			edit.Comment, _ = opts["comment"].(string)
			if err := UpdateWorkItem(ctx, r.project, actor, item, edit); err != nil {
				return nil, plain(err)
			}
			return result(item)
		case "work_items.create":
			attrs, _ := arg(args, 0).(map[string]any)
			typ, _ := attrs["type"].(string)
			delete(attrs, "type")
			edit, err := editFromAttrs(attrs)
			if err != nil {
				return nil, err
			}
			in := NewWorkItem{Type: typ, ParentID: edit.ParentID, Fields: edit.Fields}
			if edit.Title != nil {
				in.Title = *edit.Title
			}
			if edit.Description != nil {
				in.Description = *edit.Description
			}
			if edit.Tags != nil {
				in.Tags = *edit.Tags
			}
			item, err := CreateWorkItem(ctx, r.project, actor, in)
			if err != nil {
				return nil, plain(err)
			}
			return result(item)
		}
		return read(name, args)
	}
}

func arg(args []any, i int) any {
	if i < len(args) {
		return args[i]
	}
	return nil
}

// plain is a nested change's refusal as Lua sees it: the message alone.
func plain(err error) error {
	var inv *Invalid
	if errors.As(err, &inv) {
		if msg, ok := inv.Problems["change"]; ok && len(inv.Problems) == 1 {
			return errors.New(msg)
		}
	}
	return err
}

func inputFields(v any) map[string]any {
	m, _ := v.(map[string]any)
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, x := range m {
		out[k] = inputValue(x)
	}
	return out
}

// editFromAttrs reads the attributes item:update and work_items.create take.
func editFromAttrs(attrs map[string]any) (WorkItemEdit, error) {
	var edit WorkItemEdit
	for k, v := range attrs {
		switch k {
		case "title":
			s, ok := v.(string)
			if !ok {
				return edit, errors.New("title must be a string")
			}
			edit.Title = &s
		case "description":
			var d string
			switch x := v.(type) {
			case string:
				d = x
			case engine.None:
			default:
				return edit, errors.New("description must be a string or q.none")
			}
			edit.Description = &d
		case "tags":
			tags, ok := stringList(inputValue(v))
			if !ok {
				return edit, errors.New("tags must be a list of strings")
			}
			edit.Tags = &tags
		case "parent":
			switch p := v.(type) {
			case engine.WorkItemRef:
				edit.ParentID = &p.ID
			case engine.None:
				edit.RemoveParent = true
			default:
				return edit, errors.New("parent must be a work item or q.none")
			}
		case "fields":
			edit.Fields = inputFields(v)
		default:
			return edit, fmt.Errorf("%s can't be set: the writable attributes are title, description, tags, parent and fields", k)
		}
	}
	return edit, nil
}

func projectWorkItemValues(ctx context.Context, project *models.Project, items []models.WorkItem) ([]engine.WorkItem, error) {
	cfg, err := LoadedConfig(ctx, project)
	if err != nil {
		return nil, err
	}
	return workItemValues(ctx, project, cfg, items)
}

// workItemValues turns stored work items into what the project's functions see:
// users with their handles and names, work items referred to by key, dates as
// dates.
func workItemValues(ctx context.Context, project *models.Project, cfg *engine.ProjectConfig, items []models.WorkItem) ([]engine.WorkItem, error) {
	var userIDs, workItemIDs []int64
	for _, t := range items {
		if t.ParentID != nil {
			workItemIDs = append(workItemIDs, *t.ParentID)
		}
		for name, v := range t.Fields.V {
			f := cfg.Project.Field(name)
			if f == nil {
				continue
			}
			switch f.Kind {
			case engine.UserKind:
				userIDs = append(userIDs, storedIDs(v)...)
			case engine.WorkItemKind:
				workItemIDs = append(workItemIDs, storedIDs(v)...)
			}
		}
	}

	r, err := loadRefs(ctx, project, userIDs, workItemIDs)
	if err != nil {
		return nil, err
	}

	out := make([]engine.WorkItem, len(items))
	for i, t := range items {
		v := engine.WorkItem{
			ID:              t.ID,
			Key:             t.Key(),
			Number:          t.Number,
			Title:           t.Title,
			Type:            t.Type,
			Status:          t.Status,
			Tags:            t.Tags.V,
			Fields:          map[string]any{},
			CreatedAt:       t.CreatedAt,
			UpdatedAt:       t.UpdatedAt,
			StatusChangedAt: t.StatusChangedAt,
		}
		if t.Description != nil {
			v.Description = *t.Description
		}
		if t.ParentID != nil {
			v.Parent = &engine.WorkItemRef{ID: *t.ParentID, Key: r.keys[*t.ParentID]}
		}
		for name, stored := range t.Fields.V {
			f := cfg.Project.Field(name)
			if f == nil {
				continue
			}
			if value, ok := fieldValue(f, stored, r); ok {
				v.Fields[name] = value
			}
		}
		out[i] = v
	}
	return out, nil
}

// refs are what stored ids stand for: users, and work items by key.
type refs struct {
	users map[int64]engine.User
	keys  map[int64]string
}

func loadRefs(ctx context.Context, project *models.Project, userIDs, workItemIDs []int64) (refs, error) {
	r := refs{users: map[int64]engine.User{}, keys: map[int64]string{}}
	if len(userIDs) > 0 {
		found, err := model.Query[models.User]().WhereIn("id", userIDs).Get(ctx)
		if err != nil {
			return r, err
		}
		for _, u := range found {
			r.users[u.ID] = engine.User{ID: u.ID, Handle: u.Handle, Name: u.Name}
		}
	}
	if len(workItemIDs) > 0 {
		found, err := model.Query[models.WorkItem]().WhereIn("id", workItemIDs).Get(ctx)
		if err != nil {
			return r, err
		}
		for _, t := range found {
			r.keys[t.ID] = t.Key()
		}
	}
	return r, nil
}

func fieldValue(f *engine.Field, stored any, r refs) (any, bool) {
	switch f.Kind {
	case engine.Text, engine.Select:
		s, ok := stored.(string)
		return s, ok
	case engine.Number:
		n, ok := stored.(float64)
		return n, ok
	case engine.DateKind:
		s, _ := stored.(string)
		d, err := date.Parse(s)
		return d, err == nil
	case engine.List:
		els, ok := stringList(stored)
		return els, ok
	case engine.UserKind, engine.WorkItemKind:
		var found []any
		for _, id := range storedIDs(stored) {
			if f.Kind == engine.UserKind {
				if u, ok := r.users[id]; ok {
					found = append(found, u)
				}
			} else if key, ok := r.keys[id]; ok {
				found = append(found, engine.WorkItemRef{ID: id, Key: key})
			}
		}
		if f.Multiple {
			return found, len(found) > 0
		}
		if len(found) == 0 {
			return nil, false
		}
		return found[0], true
	}
	return nil, false
}
