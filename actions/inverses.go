package actions

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/engine"
	"app/models"
)

// maxPaired is how many work items a field with an inverse can hold.
const maxPaired = 500

// paired is the project's fields that have an inverse.
func paired(p *engine.Project) []*engine.Field {
	return slices.DeleteFunc(slices.Clone(p.Fields), func(f *engine.Field) bool { return f.Inverse == "" })
}

// lockPairs makes changes that may reach other work items through an inverse
// wait for one another, since each locks several work items.
func lockPairs(ctx context.Context, project *models.Project) error {
	_, err := db.Exec(ctx, "select pg_advisory_xact_lock(hashtext('work item pairs'), ?::int)", project.ID)
	return err
}

// editsPair reports whether the edit or the move to status can change a field
// that has an inverse.
func editsPair(p *engine.Project, edit WorkItemEdit, moving bool) bool {
	return slices.ContainsFunc(paired(p), func(f *engine.Field) bool {
		_, set := edit.Fields[f.Name]
		return set || len(edit.Add[f.Name]) > 0 || len(edit.Remove[f.Name]) > 0 || moving && f.Statuses != nil
	})
}

// mirrored is a work item changed because another that points to it, or did, was.
type mirrored struct {
	item models.WorkItem
	e    event
	c    engine.Change
	row  *models.WorkItemChange
}

// mirror carries a saved change of item's fields over to the work items it now
// points to, or no longer does: what one side of a pair gains or loses, so does
// the other. A work item that holds only one leaves the one it held. Each is a
// change of its own, which its before hooks may refuse but not edit.
func (r *hooks) mirror(ctx context.Context, item *models.WorkItem, d map[string]models.Diff) ([]mirrored, error) {
	p := r.cfg.Project
	type edits struct{ add, remove map[string][]int64 }
	todo := map[int64]*edits{}
	on := func(id int64) *edits {
		if todo[id] == nil {
			todo[id] = &edits{map[string][]int64{}, map[string][]int64{}}
		}
		return todo[id]
	}
	cause := map[int64]string{} // the field of item's each work item changes for
	for _, f := range paired(p) {
		c, ok := d["fields."+f.Name]
		if !ok {
			continue
		}
		g := p.Field(f.Inverse)
		old, now := storedIDs(c.Old), storedIDs(c.New)
		for _, id := range old {
			if !slices.Contains(now, id) {
				on(id).remove[g.Name] = append(on(id).remove[g.Name], item.ID)
				cause[id] = f.Name
			}
		}
		for _, id := range now {
			if slices.Contains(old, id) {
				continue
			}
			on(id).add[g.Name] = append(on(id).add[g.Name], item.ID)
			cause[id] = f.Name
			if g.Multiple {
				continue
			}
			held, err := model.Find[models.WorkItem](ctx, id)
			if err != nil {
				return nil, err
			}
			for _, left := range storedIDs(held.Fields.V[g.Name]) {
				if left != item.ID {
					on(left).remove[f.Name] = append(on(left).remove[f.Name], id)
					cause[left] = f.Name
				}
			}
		}
	}

	var out []mirrored
	for _, id := range slices.Sorted(maps.Keys(todo)) {
		m, err := r.mirrorOn(ctx, id, WorkItemEdit{Add: todo[id].add, Remove: todo[id].remove})
		if err != nil {
			var bad *Invalid
			if errors.As(err, &bad) {
				return nil, invalid("fields."+cause[id], strings.Join(bad.said(p), "; "))
			}
			return nil, err
		}
		if m != nil {
			out = append(out, *m)
		}
	}
	return out, nil
}

func (r *hooks) mirrorOn(ctx context.Context, id int64, edit WorkItemEdit) (*mirrored, error) {
	t, err := lockWorkItem(ctx, &models.WorkItem{ID: id})
	if err != nil {
		return nil, err
	}
	p := r.cfg.Project
	refuse := func(err error) error {
		var bad *Invalid
		if errors.As(err, &bad) {
			bad.On = t.Key()
		}
		return err
	}
	original, before := clone(t), flat(&t)
	// A field that stopped applying can still let go of what it holds.
	for name, ids := range edit.Remove {
		if f := p.Field(name); !f.Applies(t.Type, t.Status) {
			setIDs(&t, f, without(storedIDs(t.Fields.V[name]), ids))
			delete(edit.Remove, name)
		}
	}
	if err := apply(ctx, r.project, p, &t, edit, false); err != nil {
		return nil, refuse(err)
	}
	d := diff(before, flat(&t))
	if len(d) == 0 {
		return nil, nil
	}
	m := &mirrored{e: event{name: "work_item.update", typ: t.Type, changed: changedNames(d)}}
	if m.c, err = r.changeFor(ctx, m.e, nil, &original, engine.Change{}); err != nil {
		return nil, err
	}
	if err := r.before(ctx, m.e, &t, m.c, false); err != nil {
		return nil, refuse(err)
	}
	if err := model.Save(ctx, &t); err != nil {
		return nil, err
	}
	m.item = t
	m.row, err = record(ctx, &m.item, r.chain, change{kind: models.Updated, diff: d})
	return m, err
}

// afterMirrored runs the after hooks of the work items a change reached.
func (r *hooks) afterMirrored(ctx context.Context, changed []mirrored) {
	for _, m := range changed {
		r.after(ctx, m.e, &m.item, m.c, m.row)
	}
}

func without(ids, gone []int64) []int64 {
	return slices.DeleteFunc(slices.Clone(ids), func(id int64) bool { return slices.Contains(gone, id) })
}

func setIDs(t *models.WorkItem, f *engine.Field, ids []int64) {
	switch {
	case len(ids) == 0:
		delete(t.Fields.V, f.Name)
	case f.Multiple:
		t.Fields.V[f.Name] = ids
	default:
		t.Fields.V[f.Name] = ids[0]
	}
}

// pairUp brings the two sides of each field that has an inverse in step when a
// config is saved: each gets what only the other holds. A work item that would
// have to hold several where its field takes one is a problem with the config.
func pairUp(ctx context.Context, project *models.Project, by *models.User, p *engine.Project) error {
	for _, f := range paired(p) {
		g := p.Field(f.Inverse)
		// The pair once: from the field with the types as written.
		if g.Name < f.Name {
			continue
		}
		items, err := model.Query[models.WorkItem]().
			WhereEq("project_id", project.ID).
			WhereRaw("(jsonb_exists(fields, ?) or jsonb_exists(fields, ?))", f.Name, g.Name).
			OrderBy("id").
			Get(ctx)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			continue
		}
		holds := map[string]map[int64][]int64{f.Name: {}, g.Name: {}}
		add := func(field string, from, to int64) {
			if !slices.Contains(holds[field][from], to) {
				holds[field][from] = append(holds[field][from], to)
			}
		}
		for _, t := range items {
			for _, side := range []*engine.Field{f, g} {
				for _, id := range storedIDs(t.Fields.V[side.Name]) {
					add(side.Name, t.ID, id)
				}
			}
		}
		for _, t := range items {
			for _, side := range []*engine.Field{f, g} {
				for _, id := range storedIDs(t.Fields.V[side.Name]) {
					add(side.Inverse, id, t.ID)
				}
			}
		}
		ids := slices.Sorted(maps.Keys(holds[f.Name]))
		ids = append(ids, slices.Sorted(maps.Keys(holds[g.Name]))...)
		found, err := model.Query[models.WorkItem]().WhereEq("project_id", project.ID).WhereIn("id", ids).OrderBy("id").Get(ctx)
		if err != nil {
			return err
		}
		for _, t := range found {
			before := flat(&t)
			for _, side := range slices.Compact([]*engine.Field{f, g}) {
				held := holds[side.Name][t.ID]
				if !side.Multiple && len(held) > 1 {
					return &engine.Error{Problems: []engine.Problem{{
						Line: side.Line, Path: "fields." + side.Name,
						Message: fmt.Sprintf("holds one work item, and %s is the %s of %d: add multiple = true, or change them first", t.Key(), strings.ToLower(p.Field(side.Inverse).Label), len(held)),
					}}}
				}
				setIDs(&t, side, held)
			}
			d := diff(before, flat(&t))
			if len(d) == 0 {
				continue
			}
			if err := model.Save(ctx, &t); err != nil {
				return err
			}
			if err := recordConfigChange(ctx, &t, by, d); err != nil {
				return err
			}
		}
	}
	return nil
}

// recordConfigChange notes what saving a config changed on a work item.
func recordConfigChange(ctx context.Context, t *models.WorkItem, by *models.User, d map[string]models.Diff) error {
	row := models.WorkItemChange{
		ProjectID:  t.ProjectID,
		WorkItemID: t.ID,
		ChainID:    uuid.NewV7(),
		Depth:      1,
		Kind:       models.Updated,
		Diff:       db.JSON[map[string]models.Diff]{V: d},
		Source:     db.JSON[models.ChangeSource]{V: models.ChangeSource{Kind: "config"}},
		CreatedAt:  date.Now(ctx),
	}
	if by != nil {
		row.ActorID = &by.ID
	}
	return model.Create(ctx, &row)
}
