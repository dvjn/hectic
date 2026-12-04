package actions

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/engine"
	"app/models"
)

// storeField turns an input value for f into its stored form, or nil for no
// value. Inputs are what a form or code sends: a string, a number, a date
// (date.Date or "YYYY-MM-DD"), a list of strings, and user or task ids
// (int64, or a list for a multiple field).
func storeField(ctx context.Context, project *models.Project, f *engine.Field, v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	switch f.Kind {
	case engine.Text:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("must be text")
		}
		if strings.TrimSpace(s) == "" {
			return nil, nil
		}
		return s, nil

	case engine.Number:
		n, ok := number(v)
		if !ok {
			return nil, fmt.Errorf("must be a number")
		}
		if f.Integer && n != math.Trunc(n) {
			return nil, fmt.Errorf("must be a whole number")
		}
		if f.Min != nil && n < *f.Min {
			return nil, fmt.Errorf("must be at least %v", *f.Min)
		}
		if f.Max != nil && n > *f.Max {
			return nil, fmt.Errorf("must be at most %v", *f.Max)
		}
		return n, nil

	case engine.Select:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("must be an option")
		}
		if !slices.ContainsFunc(f.Options, func(o engine.Option) bool { return o.Name == s }) {
			return nil, fmt.Errorf("has no option %q", s)
		}
		return s, nil

	case engine.DateKind:
		switch d := v.(type) {
		case date.Date:
			return d.String(), nil
		case string:
			parsed, err := date.Parse(d)
			if err != nil {
				return nil, fmt.Errorf("must be a date such as 2026-12-31")
			}
			return parsed.String(), nil
		}
		return nil, fmt.Errorf("must be a date")

	case engine.List:
		items, ok := stringList(v)
		if !ok {
			return nil, fmt.Errorf("must be a list of text")
		}
		items = slices.DeleteFunc(items, func(s string) bool { return strings.TrimSpace(s) == "" })
		if f.Min != nil && float64(len(items)) < *f.Min {
			return nil, fmt.Errorf("needs at least %v items", *f.Min)
		}
		if f.Max != nil && float64(len(items)) > *f.Max {
			return nil, fmt.Errorf("holds at most %v items", *f.Max)
		}
		if len(items) == 0 {
			return nil, nil
		}
		return items, nil

	case engine.UserKind, engine.TaskKind:
		ids, ok := ids(v, f.Multiple)
		if !ok {
			if f.Multiple {
				return nil, fmt.Errorf("must be a list of ids")
			}
			return nil, fmt.Errorf("must be an id")
		}
		if len(ids) == 0 {
			return nil, nil
		}
		var err error
		if f.Kind == engine.UserKind {
			err = checkMembers(ctx, project, ids)
		} else {
			err = checkTasks(ctx, project, ids, f.To)
		}
		if err != nil {
			return nil, err
		}
		if f.Multiple {
			return ids, nil
		}
		return ids[0], nil

	case engine.Cycle:
		return nil, fmt.Errorf("can't be set until cycles are available")
	}
	return nil, fmt.Errorf("is computed and can't be set")
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, !math.IsNaN(n) && !math.IsInf(n, 0)
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	}
	return 0, false
}

func stringList(v any) ([]string, bool) {
	switch x := v.(type) {
	case []string:
		return slices.Clone(x), true
	case []any:
		out := make([]string, 0, len(x))
		for _, item := range x {
			s, ok := item.(string)
			if !ok {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	}
	return nil, false
}

// ids reads one id, or a list of them for a multiple field, without
// repeats.
func ids(v any, multiple bool) ([]int64, bool) {
	one := func(x any) (int64, bool) {
		switch n := x.(type) {
		case int64:
			return n, true
		case int:
			return int64(n), true
		case float64:
			return int64(n), n == math.Trunc(n)
		}
		return 0, false
	}
	if !multiple {
		id, ok := one(v)
		return []int64{id}, ok
	}
	var list []any
	switch x := v.(type) {
	case []int64:
		for _, id := range x {
			list = append(list, id)
		}
	case []any:
		list = x
	default:
		return nil, false
	}
	var out []int64
	for _, x := range list {
		id, ok := one(x)
		if !ok {
			return nil, false
		}
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out, true
}

func checkMembers(ctx context.Context, project *models.Project, ids []int64) error {
	n, err := model.Query[models.User]().
		WhereIn("id", ids).
		WhereRaw("exists (select 1 from user_workspace w where w.user_id = users.id and w.workspace_id = ?)", project.WorkspaceID).
		Count(ctx)
	if err != nil {
		return err
	}
	if int(n) != len(ids) {
		return fmt.Errorf("must be people in this workspace")
	}
	return nil
}

func checkTasks(ctx context.Context, project *models.Project, ids []int64, to []string) error {
	q := model.Query[models.Task]().WhereEq("project_id", project.ID).WhereIn("id", ids)
	if to != nil {
		q = q.WhereIn("type", to)
	}
	n, err := q.Count(ctx)
	if err != nil {
		return err
	}
	if int(n) != len(ids) {
		if to != nil {
			return fmt.Errorf("must be tasks of type %s in this project", strings.Join(to, ", "))
		}
		return fmt.Errorf("must be tasks in this project")
	}
	return nil
}

// storedIDs reads the user or task ids a stored field holds.
func storedIDs(v any) []int64 {
	switch x := v.(type) {
	case float64:
		return []int64{int64(x)}
	case int64:
		return []int64{x}
	case []any:
		out := make([]int64, 0, len(x))
		for _, item := range x {
			out = append(out, storedIDs(item)...)
		}
		return out
	case []int64:
		return x
	}
	return nil
}
