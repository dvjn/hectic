package actions

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/engine"
	"app/models"
)

// FindWorkItems runs a checked query on the project's work items, oldest first.
// viewer stands in for q.me(); without one, q.me() matches nothing.
func FindWorkItems(ctx context.Context, project *models.Project, q engine.Query, viewer *models.User) ([]models.WorkItem, error) {
	b, err := workItemQuery(ctx, project, q, viewer)
	if err != nil {
		return nil, err
	}
	return b.OrderBy("id").Get(ctx)
}

// FindWorkItemsBy is FindWorkItems in the order of opts.Sort, oldest first among
// equals, cut at opts.Limit. Work items without a value sort last either way.
func FindWorkItemsBy(ctx context.Context, project *models.Project, q engine.Query, viewer *models.User, opts engine.FindOptions) ([]models.WorkItem, error) {
	b, err := workItemQuery(ctx, project, q, viewer)
	if err != nil {
		return nil, err
	}
	cfg, err := LoadedConfig(ctx, project)
	if err != nil {
		return nil, err
	}
	for _, key := range opts.Sort {
		desc := strings.HasPrefix(key, "-")
		key = strings.TrimPrefix(key, "-")
		var expr string
		var args []any
		if f := cfg.Project.Field(key); f != nil && f.Kind == engine.Computed {
			expr, args, err = computedSortExpr(ctx, project, q, key, viewer)
		} else {
			expr, args, err = sortExpr(cfg.Project, q, key)
		}
		if err != nil {
			return nil, err
		}
		dir := " asc"
		if desc {
			dir = " desc"
		}
		b = b.OrderByRaw(expr+dir+" nulls last", args...)
	}
	b = b.OrderBy("id")
	if opts.Limit > 0 {
		b = b.Limit(opts.Limit)
	}
	return b.Get(ctx)
}

// Days are the days a calendar shows, From to To, and what puts a work item
// on them: Starts, a date field or a timestamp, and Ends, a date field, at
// least one of them set. Timestamps fall on their day in UTC, as q.today()
// does.
type Days struct {
	Starts string
	Ends   string
	From   date.Date
	To     date.Date
}

// FindWorkItemsOn is FindWorkItems narrowed to the work items on days, in
// order of their first day. A work item spans its start to its end; with one
// of the two it is that day alone, and an end before its start is the start
// alone.
func FindWorkItemsOn(ctx context.Context, project *models.Project, q engine.Query, viewer *models.User, days Days) ([]models.WorkItem, error) {
	b, err := workItemQuery(ctx, project, q, viewer)
	if err != nil {
		return nil, err
	}
	cfg, err := LoadedConfig(ctx, project)
	if err != nil {
		return nil, err
	}
	var start, end column
	if days.Starts != "" {
		if start, err = columnFor(cfg.Project, days.Starts); err != nil {
			return nil, err
		}
	}
	if days.Ends != "" {
		if end, err = columnFor(cfg.Project, days.Ends); err != nil {
			return nil, err
		}
	}
	from, to := days.From.String(), days.To.String()
	var first column
	switch {
	case days.Ends == "" && start.kind == "time":
		first = start
		b = b.WhereRaw(start.expr+" >= ? and "+start.expr+" < ?",
			slices.Concat(start.args, []any{days.From.In(time.UTC)}, start.args, []any{days.To.AddDays(1).In(time.UTC)})...)
	case days.Ends == "":
		first = start
		b = b.WhereRaw(start.expr+" between ? and ?", slices.Concat(start.args, []any{from, to})...)
	case days.Starts == "":
		first = end
		b = b.WhereRaw(end.expr+" between ? and ?", slices.Concat(end.args, []any{from, to})...)
	default:
		first = column{expr: "coalesce(" + start.expr + ", " + end.expr + ")", args: slices.Concat(start.args, end.args)}
		last := "greatest(" + first.expr + ", coalesce(" + end.expr + ", " + start.expr + "))"
		b = b.WhereRaw(first.expr+" <= ? and "+last+" >= ?",
			slices.Concat(first.args, []any{to}, first.args, end.args, start.args, []any{from})...)
	}
	return b.OrderByRaw(first.expr, first.args...).OrderBy("id").Get(ctx)
}

// SearchWorkItems is FindWorkItems narrowed to the work items whose key or title
// contains text, newest first, cut at limit; before, when set, is the id the
// previous page ended at.
func SearchWorkItems(ctx context.Context, project *models.Project, q engine.Query, text string, viewer *models.User, before int64, limit int) ([]models.WorkItem, error) {
	if text = strings.TrimSpace(text); text != "" {
		q = append(slices.Clone(q), engine.Contains(text))
	}
	b, err := workItemQuery(ctx, project, q, viewer)
	if err != nil {
		return nil, err
	}
	if before > 0 {
		b = b.WhereLt("id", before)
	}
	return b.OrderByDesc("id").Limit(limit).Get(ctx)
}

// FirstMatches runs q once and says, for each work item it finds, the index of
// the first of wheres it also matches, or -1 for none: which column of a board
// a work item goes in, in one query for all of them.
func FirstMatches(ctx context.Context, project *models.Project, q engine.Query, wheres []engine.Query, viewer *models.User) (map[int64]int, error) {
	base, args, err := workItemConditions(ctx, project, q, viewer)
	if err != nil {
		return nil, err
	}
	var cases strings.Builder
	var caseArgs []any
	cases.WriteString("case")
	for i, w := range wheres {
		cond, a, err := workItemConditions(ctx, project, w, viewer)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&cases, " when %s then %d", cond, i)
		caseArgs = append(caseArgs, a...)
	}
	cases.WriteString(" else -1 end")
	type row struct {
		ID    int64 `db:"id"`
		First int   `db:"first"`
	}
	rows, err := db.Select[row](ctx, "select id, "+cases.String()+" as first from work_items where "+base, append(caseArgs, args...)...)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]int, len(rows))
	for _, r := range rows {
		out[r.ID] = r.First
	}
	return out, nil
}

// ProjectTags are the tags the project's work items use, in order.
func ProjectTags(ctx context.Context, project *models.Project) ([]string, error) {
	return db.Select[string](ctx, "select distinct jsonb_array_elements_text(tags) as tag from work_items where project_id = ? order by tag", project.ID)
}

// SearchHeldTexts are the texts the project's work items hold in key, `tags` or a
// list field, that contain text, in order, cut at limit.
func SearchHeldTexts(ctx context.Context, project *models.Project, key, text string, limit int) ([]string, error) {
	cfg, err := LoadedConfig(ctx, project)
	if err != nil {
		return nil, err
	}
	col, err := columnFor(cfg.Project, key)
	if err != nil {
		return nil, err
	}
	if !col.multi || col.kind != "text" {
		return nil, fmt.Errorf("%s: doesn't hold a list of texts", key)
	}
	// A field that was of another kind may still hold a value that's no list.
	list := "case when jsonb_typeof(" + col.expr + ") = 'array' then " + col.expr + " end"
	return db.Select[string](ctx, "select distinct held from work_items, jsonb_array_elements_text("+list+") as held"+
		" where project_id = ? and held ilike ? order by held limit ?",
		slices.Concat(col.args, col.args, []any{project.ID, containing(text), limit})...)
}

// keyOrder puts work items in the order of their keys, APP-9 before APP-10.
const keyOrder = "prefix || lpad(number::text, 12, '0')"

// sortExpr is what a sort key orders by: statuses in the order of the workflows
// of q's types, types and select options in the config's, people by name, work
// items by key, everything else by its value.
func sortExpr(p *engine.Project, q engine.Query, key string) (string, []any, error) {
	switch key {
	case "key":
		return keyOrder, nil, nil
	case "status":
		names := []string{}
		for _, w := range p.WorkflowsOf(q) {
			for _, s := range w.Statuses {
				names = append(names, s.Name)
			}
		}
		expr, args := placeAmong(names, "status")
		return expr, args, nil
	case "type":
		names := make([]string, len(p.Types))
		for i, t := range p.Types {
			names[i] = t.Name
		}
		expr, args := placeAmong(names, "type")
		return expr, args, nil
	case "parent":
		return linkedKey("parent_id"), nil, nil
	}
	col, err := columnFor(p, key)
	if err != nil {
		return "", nil, err
	}
	if col.multi {
		return "", nil, fmt.Errorf("%s: lists can't be sorted", key)
	}
	f := p.Field(key)
	if f == nil {
		return col.expr, col.args, nil
	}
	// A field that was of another kind may still hold a value of it, which a cast
	// would fail on.
	const id = "case jsonb_typeof(fields->?) when 'number' then (fields->>?)::bigint end"
	switch f.Kind {
	case engine.Select:
		names := make([]string, len(f.Options))
		for i, o := range f.Options {
			names[i] = o.Name
		}
		expr, args := placeAmong(names, "fields->>?", key)
		return expr, args, nil
	case engine.UserKind:
		return "(select array[name, handle] from users where users.id = " + id + ")", []any{key, key}, nil
	case engine.WorkItemKind:
		return linkedKey(id), []any{key, key}, nil
	}
	return "fields->?", []any{key}, nil
}

// placeAmong is the place of expr among names, null when it's none of them.
func placeAmong(names []string, expr string, args ...any) (string, []any) {
	list, _ := json.Marshal(names)
	return "array_position(array(select jsonb_array_elements_text(?::jsonb)), " + expr + ")", append([]any{string(list)}, args...)
}

// linkedKey is the key, to sort by, of the work item whose id is id. The inner
// query keeps its columns apart from the ones id names.
func linkedKey(id string) string {
	return "(select linked.sorts from (select id as linked_id, " + keyOrder + " as sorts from work_items) linked where linked_id = " + id + ")"
}

// computedSortExpr is what a computed field orders by: its value for each of
// the work items q finds, calculated first. One without a value, or whose
// function fails, has none to sort by.
func computedSortExpr(ctx context.Context, project *models.Project, q engine.Query, name string, viewer *models.User) (string, []any, error) {
	items, err := FindWorkItems(ctx, project, q, viewer)
	if err != nil {
		return "", nil, err
	}
	values, err := ComputedFields(ctx, project, items, viewer, name)
	if err != nil {
		return "", nil, err
	}
	type held struct {
		id int64
		by computedOrder
	}
	var all []held
	for i, item := range items {
		if c := values[i][name]; c.Err == nil {
			if by, ok := orderOf(c.Value); ok {
				all = append(all, held{item.ID, by})
			}
		}
	}
	slices.SortFunc(all, func(a, b held) int { return a.by.compare(b.by) })
	places := make(map[int64]int, len(all))
	place := 0
	for i, h := range all {
		if i > 0 && h.by != all[i-1].by {
			place++
		}
		places[h.id] = place
	}
	list, _ := json.Marshal(places)
	return "(?::jsonb->>id::text)::int", []any{string(list)}, nil
}

// computedOrder is where a computed value goes among others: by its kind, in
// case a function returns several, then by its number or its text.
type computedOrder struct {
	kind   string
	number float64
	text   string
}

func (a computedOrder) compare(b computedOrder) int {
	return cmp.Or(cmp.Compare(a.kind, b.kind), cmp.Compare(a.number, b.number), cmp.Compare(a.text, b.text))
}

func orderOf(v any) (computedOrder, bool) {
	o := computedOrder{kind: fmt.Sprintf("%T", v)}
	switch x := v.(type) {
	case string:
		o.text = strings.ToLower(x)
	case float64:
		o.number = x
	case bool:
		if x {
			o.number = 1
		}
	case date.Date:
		o.text = x.String()
	case time.Time:
		o.number = float64(x.UnixMicro())
	case time.Duration:
		o.number = float64(x)
	default:
		return o, false
	}
	return o, true
}

func CountWorkItems(ctx context.Context, project *models.Project, q engine.Query, viewer *models.User) (int, error) {
	b, err := workItemQuery(ctx, project, q, viewer)
	if err != nil {
		return 0, err
	}
	return b.Count(ctx)
}

func workItemQuery(ctx context.Context, project *models.Project, q engine.Query, viewer *models.User) (*model.Builder[models.WorkItem], error) {
	cfg, err := LoadedConfig(ctx, project)
	if err != nil {
		return nil, err
	}
	b := model.Query[models.WorkItem]().WhereEq("project_id", project.ID)
	resolve := func(key string) (column, error) { return columnFor(cfg.Project, key) }
	for _, c := range q {
		sql, args, err := condition(ctx, project, resolve, c, viewer)
		if err != nil {
			return nil, err
		}
		b = b.WhereRaw(sql, args...)
	}
	return b, nil
}

// workItemConditions is a query on work items as SQL over the work items table, for a
// query nested in another: `{ sprint = { status = "active" } }`.
func workItemConditions(ctx context.Context, project *models.Project, q engine.Query, viewer *models.User) (string, []any, error) {
	cfg, err := LoadedConfig(ctx, project)
	if err != nil {
		return "", nil, err
	}
	resolve := func(key string) (column, error) { return columnFor(cfg.Project, key) }
	parts := []string{"project_id = ?"}
	args := []any{project.ID}
	for _, c := range q {
		sql, a, err := condition(ctx, project, resolve, c, viewer)
		if err != nil {
			return "", nil, err
		}
		parts = append(parts, "("+sql+")")
		args = append(args, a...)
	}
	return strings.Join(parts, " and "), args, nil
}

// A column is how a query key reads in SQL: a scalar compared with =, < and
// so on, or a JSON array matched with @> (tags, lists, multiple fields).
type column struct {
	expr  string
	args  []any
	multi bool
	kind  string // "text", "number", "date", "time", "user", "work_item"
}

func condition(ctx context.Context, project *models.Project, resolve func(string) (column, error), c engine.Cond, viewer *models.User) (string, []any, error) {
	if c.Op == "contains" {
		text, _ := c.Values[0].(string)
		like := containing(text)
		return "(title ilike ? or prefix || '-' || number ilike ?)", []any{like, like}, nil
	}
	col, err := resolve(c.Key)
	if err != nil {
		return "", nil, err
	}
	if c.Op == "where" {
		sql, args, err := workItemConditions(ctx, project, c.Sub, viewer)
		if err != nil {
			return "", nil, fmt.Errorf("%s: %w", c.Key, err)
		}
		sub := "select id from work_items where " + sql
		if col.multi {
			return "exists (select 1 from jsonb_array_elements_text(" + col.expr + ") linked where linked::bigint in (" + sub + "))",
				append(col.args, args...), nil
		}
		return col.expr + " in (" + sub + ")", append(col.args, args...), nil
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

// containing is the ilike pattern of what contains text.
func containing(text string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(text) + "%"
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
	if r, ok := v.(engine.Range); ok {
		var parts []string
		var args []any
		if r.From != nil {
			parts = append(parts, col.expr+" >= ?")
			args = append(append(args, col.args...), r.From)
		}
		if r.To != nil {
			parts = append(parts, col.expr+" <= ?")
			args = append(append(args, col.args...), r.To)
		}
		return strings.Join(parts, " and "), args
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
		return column{expr: "prefix || '-' || number", kind: "text"}, nil
	case "title", "type", "status":
		return column{expr: key, kind: "text"}, nil
	case "tags":
		return column{expr: "tags", multi: true, kind: "text"}, nil
	case "parent":
		return column{expr: "parent_id", kind: "work_item"}, nil
	case "created_at", "updated_at", "status_changed_at":
		return column{expr: key, kind: "time"}, nil
	}

	f := p.Field(key)
	if f == nil {
		return column{}, fmt.Errorf("%s: unknown key", key)
	}
	return fieldColumn(f)
}

func fieldColumn(f *engine.Field) (column, error) {
	key := f.Name
	switch f.Kind {
	case engine.Text, engine.Select:
		return column{expr: "fields->>?", args: []any{key}, kind: "text"}, nil
	case engine.Number:
		return column{expr: "(fields->>?)::double precision", args: []any{key}, kind: "number"}, nil
	case engine.DateKind:
		return column{expr: "(fields->>?)::date", args: []any{key}, kind: "date"}, nil
	case engine.List:
		return column{expr: "fields->?", args: []any{key}, multi: true, kind: "text"}, nil
	case engine.UserKind, engine.WorkItemKind:
		kind := map[engine.FieldKind]string{engine.UserKind: "user", engine.WorkItemKind: "work_item"}[f.Kind]
		if f.Multiple {
			return column{expr: "fields->?", args: []any{key}, multi: true, kind: kind}, nil
		}
		return column{expr: "(fields->>?)::bigint", args: []any{key}, kind: kind}, nil
	}
	return column{}, fmt.Errorf("%s: queries on %s fields aren't available yet", key, f.Kind)
}

// sqlValue turns a checked query value into what SQL compares with: ids for
// users and work items, numbers for work item keys, and resolved q.now() and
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
	case engine.Range:
		for _, end := range []*any{&x.From, &x.To} {
			if *end == nil {
				continue
			}
			var err error
			if *end, err = sqlValue(ctx, project, col, *end, viewer); err != nil {
				return nil, err
			}
		}
		return x, nil
	case engine.User:
		return x.ID, nil
	case engine.WorkItemRef:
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
		case "work_item":
			prefix, number, ok := ParseKey(x)
			if !ok {
				return int64(0), nil
			}
			return idOf(ctx, model.Query[models.WorkItem]().WhereEq("project_id", project.ID).WhereEq("prefix", prefix).WhereEq("number", number))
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

// ParseKey reads a work item key: its prefix and its number.
func ParseKey(key string) (string, int, bool) {
	i := strings.LastIndex(key, "-")
	if i <= 0 {
		return "", 0, false
	}
	n, err := strconv.Atoi(key[i+1:])
	if err != nil || n < 1 {
		return "", 0, false
	}
	return key[:i], n, true
}

// FindWorkItemByKey is the project's work item with this key, or sql.ErrNoRows.
func FindWorkItemByKey(ctx context.Context, project *models.Project, key string) (models.WorkItem, error) {
	prefix, n, ok := ParseKey(key)
	if !ok {
		return models.WorkItem{}, sql.ErrNoRows
	}
	return model.Query[models.WorkItem]().WhereEq("project_id", project.ID).WhereEq("prefix", prefix).WhereEq("number", n).First(ctx)
}

// FindWorkItemsByKey are the project's work items with these keys, by key. A
// key that names none is left out.
func FindWorkItemsByKey(ctx context.Context, project *models.Project, keys []string) (map[string]models.WorkItem, error) {
	var pairs []string
	var args []any
	for _, key := range keys {
		if prefix, n, ok := ParseKey(key); ok {
			pairs = append(pairs, "(?, ?::bigint)")
			args = append(args, prefix, n)
		}
	}
	out := map[string]models.WorkItem{}
	if len(pairs) == 0 {
		return out, nil
	}
	found, err := model.Query[models.WorkItem]().
		WhereEq("project_id", project.ID).
		WhereRaw("(prefix, number) in ("+strings.Join(pairs, ", ")+")", args...).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range found {
		out[t.Key()] = t
	}
	return out, nil
}
