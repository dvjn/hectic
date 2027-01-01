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
	// On is the key of the work item refused, when it isn't the one being changed.
	On string
}

// said is each problem as a sentence that stands away from its field: "APP-3:
// Sprint is required and can't be cleared".
func (e *Invalid) said(p *engine.Project) []string {
	var out []string
	for _, k := range slices.Sorted(maps.Keys(e.Problems)) {
		msg := e.Problems[k]
		if f := p.Field(strings.TrimPrefix(k, "fields.")); f != nil {
			msg = f.Label + " " + msg
		}
		if e.On != "" {
			msg = e.On + ": " + msg
		}
		out = append(out, msg)
	}
	return out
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

// NewWorkItem is what a work item is created with. Field values take the forms
// storeField reads.
type NewWorkItem struct {
	Type        string
	Title       string
	Description string
	Tags        []string
	ParentID    *int64
	Fields      map[string]any
}

// WorkItemEdit changes a work item's writable attributes. Nil leaves an attribute as
// it is; an empty Description clears it, and a nil field value clears the
// field.
type WorkItemEdit struct {
	Title        *string
	Description  *string
	Tags         *[]string
	ParentID     *int64
	RemoveParent bool
	Fields       map[string]any
	// Work items to add to and take out of work item fields, whatever else they
	// hold by then. A field that holds one takes the one added in its place.
	Add, Remove map[string][]int64
	Comment     string
}

// Move is a transition to To, through the transition named Via or else the
// first one that allows it, with the values its form asked for.
type Move struct {
	To           string
	Via          string
	Comment      string
	Description  *string
	Tags         *[]string
	ParentID     *int64
	RemoveParent bool
	Fields       map[string]any
}

// CreateWorkItem creates a work item in its workflow's initial status. A work item that
// breaks the project's rules, or that a before hook refuses, is *Invalid,
// and nothing is saved.
func CreateWorkItem(ctx context.Context, project *models.Project, actor *models.User, in NewWorkItem) (*models.WorkItem, error) {
	cfg, err := LoadedConfig(ctx, project)
	if err != nil {
		return nil, err
	}
	p := cfg.Project
	typ := p.Type(in.Type)
	if typ == nil {
		return nil, invalid("type", fmt.Sprintf("no type named %q", in.Type))
	}

	item := models.WorkItem{
		ProjectID: project.ID,
		Type:      typ.Name,
		Status:    p.Workflow(typ.Workflow).Initial,
		Fields:    db.JSON[map[string]any]{V: map[string]any{}},
	}
	edit := WorkItemEdit{Title: &in.Title, Description: &in.Description, Tags: &in.Tags, ParentID: in.ParentID, Fields: in.Fields}
	if err := apply(ctx, project, p, &item, edit, true); err != nil {
		return nil, err
	}
	c, err := link(ctx, actor, "a new "+typ.Name)
	if err != nil {
		return nil, err
	}
	r := &hooks{project: project, cfg: cfg, chain: c}
	e := event{name: "work_item.create", typ: item.Type}

	var row *models.WorkItemChange
	var others []mirrored
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if editsPair(p, edit, false) {
			if err := lockPairs(ctx, project); err != nil {
				return err
			}
		}
		// The number comes first, so before hooks can name the work item from it;
		// a refused work item rolls the count back.
		if err := numberWorkItem(ctx, project, &item, p.KeyFor(typ)); err != nil {
			return err
		}
		if err := r.before(ctx, e, &item, engine.Change{}, true); err != nil {
			return err
		}
		if item.Title == "" {
			return invalid("title", "can't be empty")
		}

		now := date.Now(ctx)
		item.StatusChangedAt = now
		if actor != nil {
			item.CreatedBy = &actor.ID
		}
		if err := model.Create(ctx, &item); err != nil {
			return err
		}
		if row, err = record(ctx, &item, c, change{kind: models.Created, diff: diff(nil, flat(&item))}); err != nil {
			return err
		}
		others, err = r.mirror(ctx, &item, row.Diff.V)
		return err
	})
	if err != nil {
		return nil, err
	}
	r.after(ctx, e, &item, engine.Change{}, row)
	r.afterMirrored(ctx, others)
	return &item, nil
}

// UpdateWorkItem changes a work item's writable attributes and fields in one change.
// A change that changes nothing saves nothing and runs no hooks.
func UpdateWorkItem(ctx context.Context, project *models.Project, actor *models.User, item *models.WorkItem, edit WorkItemEdit) error {
	cfg, err := LoadedConfig(ctx, project)
	if err != nil {
		return err
	}

	var r *hooks
	var e event
	var c engine.Change
	var row *models.WorkItemChange
	var others []mirrored
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if editsPair(cfg.Project, edit, false) {
			if err := lockPairs(ctx, project); err != nil {
				return err
			}
		}
		locked, err := lockWorkItem(ctx, item)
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
			*item = locked
			return nil
		}

		ch, err := link(ctx, actor, locked.Key()+" updated")
		if err != nil {
			return err
		}
		r = &hooks{project: project, cfg: cfg, chain: ch}
		e = event{name: "work_item.update", typ: locked.Type, changed: changedNames(d)}
		if c, err = r.changeFor(ctx, e, nil, &original, engine.Change{Comment: edit.Comment}); err != nil {
			return err
		}
		if err := r.before(ctx, e, &locked, c, true); err != nil {
			return err
		}
		if d = diff(before, flat(&locked)); len(d) == 0 {
			*item = locked
			return nil
		}

		if err := model.Save(ctx, &locked); err != nil {
			return err
		}
		*item = locked
		if row, err = record(ctx, item, ch, change{kind: models.Updated, diff: d, comment: edit.Comment}); err != nil {
			return err
		}
		others, err = r.mirror(ctx, item, d)
		return err
	})
	if err != nil || row == nil {
		return err
	}
	e.changed = changedNames(row.Diff.V)
	r.after(ctx, e, item, c, row)
	r.afterMirrored(ctx, others)
	return nil
}

// TransitionWorkItem moves a work item to another status. A move to the current
// status is no change.
func TransitionWorkItem(ctx context.Context, project *models.Project, actor *models.User, item *models.WorkItem, move Move) error {
	cfg, err := LoadedConfig(ctx, project)
	if err != nil {
		return err
	}
	p := cfg.Project

	var r *hooks
	var e event
	var c engine.Change
	var row *models.WorkItemChange
	var others []mirrored
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if editsPair(p, WorkItemEdit{Fields: move.Fields}, true) {
			if err := lockPairs(ctx, project); err != nil {
				return err
			}
		}
		locked, err := lockWorkItem(ctx, item)
		if err != nil {
			return err
		}
		if move.To == locked.Status {
			*item = locked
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

		ch, err := link(ctx, actor, fmt.Sprintf("%s → %s", locked.Key(), move.To))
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
		edit := WorkItemEdit{
			Description: move.Description, Tags: move.Tags,
			ParentID: move.ParentID, RemoveParent: move.RemoveParent, Fields: move.Fields,
		}
		if err := apply(ctx, project, p, &locked, edit, false); err != nil {
			return err
		}
		e = event{name: "work_item.transition", typ: locked.Type, from: from, to: move.To, transition: t.Name}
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
		*item = locked

		row, err = record(ctx, item, ch, change{kind: models.Transitioned, diff: diff(before, flat(&locked)), comment: move.Comment, from: from, to: move.To, transition: t.Name})
		if err != nil {
			return err
		}
		others, err = r.mirror(ctx, item, row.Diff.V)
		return err
	})
	if err != nil || row == nil {
		return err
	}
	r.after(ctx, e, item, c, row)
	r.afterMirrored(ctx, others)
	return nil
}

// DeleteWorkItem deletes a work item with no children. Its history keeps a snapshot.
func DeleteWorkItem(ctx context.Context, project *models.Project, actor *models.User, item *models.WorkItem) error {
	cfg, err := LoadedConfig(ctx, project)
	if err != nil {
		return err
	}

	var r *hooks
	var e event
	var c engine.Change
	var row *models.WorkItemChange
	var deleted models.WorkItem
	var others []mirrored
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if len(paired(cfg.Project)) > 0 {
			if err := lockPairs(ctx, project); err != nil {
				return err
			}
		}
		locked, err := lockWorkItem(ctx, item)
		if err != nil {
			return err
		}
		children, err := model.Query[models.WorkItem]().WhereEq("parent_id", locked.ID).Count(ctx)
		if err != nil {
			return err
		}
		if children > 0 {
			return invalid("children", fmt.Sprintf("has %d child work items: delete or move them first", children))
		}
		if err := notPointedTo(ctx, project, cfg.Project, &locked); err != nil {
			return err
		}

		ch, err := link(ctx, actor, locked.Key()+" deleted")
		if err != nil {
			return err
		}
		r = &hooks{project: project, cfg: cfg, chain: ch}
		e = event{name: "work_item.delete", typ: locked.Type}
		if c, err = r.changeFor(ctx, e, nil, &locked, engine.Change{}); err != nil {
			return err
		}
		if err := r.before(ctx, e, &locked, c, false); err != nil {
			return err
		}

		snapshot := flat(&locked)
		snapshot["key"] = locked.Key()
		snapshot["type"] = locked.Type
		snapshot["status"] = locked.Status
		deleted = clone(locked)
		if err := model.Delete(ctx, &locked); err != nil {
			return err
		}
		if row, err = record(ctx, &locked, ch, change{kind: models.Deleted, snapshot: snapshot}); err != nil {
			return err
		}
		others, err = r.mirror(ctx, &deleted, diff(flat(&deleted), map[string]any{}))
		return err
	})
	if err != nil {
		return err
	}
	r.after(ctx, e, &deleted, c, row)
	r.afterMirrored(ctx, others)
	return nil
}

// notPointedTo refuses deleting a work item other work items point to through a work item
// field, as a sprint its stories are planned into: they'd point at nothing. A
// field of several with an inverse doesn't count: its list gets shorter.
func notPointedTo(ctx context.Context, project *models.Project, p *engine.Project, item *models.WorkItem) error {
	for _, f := range p.Fields {
		if f.Kind != engine.WorkItemKind || f.Multiple && f.Inverse != "" {
			continue
		}
		col, err := fieldColumn(f)
		if err != nil {
			return err
		}
		sql, args := col.equals(item.ID)
		n, err := model.Query[models.WorkItem]().WhereEq("project_id", project.ID).WhereRaw(sql, args...).Count(ctx)
		if err != nil {
			return err
		}
		if n > 0 {
			what := fmt.Sprintf("%d work items point to it as their %s: move them first", n, strings.ToLower(f.Label))
			if n == 1 {
				what = fmt.Sprintf("1 work item points to it as its %s: move it first", strings.ToLower(f.Label))
			}
			return invalid("fields."+f.Name, what)
		}
	}
	return nil
}

func clone(t models.WorkItem) models.WorkItem {
	t.Fields.V = maps.Clone(t.Fields.V)
	t.Tags.V = slices.Clone(t.Tags.V)
	return t
}

// numberWorkItem gives a new work item the next number of its key: the
// project's, or its type's own.
func numberWorkItem(ctx context.Context, project *models.Project, item *models.WorkItem, key string) error {
	item.Prefix = key
	next, err := takeNumbers(ctx, project, key, 1)
	item.Number = next
	return err
}

// takeNumbers reserves n numbers under key and returns the first.
func takeNumbers(ctx context.Context, project *models.Project, key string, n int) (int, error) {
	locked, err := model.Query[models.Project]().WhereEq("id", project.ID).LockForUpdate().First(ctx)
	if err != nil {
		return 0, err
	}
	first := max(locked.NextNumbers.V[key], 1)
	_, err = db.Table("projects").WhereEq("id", project.ID).Update(ctx, db.Values{
		"next_numbers": db.Raw("jsonb_set(next_numbers, array[?], to_jsonb(?::int))", key, first+n),
	})
	return first, err
}

// apply sets the edited attributes and fields on work item and checks the
// result against the project's rules.
func apply(ctx context.Context, project *models.Project, p *engine.Project, item *models.WorkItem, edit WorkItemEdit, creating bool) error {
	problems := map[string]string{}

	if edit.Title != nil {
		item.Title = strings.TrimSpace(*edit.Title)
		// A new work item's title may come from a before hook; CreateWorkItem checks
		// it once they've run.
		if item.Title == "" && !creating {
			problems["title"] = "can't be empty"
		}
	}
	if edit.Description != nil {
		item.Description = nil
		if d := strings.TrimSpace(*edit.Description); d != "" {
			item.Description = edit.Description
		}
	}
	if edit.Tags != nil || item.Tags.V == nil {
		var tags []string
		if edit.Tags != nil {
			tags = *edit.Tags
		}
		item.Tags.V = cleanTags(tags)
	}
	if edit.RemoveParent {
		item.ParentID = nil
	} else if edit.ParentID != nil {
		item.ParentID = edit.ParentID
	}
	if edit.RemoveParent || edit.ParentID != nil || creating {
		if msg, err := checkParent(ctx, project, p, item); err != nil {
			return err
		} else if msg != "" {
			problems["parent"] = msg
		}
	}

	edit.Fields = edit.fields(p, item)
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
		case !f.Applies(item.Type, item.Status):
			if f.Types != nil && !slices.Contains(f.Types, item.Type) {
				problems[key] = "doesn't apply to " + item.Type
			} else {
				problems[key] = "doesn't apply in " + item.Status
			}
			continue
		}
		stored, err := storeField(ctx, project, f, edit.Fields[name])
		if err != nil {
			problems[key] = err.Error()
			continue
		}
		if f.Inverse != "" {
			held := storedIDs(stored)
			if item.ID != 0 && slices.Contains(held, item.ID) {
				problems[key] = "can't hold the work item itself"
				continue
			}
			if len(held) > maxPaired {
				problems[key] = fmt.Sprintf("holds at most %d work items", maxPaired)
				continue
			}
		}
		if stored == nil {
			delete(item.Fields.V, name)
		} else {
			item.Fields.V[name] = stored
		}
	}
	for _, f := range p.Fields {
		_, edited := edit.Fields[f.Name]
		if !f.Required || !f.Applies(item.Type, item.Status) || item.Fields.V[f.Name] != nil || problems["fields."+f.Name] != "" {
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

// fields is the edit's field values with Add and Remove worked into what the
// work item holds now.
func (edit WorkItemEdit) fields(p *engine.Project, item *models.WorkItem) map[string]any {
	if len(edit.Add) == 0 && len(edit.Remove) == 0 {
		return edit.Fields
	}
	out := maps.Clone(edit.Fields)
	if out == nil {
		out = map[string]any{}
	}
	names := slices.Concat(slices.Collect(maps.Keys(edit.Add)), slices.Collect(maps.Keys(edit.Remove)))
	for _, name := range names {
		held := without(storedIDs(item.Fields.V[name]), edit.Remove[name])
		f := p.Field(name)
		switch added := edit.Add[name]; {
		case f != nil && f.Multiple:
			out[name] = append(held, added...)
		case len(added) > 0:
			out[name] = added[len(added)-1]
		case len(held) > 0:
			out[name] = held[0]
		default:
			out[name] = nil
		}
	}
	return out
}

// checkParent returns why the work item's parent isn't allowed, or "".
func checkParent(ctx context.Context, project *models.Project, p *engine.Project, item *models.WorkItem) (string, error) {
	if item.ParentID == nil {
		return "", nil
	}
	parent, err := model.Query[models.WorkItem]().WhereEq("project_id", project.ID).WhereEq("id", *item.ParentID).First(ctx)
	if err != nil {
		return "no such work item in this project", nil
	}
	if pt := p.Type(parent.Type); pt == nil || !slices.Contains(pt.Children, item.Type) {
		return fmt.Sprintf("a %s can't hold a %s", parent.Type, item.Type), nil
	}
	for at := &parent; item.ID != 0; {
		if at.ID == item.ID {
			return "a work item can't be under itself", nil
		}
		if at.ParentID == nil {
			break
		}
		up, err := model.Find[models.WorkItem](ctx, *at.ParentID)
		if err != nil {
			return "", err
		}
		at = &up
	}
	return "", nil
}

// requires checks what the transition needs once the move is made.
func requires(t *engine.Transition, item *models.WorkItem, comment string) error {
	problems := map[string]string{}
	for _, name := range t.Requires {
		var missing bool
		key := name
		switch name {
		case "comment":
			missing = strings.TrimSpace(comment) == ""
		case "description":
			missing = item.Description == nil
		case "tags":
			missing = len(item.Tags.V) == 0
		default:
			key = "fields." + name
			missing = item.Fields.V[name] == nil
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

func lockWorkItem(ctx context.Context, item *models.WorkItem) (models.WorkItem, error) {
	return model.Query[models.WorkItem]().WhereEq("id", item.ID).LockForUpdate().First(ctx)
}

// flat is a work item's writable values as history records them, in stored form.
func flat(t *models.WorkItem) map[string]any {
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

func record(ctx context.Context, item *models.WorkItem, ch *chain, c change) (*models.WorkItemChange, error) {
	row := models.WorkItemChange{
		ProjectID:  item.ProjectID,
		WorkItemID: item.ID,
		ChainID:    ch.id,
		Depth:      ch.depth,
		Kind:       c.kind,
		Diff:       db.JSON[map[string]models.Diff]{V: c.diff},
		Source:     db.JSON[models.ChangeSource]{V: ch.source},
		CreatedAt:  date.Now(ctx),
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
