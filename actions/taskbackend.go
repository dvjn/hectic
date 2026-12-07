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

// Computed is a computed field's value for one task, or the error its
// function raised.
type Computed struct {
	Value any
	Err   error
}

// ComputedFields runs the computed fields that apply to the task's type,
// each on every read. viewer is whoever is reading, for q.me() in queries.
func ComputedFields(ctx context.Context, project *models.Project, task *models.Task, viewer *models.User) (map[string]Computed, error) {
	cfg, err := LoadedConfig(ctx, project)
	if err != nil {
		return nil, err
	}
	workers, err := Workers(ctx, project)
	if err != nil {
		return nil, err
	}
	values, err := taskValues(ctx, project, cfg, []models.Task{*task})
	if err != nil {
		return nil, err
	}

	out := map[string]Computed{}
	for _, f := range cfg.Project.Fields {
		if f.Kind != engine.Computed || !f.Applies(task.Type, task.Status) {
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
		case "tasks.find":
			q, _ := args[0].(engine.Query)
			var opts engine.FindOptions
			if len(args) > 1 {
				opts, _ = args[1].(engine.FindOptions)
			}
			tasks, err := FindTasksBy(ctx, project, q, viewer, opts)
			if err != nil {
				return nil, err
			}
			return projectTaskValues(ctx, project, tasks)
		case "tasks.count":
			q, _ := args[0].(engine.Query)
			return CountTasks(ctx, project, q, viewer)
		case "tasks.get":
			id, _ := args[0].(float64)
			task, err := model.Query[models.Task]().WhereEq("project_id", project.ID).WhereEq("id", int64(id)).First(ctx)
			if errors.Is(err, sql.ErrNoRows) {
				return nil, nil
			}
			if err != nil {
				return nil, err
			}
			values, err := projectTaskValues(ctx, project, []models.Task{task})
			if err != nil {
				return nil, err
			}
			return values[0], nil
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
		case "task.transition", "task.update", "tasks.create":
			return nil, fmt.Errorf("%s can't be called here: only after hooks, scheduled jobs and commands make changes", writeNames[name])
		}
		return clock(name, args)
	}
}

var writeNames = map[string]string{
	"task.transition": "task:transition", "task.update": "task:update", "tasks.create": "tasks.create",
}

// writer serves the calls that change tasks, for an after hook. Each is a
// full change in the hook's chain.
func (r *hooks) writer(ctx context.Context, read engine.Backend) engine.Backend {
	if up, ok := ctx.Value(chainKey{}).(*chain); ok {
		nested := *up
		nested.nested = true
		ctx = context.WithValue(ctx, chainKey{}, &nested)
	}
	actor := r.chain.actor
	load := func(arg any) (*models.Task, error) {
		id, _ := arg.(float64)
		task, err := model.Query[models.Task]().WhereEq("project_id", r.project.ID).WhereEq("id", int64(id)).First(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("the task no longer exists")
		}
		return &task, err
	}
	result := func(task *models.Task) (any, error) {
		values, err := taskValues(ctx, r.project, r.cfg, []models.Task{*task})
		if err != nil {
			return nil, err
		}
		return values[0], nil
	}
	return func(name string, args []any) (any, error) {
		switch name {
		case "task.transition":
			task, err := load(arg(args, 0))
			if err != nil {
				return nil, err
			}
			to, _ := arg(args, 1).(string)
			opts, _ := arg(args, 2).(map[string]any)
			via, _ := opts["via"].(string)
			comment, _ := opts["comment"].(string)
			if err := TransitionTask(ctx, r.project, actor, task, Move{To: to, Via: via, Comment: comment, Fields: inputFields(opts["fields"])}); err != nil {
				return nil, plain(err)
			}
			return result(task)
		case "task.update":
			task, err := load(arg(args, 0))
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
			if err := UpdateTask(ctx, r.project, actor, task, edit); err != nil {
				return nil, plain(err)
			}
			return result(task)
		case "tasks.create":
			attrs, _ := arg(args, 0).(map[string]any)
			typ, _ := attrs["type"].(string)
			delete(attrs, "type")
			edit, err := editFromAttrs(attrs)
			if err != nil {
				return nil, err
			}
			in := NewTask{Type: typ, ParentID: edit.ParentID, Fields: edit.Fields}
			if edit.Title != nil {
				in.Title = *edit.Title
			}
			if edit.Description != nil {
				in.Description = *edit.Description
			}
			if edit.Tags != nil {
				in.Tags = *edit.Tags
			}
			task, err := CreateTask(ctx, r.project, actor, in)
			if err != nil {
				return nil, plain(err)
			}
			return result(task)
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

// editFromAttrs reads the attributes task:update and tasks.create take.
func editFromAttrs(attrs map[string]any) (TaskEdit, error) {
	var edit TaskEdit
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
			case engine.TaskRef:
				edit.ParentID = &p.ID
			case engine.None:
				edit.RemoveParent = true
			default:
				return edit, errors.New("parent must be a task or q.none")
			}
		case "fields":
			edit.Fields = inputFields(v)
		default:
			return edit, fmt.Errorf("%s can't be set: the writable attributes are title, description, tags, parent and fields", k)
		}
	}
	return edit, nil
}

func projectTaskValues(ctx context.Context, project *models.Project, tasks []models.Task) ([]engine.Task, error) {
	cfg, err := LoadedConfig(ctx, project)
	if err != nil {
		return nil, err
	}
	return taskValues(ctx, project, cfg, tasks)
}

// taskValues turns stored tasks into what the project's functions see:
// users with their handles and names, tasks referred to by key, dates as
// dates.
func taskValues(ctx context.Context, project *models.Project, cfg *engine.ProjectConfig, tasks []models.Task) ([]engine.Task, error) {
	var userIDs, taskIDs []int64
	for _, t := range tasks {
		if t.ParentID != nil {
			taskIDs = append(taskIDs, *t.ParentID)
		}
		for name, v := range t.Fields.V {
			f := cfg.Project.Field(name)
			if f == nil {
				continue
			}
			switch f.Kind {
			case engine.UserKind:
				userIDs = append(userIDs, storedIDs(v)...)
			case engine.TaskKind:
				taskIDs = append(taskIDs, storedIDs(v)...)
			}
		}
	}

	r, err := loadRefs(ctx, project, userIDs, taskIDs)
	if err != nil {
		return nil, err
	}

	out := make([]engine.Task, len(tasks))
	for i, t := range tasks {
		v := engine.Task{
			ID:              t.ID,
			Key:             t.Key(project),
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
			v.Parent = &engine.TaskRef{ID: *t.ParentID, Key: r.keys[*t.ParentID]}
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

// refs are what stored ids stand for: users, and tasks by key.
type refs struct {
	users map[int64]engine.User
	keys  map[int64]string
}

func loadRefs(ctx context.Context, project *models.Project, userIDs, taskIDs []int64) (refs, error) {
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
	if len(taskIDs) > 0 {
		found, err := model.Query[models.Task]().WhereIn("id", taskIDs).Get(ctx)
		if err != nil {
			return r, err
		}
		for _, t := range found {
			r.keys[t.ID] = t.Key(project)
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
		items, ok := stringList(stored)
		return items, ok
	case engine.UserKind, engine.TaskKind:
		var found []any
		for _, id := range storedIDs(stored) {
			if f.Kind == engine.UserKind {
				if u, ok := r.users[id]; ok {
					found = append(found, u)
				}
			} else if key, ok := r.keys[id]; ok {
				found = append(found, engine.TaskRef{ID: id, Key: key})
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
