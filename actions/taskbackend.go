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
		if f.Kind != engine.Computed || !appliesTo(f, task.Type) {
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
			tasks, err := FindTasks(ctx, project, q, viewer)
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
		}
		return clock(name, args)
	}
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

	users := map[int64]engine.User{}
	if len(userIDs) > 0 {
		found, err := model.Query[models.User]().WhereIn("id", userIDs).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, u := range found {
			users[u.ID] = engine.User{ID: u.ID, Handle: u.Handle, Name: u.Name}
		}
	}
	keys := map[int64]string{}
	if len(taskIDs) > 0 {
		found, err := model.Query[models.Task]().WhereIn("id", taskIDs).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, t := range found {
			keys[t.ID] = t.Key(project)
		}
	}

	out := make([]engine.Task, len(tasks))
	for i, t := range tasks {
		v := engine.Task{
			ID:              t.ID,
			Key:             t.Key(project),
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
			v.Parent = &engine.TaskRef{ID: *t.ParentID, Key: keys[*t.ParentID]}
		}
		for name, stored := range t.Fields.V {
			f := cfg.Project.Field(name)
			if f == nil {
				continue
			}
			if value, ok := fieldValue(f, stored, users, keys); ok {
				v.Fields[name] = value
			}
		}
		out[i] = v
	}
	return out, nil
}

func fieldValue(f *engine.Field, stored any, users map[int64]engine.User, keys map[int64]string) (any, bool) {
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
		var refs []any
		for _, id := range storedIDs(stored) {
			if f.Kind == engine.UserKind {
				if u, ok := users[id]; ok {
					refs = append(refs, u)
				}
			} else if key, ok := keys[id]; ok {
				refs = append(refs, engine.TaskRef{ID: id, Key: key})
			}
		}
		if f.Multiple {
			return refs, len(refs) > 0
		}
		if len(refs) == 0 {
			return nil, false
		}
		return refs[0], true
	}
	return nil, false
}

func appliesTo(f *engine.Field, typ string) bool {
	if f.Types == nil {
		return true
	}
	for _, t := range f.Types {
		if t == typ {
			return true
		}
	}
	return false
}
