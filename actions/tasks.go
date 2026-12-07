package actions

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/engine"
	"app/models"
)

// Invalid is a change that breaks the project's rules. Problems maps what is
// wrong, such as "title", "parent" or "fields.due", to why.
type Invalid struct {
	Problems map[string]string
}

func (e *Invalid) Error() string {
	keys := slices.Sorted(maps.Keys(e.Problems))
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k + ": " + e.Problems[k]
	}
	return strings.Join(parts, "; ")
}

func invalid(key, message string) *Invalid {
	return &Invalid{Problems: map[string]string{key: message}}
}

// NewTask is what a task is created with. Field values take the forms
// storeField reads.
type NewTask struct {
	Type        string
	Title       string
	Description string
	Tags        []string
	ParentID    *int64
	Fields      map[string]any
}

// TaskEdit changes a task's writable attributes. Nil leaves an attribute as
// it is; an empty Description clears it, and a nil field value clears the
// field.
type TaskEdit struct {
	Title        *string
	Description  *string
	Tags         *[]string
	ParentID     *int64
	RemoveParent bool
	Fields       map[string]any
	Comment      string
}

// Move is a transition to To, through the transition named Via or else the
// first one that allows it, with the values its form asked for.
type Move struct {
	To          string
	Via         string
	Comment     string
	Description *string
	Tags        *[]string
	Fields      map[string]any
}

// CreateTask creates a task in its workflow's initial status. A task that
// breaks the project's rules, or that a before hook refuses, is *Invalid,
// and nothing is saved.
func CreateTask(ctx context.Context, project *models.Project, actor *models.User, in NewTask) (*models.Task, error) {
	cfg, err := LoadedConfig(ctx, project)
	if err != nil {
		return nil, err
	}
	p := cfg.Project
	typ := p.Type(in.Type)
	if typ == nil {
		return nil, invalid("type", fmt.Sprintf("no type named %q", in.Type))
	}

	task := models.Task{
		ProjectID: project.ID,
		Type:      typ.Name,
		Status:    p.Workflow(typ.Workflow).Initial,
		Fields:    db.JSON[map[string]any]{V: map[string]any{}},
	}
	edit := TaskEdit{Title: &in.Title, Description: &in.Description, Tags: &in.Tags, ParentID: in.ParentID, Fields: in.Fields}
	if err := apply(ctx, project, p, &task, edit, true); err != nil {
		return nil, err
	}
	c, err := link(ctx, actor, "a new "+typ.Name)
	if err != nil {
		return nil, err
	}
	r := &hooks{project: project, cfg: cfg, chain: c}
	e := event{name: "task.create", typ: task.Type}

	var row *models.TaskChange
	err = db.Transaction(ctx, func(ctx context.Context) error {
		// The number comes first, so before hooks can name the task from it;
		// a refused task rolls the count back.
		if err := numberTask(ctx, project, &task, typ.Key); err != nil {
			return err
		}
		if err := r.before(ctx, e, &task, engine.Change{}, true); err != nil {
			return err
		}
		if task.Title == "" {
			return invalid("title", "can't be empty")
		}

		now := date.Now(ctx)
		task.StatusChangedAt = now
		if actor != nil {
			task.CreatedBy = &actor.ID
		}
		if err := model.Create(ctx, &task); err != nil {
			return err
		}
		row, err = record(ctx, &task, c, change{kind: models.Created, diff: diff(nil, flat(&task))})
		return err
	})
	if err != nil {
		return nil, err
	}
	r.after(ctx, e, &task, engine.Change{}, row)
	return &task, nil
}

// UpdateTask changes a task's writable attributes and fields in one change.
// A change that changes nothing saves nothing and runs no hooks.
func UpdateTask(ctx context.Context, project *models.Project, actor *models.User, task *models.Task, edit TaskEdit) error {
	cfg, err := LoadedConfig(ctx, project)
	if err != nil {
		return err
	}

	var r *hooks
	var e event
	var c engine.Change
	var row *models.TaskChange
	err = db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := lockTask(ctx, task)
		if err != nil {
			return err
		}
		original := clone(locked)
		before := flat(&locked)
		if err := apply(ctx, project, cfg.Project, &locked, edit, false); err != nil {
			return err
		}
		d := diff(before, flat(&locked))
		if len(d) == 0 {
			*task = locked
			return nil
		}

		ch, err := link(ctx, actor, locked.Key(project)+" updated")
		if err != nil {
			return err
		}
		r = &hooks{project: project, cfg: cfg, chain: ch}
		e = event{name: "task.update", typ: locked.Type, changed: changedNames(d)}
		if c, err = r.changeFor(ctx, e, nil, &original, engine.Change{Comment: edit.Comment}); err != nil {
			return err
		}
		if err := r.before(ctx, e, &locked, c, true); err != nil {
			return err
		}
		if d = diff(before, flat(&locked)); len(d) == 0 {
			*task = locked
			return nil
		}

		if err := model.Save(ctx, &locked); err != nil {
			return err
		}
		*task = locked
		row, err = record(ctx, task, ch, change{kind: models.Updated, diff: d, comment: edit.Comment})
		return err
	})
	if err != nil || row == nil {
		return err
	}
	e.changed = changedNames(row.Diff.V)
	r.after(ctx, e, task, c, row)
	return nil
}

// TransitionTask moves a task to another status. A move to the current
// status is no change.
func TransitionTask(ctx context.Context, project *models.Project, actor *models.User, task *models.Task, move Move) error {
	cfg, err := LoadedConfig(ctx, project)
	if err != nil {
		return err
	}
	p := cfg.Project

	var r *hooks
	var e event
	var c engine.Change
	var row *models.TaskChange
	err = db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := lockTask(ctx, task)
		if err != nil {
			return err
		}
		if move.To == locked.Status {
			*task = locked
			return nil
		}

		wf := p.WorkflowFor(locked.Type)
		t := wf.Match(locked.Status, move.To, move.Via)
		if t == nil {
			if move.Via != "" {
				return invalid("status", fmt.Sprintf("the %q transition doesn't move %s to %s", move.Via, locked.Status, move.To))
			}
			return invalid("status", fmt.Sprintf("no transition moves %s to %s", locked.Status, move.To))
		}

		ch, err := link(ctx, actor, fmt.Sprintf("%s → %s", locked.Key(project), move.To))
		if err != nil {
			return err
		}
		r = &hooks{project: project, cfg: cfg, chain: ch}
		original := clone(locked)
		before := flat(&locked)
		from := locked.Status
		// The move's fields are checked in the status it moves to, and a field
		// that applies only in the old one is cleared.
		locked.Status = move.To
		edit := TaskEdit{Description: move.Description, Tags: move.Tags, Fields: move.Fields}
		if err := apply(ctx, project, p, &locked, edit, false); err != nil {
			return err
		}
		e = event{name: "task.transition", typ: locked.Type, from: from, to: move.To, transition: t.Name}
		if c, err = r.changeFor(ctx, e, t, &original, engine.Change{From: from, To: move.To, Transition: t.Name, Comment: move.Comment}); err != nil {
			return err
		}
		if err := r.before(ctx, e, &locked, c, true); err != nil {
			return err
		}
		if err := requires(t, &locked, move.Comment); err != nil {
			return err
		}
		if err := r.guard(ctx, t, &locked, c); err != nil {
			return err
		}
		for _, f := range p.Fields {
			if !f.Applies(locked.Type, locked.Status) {
				delete(locked.Fields.V, f.Name)
			}
		}
		locked.StatusChangedAt = date.Now(ctx)
		if err := model.Save(ctx, &locked); err != nil {
			return err
		}
		*task = locked

		row, err = record(ctx, task, ch, change{kind: models.Transitioned, diff: diff(before, flat(&locked)), comment: move.Comment, from: from, to: move.To, transition: t.Name})
		return err
	})
	if err != nil || row == nil {
		return err
	}
	r.after(ctx, e, task, c, row)
	return nil
}

// DeleteTask deletes a task with no children. Its history keeps a snapshot.
func DeleteTask(ctx context.Context, project *models.Project, actor *models.User, task *models.Task) error {
	cfg, err := LoadedConfig(ctx, project)
	if err != nil {
		return err
	}

	var r *hooks
	var e event
	var c engine.Change
	var row *models.TaskChange
	var deleted models.Task
	err = db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := lockTask(ctx, task)
		if err != nil {
			return err
		}
		children, err := model.Query[models.Task]().WhereEq("parent_id", locked.ID).Count(ctx)
		if err != nil {
			return err
		}
		if children > 0 {
			return invalid("children", fmt.Sprintf("has %d child tasks: delete or move them first", children))
		}
		if err := notPointedTo(ctx, project, cfg.Project, &locked); err != nil {
			return err
		}

		ch, err := link(ctx, actor, locked.Key(project)+" deleted")
		if err != nil {
			return err
		}
		r = &hooks{project: project, cfg: cfg, chain: ch}
		e = event{name: "task.delete", typ: locked.Type}
		if c, err = r.changeFor(ctx, e, nil, &locked, engine.Change{}); err != nil {
			return err
		}
		if err := r.before(ctx, e, &locked, c, false); err != nil {
			return err
		}

		snapshot := flat(&locked)
		snapshot["key"] = locked.Key(project)
		snapshot["type"] = locked.Type
		snapshot["status"] = locked.Status
		deleted = clone(locked)
		if err := model.Delete(ctx, &locked); err != nil {
			return err
		}
		row, err = record(ctx, &locked, ch, change{kind: models.Deleted, snapshot: snapshot})
		return err
	})
	if err != nil {
		return err
	}
	r.after(ctx, e, &deleted, c, row)
	return nil
}

// notPointedTo refuses deleting a task other tasks point to through a task
// field, as a sprint its stories are planned into: they'd point at nothing.
func notPointedTo(ctx context.Context, project *models.Project, p *engine.Project, task *models.Task) error {
	for _, f := range p.Fields {
		if f.Kind != engine.TaskKind {
			continue
		}
		col, err := fieldColumn(f)
		if err != nil {
			return err
		}
		sql, args := col.equals(task.ID)
		n, err := model.Query[models.Task]().WhereEq("project_id", project.ID).WhereRaw(sql, args...).Count(ctx)
		if err != nil {
			return err
		}
		if n > 0 {
			what := fmt.Sprintf("%d tasks point to it as their %s: move them first", n, strings.ToLower(f.Label))
			if n == 1 {
				what = fmt.Sprintf("1 task points to it as its %s: move it first", strings.ToLower(f.Label))
			}
			return invalid("fields."+f.Name, what)
		}
	}
	return nil
}

func clone(t models.Task) models.Task {
	t.Fields.V = maps.Clone(t.Fields.V)
	t.Tags.V = slices.Clone(t.Tags.V)
	return t
}

// numberTask gives a new task the next number of its project, or of its type's
// own key.
func numberTask(ctx context.Context, project *models.Project, task *models.Task, key string) error {
	locked, err := model.Query[models.Project]().WhereEq("id", project.ID).LockForUpdate().First(ctx)
	if err != nil {
		return err
	}
	if key == project.Key {
		key = ""
	}
	task.Prefix = key
	if key == "" {
		task.Number = locked.NextTaskNumber
		return model.Increment(ctx, &locked, "next_task_number", 1)
	}
	task.Number = max(locked.NextTypeNumbers.V[key], 1)
	_, err = db.Table("projects").WhereEq("id", project.ID).Update(ctx, db.Values{
		"next_type_numbers": db.Raw("jsonb_set(next_type_numbers, array[?], to_jsonb(?::int))", key, task.Number+1),
	})
	return err
}

// apply sets the edited attributes and fields on task and checks the
// result against the project's rules.
func apply(ctx context.Context, project *models.Project, p *engine.Project, task *models.Task, edit TaskEdit, creating bool) error {
	problems := map[string]string{}

	if edit.Title != nil {
		task.Title = strings.TrimSpace(*edit.Title)
		// A new task's title may come from a before hook; CreateTask checks
		// it once they've run.
		if task.Title == "" && !creating {
			problems["title"] = "can't be empty"
		}
	}
	if edit.Description != nil {
		task.Description = nil
		if d := strings.TrimSpace(*edit.Description); d != "" {
			task.Description = edit.Description
		}
	}
	if edit.Tags != nil || task.Tags.V == nil {
		var tags []string
		if edit.Tags != nil {
			tags = *edit.Tags
		}
		task.Tags.V = cleanTags(tags)
	}
	if edit.RemoveParent {
		task.ParentID = nil
	} else if edit.ParentID != nil {
		task.ParentID = edit.ParentID
	}
	if edit.RemoveParent || edit.ParentID != nil || creating {
		if msg, err := checkParent(ctx, project, p, task); err != nil {
			return err
		} else if msg != "" {
			problems["parent"] = msg
		}
	}

	for _, name := range slices.Sorted(maps.Keys(edit.Fields)) {
		key := "fields." + name
		f := p.Field(name)
		switch {
		case f == nil:
			problems[key] = "no field named " + name
			continue
		case f.Kind == engine.Computed:
			problems[key] = "is computed and can't be set"
			continue
		case !f.Applies(task.Type, task.Status):
			if f.Types != nil && !slices.Contains(f.Types, task.Type) {
				problems[key] = "doesn't apply to " + task.Type
			} else {
				problems[key] = "doesn't apply in " + task.Status
			}
			continue
		}
		stored, err := storeField(ctx, project, f, edit.Fields[name])
		if err != nil {
			problems[key] = err.Error()
			continue
		}
		if stored == nil {
			delete(task.Fields.V, name)
		} else {
			task.Fields.V[name] = stored
		}
	}
	for _, f := range p.Fields {
		_, edited := edit.Fields[f.Name]
		if !f.Required || !f.Applies(task.Type, task.Status) || task.Fields.V[f.Name] != nil || problems["fields."+f.Name] != "" {
			continue
		}
		if creating {
			problems["fields."+f.Name] = "is required"
		} else if edited {
			problems["fields."+f.Name] = "is required and can't be cleared"
		}
	}

	if len(problems) > 0 {
		return &Invalid{Problems: problems}
	}
	return nil
}

// checkParent returns why the task's parent isn't allowed, or "".
func checkParent(ctx context.Context, project *models.Project, p *engine.Project, task *models.Task) (string, error) {
	if task.ParentID == nil {
		return "", nil
	}
	parent, err := model.Query[models.Task]().WhereEq("project_id", project.ID).WhereEq("id", *task.ParentID).First(ctx)
	if err != nil {
		return "no such task in this project", nil
	}
	if pt := p.Type(parent.Type); pt == nil || !slices.Contains(pt.Children, task.Type) {
		return fmt.Sprintf("a %s can't hold a %s", parent.Type, task.Type), nil
	}
	for at := &parent; task.ID != 0; {
		if at.ID == task.ID {
			return "a task can't be under itself", nil
		}
		if at.ParentID == nil {
			break
		}
		up, err := model.Find[models.Task](ctx, *at.ParentID)
		if err != nil {
			return "", err
		}
		at = &up
	}
	return "", nil
}

// requires checks what the transition needs once the move is made.
func requires(t *engine.Transition, task *models.Task, comment string) error {
	problems := map[string]string{}
	for _, name := range t.Requires {
		var missing bool
		key := name
		switch name {
		case "comment":
			missing = strings.TrimSpace(comment) == ""
		case "description":
			missing = task.Description == nil
		case "tags":
			missing = len(task.Tags.V) == 0
		default:
			key = "fields." + name
			missing = task.Fields.V[name] == nil
		}
		if missing {
			problems[key] = "is required for this move"
		}
	}
	if len(problems) > 0 {
		return &Invalid{Problems: problems}
	}
	return nil
}

func cleanTags(tags []string) []string {
	out := []string{}
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t != "" && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

func lockTask(ctx context.Context, task *models.Task) (models.Task, error) {
	return model.Query[models.Task]().WhereEq("id", task.ID).LockForUpdate().First(ctx)
}

// flat is a task's writable values as history records them, in stored form.
func flat(t *models.Task) map[string]any {
	m := map[string]any{"title": t.Title, "tags": t.Tags.V}
	if t.Description != nil {
		m["description"] = *t.Description
	}
	if t.ParentID != nil {
		m["parent"] = *t.ParentID
	}
	for name, v := range t.Fields.V {
		m["fields."+name] = v
	}
	return normalized(m)
}

// normalized round-trips values through JSON, so values read back from the
// database compare equal to the ones just set.
func normalized(m map[string]any) map[string]any {
	b, _ := json.Marshal(m)
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	return out
}

func diff(before, after map[string]any) map[string]models.Diff {
	out := map[string]models.Diff{}
	for k, v := range after {
		if old, ok := before[k]; !ok || !reflect.DeepEqual(old, v) {
			if isEmpty(v) && !ok {
				continue
			}
			out[k] = models.Diff{Old: before[k], New: v}
		}
	}
	for k, old := range before {
		if _, ok := after[k]; !ok {
			out[k] = models.Diff{Old: old, New: nil}
		}
	}
	return out
}

func isEmpty(v any) bool {
	list, ok := v.([]any)
	return ok && len(list) == 0
}

type change struct {
	kind       models.ChangeKind
	diff       map[string]models.Diff
	snapshot   map[string]any
	comment    string
	from, to   string
	transition string
}

func record(ctx context.Context, task *models.Task, ch *chain, c change) (*models.TaskChange, error) {
	row := models.TaskChange{
		ProjectID: task.ProjectID,
		TaskID:    task.ID,
		ChainID:   ch.id,
		Depth:     ch.depth,
		Kind:      c.kind,
		Diff:      db.JSON[map[string]models.Diff]{V: c.diff},
		Source:    db.JSON[models.ChangeSource]{V: ch.source},
		CreatedAt: date.Now(ctx),
	}
	if row.Diff.V == nil {
		row.Diff.V = map[string]models.Diff{}
	}
	if c.snapshot != nil {
		row.Snapshot = &db.JSON[map[string]any]{V: c.snapshot}
	}
	if c.comment != "" {
		row.Comment = &c.comment
	}
	if c.from != "" {
		row.FromStatus, row.ToStatus = &c.from, &c.to
	}
	if c.transition != "" {
		row.Transition = &c.transition
	}
	if ch.actor != nil {
		row.ActorID = &ch.actor.ID
	}
	return &row, model.Create(ctx, &row)
}
