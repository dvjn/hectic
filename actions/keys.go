package actions

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/engine"
	"app/models"
)

// rekey moves work items whose key no longer matches their type's, after a
// config changes the project's key or a type's. Work items moving into a key
// never used before keep their numbers, when they all come from one key: a
// rename, or a type split off under a key of its own. Otherwise a work
// item that was under the key before gets its number back, which no other has
// had since, and the rest take fresh numbers from its counter, in the order
// they were created. Each move goes in the work item's history, which is how an
// old key's page leads to the new one (KeyNow).
func rekey(ctx context.Context, project *models.Project, by *models.User, p *engine.Project) error {
	from := map[string]map[string][]string{} // new key → old key → types
	for _, t := range p.Types {
		to := p.KeyFor(t)
		prefixes, err := db.Table("work_items").
			WhereEq("project_id", project.ID).
			WhereEq("type", t.Name).
			WhereNe("prefix", to).
			Distinct().
			Pluck[string](ctx, "prefix")
		if err != nil {
			return err
		}
		for _, old := range prefixes {
			if from[to] == nil {
				from[to] = map[string][]string{}
			}
			from[to][old] = append(from[to][old], t.Name)
		}
	}
	source := db.JSON[models.ChangeSource]{V: models.ChangeSource{Kind: "config"}}
	for _, to := range slices.Sorted(maps.Keys(from)) {
		var types []string
		olds := slices.Sorted(maps.Keys(from[to]))
		for _, old := range olds {
			types = append(types, from[to][old]...)
		}
		items, err := model.Query[models.WorkItem]().
			WhereEq("project_id", project.ID).
			WhereIn("prefix", olds).
			WhereIn("type", types).
			OrderBy("id").
			Get(ctx)
		if err != nil {
			return err
		}
		counters, err := model.Query[models.Project]().WhereEq("id", project.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		_, used := counters.NextNumbers.V[to]
		keep := !used && len(olds) == 1
		numbers := map[int64]int{}
		if keep {
			for _, item := range items {
				numbers[item.ID] = item.Number
			}
			next := max(counters.NextNumbers.V[olds[0]], 1)
			_, err = db.Table("projects").WhereEq("id", project.ID).Update(ctx, db.Values{
				"next_numbers": db.Raw("jsonb_set(next_numbers, array[?], to_jsonb(?::int))", to, next),
			})
		} else {
			numbers, err = numbersUnder(ctx, project, to, items)
		}
		if err != nil {
			return err
		}
		for _, item := range items {
			old := item.Key()
			number := numbers[item.ID]
			_, err := db.Table("work_items").WhereEq("id", item.ID).Update(ctx, db.Values{"prefix": to, "number": number})
			if err != nil {
				return err
			}
			row := models.WorkItemChange{
				ProjectID:  project.ID,
				WorkItemID: item.ID,
				ChainID:    uuid.NewV7(),
				Depth:      1,
				Kind:       models.Updated,
				Diff:       db.JSON[map[string]models.Diff]{V: map[string]models.Diff{"key": {Old: old, New: to + "-" + strconv.Itoa(number)}}},
				Source:     source,
				CreatedAt:  date.Now(ctx),
			}
			if by != nil {
				row.ActorID = &by.ID
			}
			if err := model.Create(ctx, &row); err != nil {
				return err
			}
		}
	}
	return nil
}

// numbersUnder numbers work items moving into a key used before, by id: the
// last number each had under it, from its history, or the key's next ones.
func numbersUnder(ctx context.Context, project *models.Project, key string, items []models.WorkItem) (map[int64]int, error) {
	ids := make([]int64, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}
	changes, err := model.Query[models.WorkItemChange]().
		WhereIn("work_item_id", ids).
		WhereRaw("diff->'key'->>'old' like ?", key+"-%").
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	numbers := map[int64]int{}
	for _, c := range changes {
		old, _ := c.Diff.V["key"].Old.(string)
		if n, err := strconv.Atoi(strings.TrimPrefix(old, key+"-")); err == nil {
			numbers[c.WorkItemID] = n
		}
	}
	next, err := takeNumbers(ctx, project, key, len(items)-len(numbers))
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if _, ok := numbers[item.ID]; !ok {
			numbers[item.ID] = next
			next++
		}
	}
	return numbers, nil
}

// KeyNow is the key of the work item that had this one last, or "" when none
// did or it was deleted.
func KeyNow(ctx context.Context, project *models.Project, key string) (string, error) {
	item, err := model.Query[models.WorkItem]().
		WhereRaw(`id = (
			select c.work_item_id from work_item_changes c
			where c.project_id = ? and c.diff->'key'->>'old' = ?
			order by c.id desc limit 1)`, project.ID, key).
		First(ctx)
	if db.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return item.Key(), nil
}
