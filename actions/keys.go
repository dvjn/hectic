package actions

import (
	"context"
	"maps"
	"slices"
	"strconv"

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
// rename, or a type split off under a key of its own. Work items moving into a
// key in use, or from several keys into one, take fresh numbers from its
// counter, in the order they were created. Each move goes in the work item's
// history; old keys don't lead to it any more.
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
		next := 0
		if keep {
			next = max(counters.NextNumbers.V[olds[0]], 1)
			_, err = db.Table("projects").WhereEq("id", project.ID).Update(ctx, db.Values{
				"next_numbers": db.Raw("jsonb_set(next_numbers, array[?], to_jsonb(?::int))", to, next),
			})
		} else {
			next, err = takeNumbers(ctx, project, to, len(items))
		}
		if err != nil {
			return err
		}
		for i, item := range items {
			old := item.Key()
			number := item.Number
			if !keep {
				number = next + i
			}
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
