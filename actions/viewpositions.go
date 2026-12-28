package actions

import (
	"context"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/engine"
	"app/models"
)

// FindWorkItemsInOrder is FindWorkItems in the order people gave the view's
// work items: those moved by hand first, by rank, then the rest oldest first,
// so new work items join at the bottom.
func FindWorkItemsInOrder(ctx context.Context, project *models.Project, q engine.Query, viewer *models.User, view string) ([]models.WorkItem, error) {
	b, err := workItemQuery(ctx, project, q, viewer)
	if err != nil {
		return nil, err
	}
	return inOrder(b, view).Get(ctx)
}

func inOrder(b *model.Builder[models.WorkItem], view string) *model.Builder[models.WorkItem] {
	return b.OrderByRaw("(select rank from view_positions p where p.work_item_id = work_items.id and p.view = ?) nulls last", view).
		OrderBy("id")
}

// Place is where a work item goes in a view's order: right after After, or,
// with no After, right before Before; both are ids of the view's work items.
type Place struct {
	After  int64
	Before int64
}

// PlaceWorkItem moves item to place in the order of the view, whose work
// items q finds. The first move in a view gives every work item it holds a
// rank, in the order they show; from then on a move writes the one row.
func PlaceWorkItem(ctx context.Context, project *models.Project, viewer *models.User, view string, q engine.Query, item *models.WorkItem, place Place) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := model.Query[models.Project]().WhereEq("id", project.ID).LockForUpdate().First(ctx); err != nil {
			return err
		}
		b, err := workItemQuery(ctx, project, q, viewer)
		if err != nil {
			return err
		}
		items, err := inOrder(b, view).Get(ctx)
		if err != nil {
			return err
		}
		ids := make([]int64, len(items))
		for i, it := range items {
			ids[i] = it.ID
		}
		if !slices.Contains(ids, item.ID) {
			return invalid("item", "Isn't in this view: move work items within the view they show in.")
		}
		ranks, err := rankAll(ctx, project, view, ids)
		if err != nil {
			return err
		}

		ids = slices.DeleteFunc(ids, func(id int64) bool { return id == item.ID })
		var lo, hi string
		switch {
		case place.After != 0:
			i := slices.Index(ids, place.After)
			if i < 0 {
				return invalid("after", "Isn't in this view: drop work items next to the view's own.")
			}
			lo = ranks[ids[i]]
			if i+1 < len(ids) {
				hi = ranks[ids[i+1]]
			}
		case place.Before != 0:
			i := slices.Index(ids, place.Before)
			if i < 0 {
				return invalid("before", "Isn't in this view: drop work items next to the view's own.")
			}
			hi = ranks[ids[i]]
			if i > 0 {
				lo = ranks[ids[i-1]]
			}
		default:
			return invalid("after", "Say which work item this one goes after or before.")
		}

		_, err = db.Table("view_positions").Upsert(ctx,
			[]db.Values{{"project_id": project.ID, "view": view, "work_item_id": item.ID, "rank": rankBetween(lo, hi)}},
			[]string{"work_item_id", "view"}, []string{"rank"})
		return err
	})
}

// rankAll returns the rank of each of ids, the view's work items in order,
// first giving those without one ranks after the last, in the same order.
func rankAll(ctx context.Context, project *models.Project, view string, ids []int64) (map[int64]string, error) {
	type position struct {
		WorkItemID int64  `db:"work_item_id"`
		Rank       string `db:"rank"`
	}
	rows, err := db.Table("view_positions").
		WhereEq("project_id", project.ID).
		WhereEq("view", view).
		WhereIn("work_item_id", ids).
		Get[position](ctx)
	if err != nil {
		return nil, err
	}
	ranks := map[int64]string{}
	last := ""
	for _, row := range rows {
		ranks[row.WorkItemID] = row.Rank
		last = max(last, row.Rank)
	}
	var missing []int64
	for _, id := range ids {
		if _, ok := ranks[id]; !ok {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		return ranks, nil
	}
	values := make([]db.Values, len(missing))
	for i, rank := range ranksAfter(last, len(missing)) {
		ranks[missing[i]] = rank
		values[i] = db.Values{"project_id": project.ID, "view": view, "work_item_id": missing[i], "rank": rank}
	}
	_, err = db.Table("view_positions").Upsert(ctx, values, []string{"work_item_id", "view"}, []string{"rank"})
	return ranks, err
}

// rankDigits are a rank's digits in byte order, which is the order ranks
// sort in.
const rankDigits = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// rankBetween returns a rank that sorts after lo and before hi, where an
// empty lo is the start and an empty hi the end. Ranks never end in "0", so
// there is always room between two of them.
func rankBetween(lo, hi string) string {
	if hi != "" {
		n := 0
		for n < len(hi) && digitOf(lo, n) == hi[n] {
			n++
		}
		if n > 0 {
			return hi[:n] + rankBetween(lo[min(n, len(lo)):], hi[n:])
		}
	}
	a := 0
	if lo != "" {
		a = strings.IndexByte(rankDigits, lo[0])
	}
	b := len(rankDigits)
	if hi != "" {
		b = strings.IndexByte(rankDigits, hi[0])
	}
	if b-a > 1 {
		return rankDigits[(a+b+1)/2 : (a+b+1)/2+1]
	}
	if len(hi) > 1 {
		return hi[:1]
	}
	rest := ""
	if lo != "" {
		rest = lo[1:]
	}
	return rankDigits[a:a+1] + rankBetween(rest, "")
}

func digitOf(rank string, i int) byte {
	if i < len(rank) {
		return rank[i]
	}
	return '0'
}

// ranksAfter returns n ranks in order after last, all of one length: last
// followed by a count in the digits after "0", so none ends in "0".
func ranksAfter(last string, n int) []string {
	base := len(rankDigits) - 1
	width := 1
	for size := base; size < n; size *= base {
		width++
	}
	out := make([]string, n)
	for i := range out {
		digits := make([]byte, width)
		for d, v := width-1, i; d >= 0; d, v = d-1, v/base {
			digits[d] = rankDigits[1+v%base]
		}
		out[i] = last + string(digits)
	}
	return out
}
