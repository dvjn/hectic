package actions

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/engine"
	"app/models"
)

// MaxLinks is how many links one work item can have, so its page can show them all.
const MaxLinks = 100

// Link is a link as one of its two work items sees it.
type Link struct {
	ID      int64
	Kind    *engine.LinkKind
	Inverse bool
	Item    models.WorkItem
}

// WorkItemLinks are a work item's links of the kinds its project declares, by
// kind, each in the order they were made.
func WorkItemLinks(ctx context.Context, p *engine.Project, item *models.WorkItem) ([]Link, error) {
	rows, err := linksOf(item.ID).OrderBy("id").Get(ctx)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	ids := make([]int64, len(rows))
	for i, l := range rows {
		ids[i] = l.FromID + l.ToID - item.ID
	}
	found, err := model.Query[models.WorkItem]().WhereIn("id", ids).Get(ctx)
	if err != nil {
		return nil, err
	}
	items := make(map[int64]models.WorkItem, len(found))
	for _, t := range found {
		items[t.ID] = t
	}
	var out []Link
	for _, k := range p.Links {
		for _, inverse := range []bool{false, true} {
			for i, l := range rows {
				if l.Kind == k.Name && (k.Inverse != "" && l.ToID == item.ID) == inverse {
					out = append(out, Link{ID: l.ID, Kind: k, Inverse: inverse, Item: items[ids[i]]})
				}
			}
		}
	}
	return out, nil
}

// LinkWorkItems links from to to, and notes it in both histories. A link that's
// already there is no change. Hooks don't run.
func LinkWorkItems(ctx context.Context, project *models.Project, actor *models.User, kind string, from, to *models.WorkItem) error {
	cfg, err := LoadedConfig(ctx, project)
	if err != nil {
		return err
	}
	k := cfg.Project.Link(kind)
	if k == nil {
		return invalid("link", fmt.Sprintf("no link named %q", kind))
	}
	if from.ID == to.ID {
		return invalid("item", "a work item can't be linked to itself")
	}
	if k.Inverse == "" && from.ID > to.ID {
		from, to = to, from
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := lockPair(ctx, from, to); err != nil {
			return err
		}
		exists, err := linksBetween(k, from, to).Count(ctx)
		if err != nil || exists > 0 {
			return err
		}
		for _, t := range []*models.WorkItem{from, to} {
			n, err := linksOf(t.ID).Count(ctx)
			if err != nil {
				return err
			}
			if n >= MaxLinks {
				return invalid("item", fmt.Sprintf("%s has %d links, the most a work item can have", t.Key(), MaxLinks))
			}
		}
		l := models.WorkItemLink{ProjectID: project.ID, Kind: kind, FromID: from.ID, ToID: to.ID, CreatedAt: date.Now(ctx)}
		if err := model.Create(ctx, &l); err != nil {
			return err
		}
		return recordLink(ctx, actor, k.Name, k.Inverse != "", from, to, true)
	})
}

// UnlinkWorkItems removes a link, and notes it in both histories. One that's
// already gone is no change.
func UnlinkWorkItems(ctx context.Context, project *models.Project, actor *models.User, l *models.WorkItemLink) error {
	cfg, err := LoadedConfig(ctx, project)
	if err != nil {
		return err
	}
	k := cfg.Project.Link(l.Kind)
	return db.Transaction(ctx, func(ctx context.Context) error {
		from, err := model.Find[models.WorkItem](ctx, l.FromID)
		if err != nil {
			return err
		}
		to, err := model.Find[models.WorkItem](ctx, l.ToID)
		if err != nil {
			return err
		}
		if err := lockPair(ctx, &from, &to); err != nil {
			return err
		}
		left, err := model.Query[models.WorkItemLink]().WhereEq("id", l.ID).Count(ctx)
		if err != nil || left == 0 {
			return err
		}
		if err := model.Delete(ctx, l); err != nil {
			return err
		}
		return recordLink(ctx, actor, l.Kind, k != nil && k.Inverse != "", &from, &to, false)
	})
}

// FindLink is the link of a kind from one work item to another, or nil.
func FindLink(ctx context.Context, p *engine.Project, kind string, from, to *models.WorkItem) (*models.WorkItemLink, error) {
	k := p.Link(kind)
	if k == nil {
		return nil, invalid("link", fmt.Sprintf("no link named %q", kind))
	}
	found, err := linksBetween(k, from, to).Limit(1).Get(ctx)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

// linksBetween looks both ways for a kind that reads the same from both: one
// made while the kind had an inverse may be kept either way round.
func linksBetween(k *engine.LinkKind, from, to *models.WorkItem) *model.Builder[models.WorkItemLink] {
	q := model.Query[models.WorkItemLink]().WhereEq("kind", k.Name)
	if k.Inverse == "" {
		return q.WhereRaw("((from_id = ? and to_id = ?) or (from_id = ? and to_id = ?))", from.ID, to.ID, to.ID, from.ID)
	}
	return q.WhereEq("from_id", from.ID).WhereEq("to_id", to.ID)
}

func linksOf(id int64) *model.Builder[models.WorkItemLink] {
	return model.Query[models.WorkItemLink]().WhereRaw("(from_id = ? or to_id = ?)", id, id)
}

// lockPair locks both work items in id order, so two links between them made at
// once can't deadlock.
func lockPair(ctx context.Context, a, b *models.WorkItem) error {
	_, err := model.Query[models.WorkItem]().WhereIn("id", []int64{a.ID, b.ID}).OrderBy("id").LockForUpdate().Get(ctx)
	return err
}

// recordLink writes the link to both histories, as "links.blocks" on the work
// item it's from and "links.blocks.inverse" on the one it's to.
func recordLink(ctx context.Context, actor *models.User, kind string, directed bool, from, to *models.WorkItem, added bool) error {
	ch, err := link(ctx, actor, from.Key()+" linked to "+to.Key())
	if err != nil {
		return err
	}
	inverse := "links." + kind
	if directed {
		inverse += ".inverse"
	}
	for _, side := range []struct {
		item, other *models.WorkItem
		key         string
	}{{from, to, "links." + kind}, {to, from, inverse}} {
		d := models.Diff{Old: side.other.ID}
		if added {
			d = models.Diff{New: side.other.ID}
		}
		if _, err := record(ctx, side.item, ch, change{kind: models.Updated, diff: map[string]models.Diff{side.key: d}}); err != nil {
			return err
		}
	}
	_, err = db.Table("work_items").WhereIn("id", []int64{from.ID, to.ID}).Update(ctx, db.Values{"updated_at": date.Now(ctx)})
	return err
}
