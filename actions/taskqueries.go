package actions

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/engine"
	"app/models"
)

// FindTasks runs a checked query on the project's tasks, oldest first.
// viewer stands in for q.me(); without one, q.me() matches nothing.
func FindTasks(ctx context.Context, project *models.Project, q engine.Query, viewer *models.User) ([]models.Task, error) {
	b, err := taskQuery(ctx, project, q, viewer)
	if err != nil {
		return nil, err
	}
	return b.OrderBy("id").Get(ctx)
}

func CountTasks(ctx context.Context, project *models.Project, q engine.Query, viewer *models.User) (int, error) {
	b, err := taskQuery(ctx, project, q, viewer)
	if err != nil {
		return 0, err
	}
	return b.Count(ctx)
}

func taskQuery(ctx context.Context, project *models.Project, q engine.Query, viewer *models.User) (*model.Builder[models.Task], error) {
	cfg, err := LoadedConfig(ctx, project)
	if err != nil {
		return nil, err
	}
	b := model.Query[models.Task]().WhereEq("project_id", project.ID)
	for _, c := range q {
		sql, args, err := condition(ctx, project, cfg.Project, c, viewer)
		if err != nil {
			return nil, err
		}
		b = b.WhereRaw(sql, args...)
	}
	return b, nil
}

// A column is how a query key reads in SQL: a scalar compared with =, < and
// so on, or a JSON array matched with @> (tags, lists, multiple fields).
type column struct {
	expr  string
	args  []any
	multi bool
	kind  string // "text", "number", "date", "time", "id", "number_key"
}

func condition(ctx context.Context, project *models.Project, p *engine.Project, c engine.Cond, viewer *models.User) (string, []any, error) {
	col, err := columnFor(p, c.Key)
	if err != nil {
		return "", nil, err
	}
	if c.Op == "where" {
		return "", nil, fmt.Errorf("%s: queries on cycles aren't available yet", c.Key)
	}

	values := make([]any, len(c.Values))
	for i, v := range c.Values {
		values[i], err = sqlValue(ctx, project, col, v, viewer)
		if err != nil {
			return "", nil, fmt.Errorf("%s: %w", c.Key, err)
		}
	}

	switch c.Op {
	case "in":
		var parts []string
		var args []any
		for _, v := range values {
			sql, a := col.equals(v)
			parts = append(parts, sql)
			args = append(args, a...)
		}
		return strings.Join(parts, " or "), args, nil
	case "ne":
		sql, a := col.equals(values[0])
		return "not coalesce((" + sql + "), false)", a, nil
	case "lt", "lte", "gt", "gte":
		op := map[string]string{"lt": "<", "lte": "<=", "gt": ">", "gte": ">="}[c.Op]
		return col.expr + " " + op + " ?", append(col.args, values[0]), nil
	}
	return "", nil, fmt.Errorf("%s: unknown operator %s", c.Key, c.Op)
}

// noValue stands for q.none once a query value is turned into SQL.
type noValue struct{}

func (col column) equals(v any) (string, []any) {
	if _, ok := v.(noValue); ok {
		if col.multi {
			return "coalesce(jsonb_array_length(" + col.expr + "), 0) = 0", col.args
		}
		return col.expr + " is null", col.args
	}
	if col.multi {
		list, _ := json.Marshal([]any{v})
		return col.expr + " @> ?::jsonb", append(col.args, string(list))
	}
	return col.expr + " = ?", append(col.args, v)
}

func columnFor(p *engine.Project, key string) (column, error) {
	switch key {
	case "key":
		return column{expr: "number", kind: "number_key"}, nil
	case "title", "type", "status":
		return column{expr: key, kind: "text"}, nil
	case "tags":
		return column{expr: "tags", multi: true, kind: "text"}, nil
	case "parent":
		return column{expr: "parent_id", kind: "task"}, nil
	case "created_at", "updated_at", "status_changed_at":
		return column{expr: key, kind: "time"}, nil
	}

	f := p.Field(key)
	if f == nil {
		return column{}, fmt.Errorf("%s: unknown key", key)
	}
	switch f.Kind {
	case engine.Text, engine.Select:
		return column{expr: "fields->>?", args: []any{key}, kind: "text"}, nil
	case engine.Number:
		return column{expr: "(fields->>?)::double precision", args: []any{key}, kind: "number"}, nil
	case engine.DateKind:
		return column{expr: "(fields->>?)::date", args: []any{key}, kind: "date"}, nil
	case engine.List:
		return column{expr: "fields->?", args: []any{key}, multi: true, kind: "text"}, nil
	case engine.UserKind, engine.TaskKind:
		kind := map[engine.FieldKind]string{engine.UserKind: "user", engine.TaskKind: "task"}[f.Kind]
		if f.Multiple {
			return column{expr: "fields->?", args: []any{key}, multi: true, kind: kind}, nil
		}
		return column{expr: "(fields->>?)::bigint", args: []any{key}, kind: kind}, nil
	}
	return column{}, fmt.Errorf("%s: queries on %s fields aren't available yet", key, f.Kind)
}

// sqlValue turns a checked query value into what SQL compares with: ids for
// users and tasks, numbers for task keys, and resolved q.now() and
// q.today(). A handle or key that names nothing becomes an id no row has.
func sqlValue(ctx context.Context, project *models.Project, col column, v any, viewer *models.User) (any, error) {
	switch x := v.(type) {
	case engine.None:
		return noValue{}, nil
	case engine.Me:
		if viewer == nil {
			return int64(0), nil
		}
		return viewer.ID, nil
	case engine.Relative:
		return sqlValue(ctx, project, col, x.At(date.Now(ctx)), viewer)
	case engine.User:
		return x.ID, nil
	case engine.TaskRef:
		return x.ID, nil
	case date.Date:
		return x.String(), nil
	case time.Time:
		return x, nil
	case float64:
		return x, nil
	case string:
		switch col.kind {
		case "user":
			return idOf(ctx, model.Query[models.User]().WhereEq("handle", x))
		case "task":
			number, ok := keyNumber(project, x)
			if !ok {
				return int64(0), nil
			}
			return idOf(ctx, model.Query[models.Task]().WhereEq("project_id", project.ID).WhereEq("number", number))
		case "number_key":
			number, ok := keyNumber(project, x)
			if !ok {
				return int64(0), nil
			}
			return int64(number), nil
		}
		return x, nil
	}
	return nil, fmt.Errorf("can't compare with %T", v)
}

func idOf[T any](ctx context.Context, q *model.Builder[T]) (any, error) {
	ids, err := q.Pluck[int64](ctx, "id")
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return int64(0), nil
	}
	return ids[0], nil
}

// keyNumber reads the number from one of the project's task keys.
func keyNumber(project *models.Project, key string) (int, bool) {
	rest, ok := strings.CutPrefix(key, project.Key+"-")
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	return n, err == nil && n > 0
}
