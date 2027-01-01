package workitems

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/engine"
	"app/handlers/scope"
	"app/models"
)

type NewWorkItem struct {
	Type        string         `json:"type"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	Tags        []string       `json:"tags"`
	ParentID    *int64         `json:"parent_id"`
	Fields      map[string]any `json:"fields"`
}

func Store(r *web.Request) *web.Response {
	s, err := scope.Find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := s.Allow(r, models.Editor); err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[NewWorkItem]()
	if err != nil {
		return web.Fail(err)
	}

	_, err = actions.CreateWorkItem(r, s.Project, models.CurrentUser(r), actions.NewWorkItem{
		Type: in.Type, Title: in.Title, Description: in.Description, Tags: in.Tags, ParentID: in.ParentID, Fields: in.Fields,
	})
	if err != nil {
		return scope.Fail(err)
	}
	return web.Back()
}

// Show renders a work item. Its props are lazy, so a picker's partial reload
// for matches runs only the search.
func Show(r *web.Request) *web.Response {
	s, item, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	props := inertia.Props{}
	props["schema"] = scope.Schema(s.Config.Project)
	props["item"] = inertia.Lazy(func(ctx context.Context) (map[string]any, error) {
		rows, err := scope.WorkItems(ctx, s.Project, s.Config.Project, []models.WorkItem{*item})
		if err != nil {
			return nil, err
		}
		return rows[0], nil
	})
	props["computed"] = inertia.Lazy(func(ctx context.Context) (map[string]any, error) {
		computed, err := actions.ComputedFields(ctx, s.Project, item, models.CurrentUser(r))
		if err != nil {
			return nil, err
		}
		values := map[string]any{}
		for name, c := range computed {
			v := map[string]any{"value": c.Value}
			if c.Err != nil {
				v["error"] = c.Err.Error()
			}
			values[name] = v
		}
		return values, nil
	})
	props["history"] = inertia.Lazy(func(ctx context.Context) (map[string]any, error) {
		before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
		return history(ctx, s, item, before)
	}).AppendAt("changes").AppendAt("items").AppendAt("people").MatchOn("changes.id", "items.id", "people.id")
	props["childItems"] = inertia.Lazy(func(ctx context.Context) (map[string]any, error) {
		after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
		return children(ctx, s, item, after)
	}).AppendAt("items").MatchOn("items.id")
	props["links"] = inertia.Lazy(func(ctx context.Context) ([]map[string]any, error) {
		return links(ctx, s, item)
	})
	props["tags"] = inertia.Lazy(func(ctx context.Context) ([]string, error) {
		return actions.ProjectTags(ctx, s.Project)
	})
	props["matches"] = scope.Matches(r, s, item.ID)
	props["people"] = scope.ProjectPeople(r, s)
	return inertia.Render("WorkItems/Show", props)
}

type WorkItemEdit struct {
	Title        *string        `json:"title"`
	Description  *string        `json:"description"`
	Tags         *[]string      `json:"tags"`
	ParentID     *int64         `json:"parent_id"`
	RemoveParent bool           `json:"remove_parent"`
	Fields       map[string]any `json:"fields"`
	View         string         `json:"view"`
	// After and Before place a work item dropped in a view ordered by hand.
	After  int64 `json:"after"`
	Before int64 `json:"before"`
}

func Update(r *web.Request) *web.Response {
	s, item, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := s.Allow(r, models.Editor); err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[WorkItemEdit]()
	if err != nil {
		return web.Fail(err)
	}

	var ctx context.Context = r
	if in.View != "" {
		ctx = actions.FromView(ctx, in.View)
	}
	err = actions.UpdateWorkItem(ctx, s.Project, models.CurrentUser(r), item, actions.WorkItemEdit{
		Title: in.Title, Description: in.Description, Tags: in.Tags, ParentID: in.ParentID, RemoveParent: in.RemoveParent, Fields: in.Fields,
	})
	if err == nil {
		err = s.PlaceDropped(r, item, in.View, actions.Place{After: in.After, Before: in.Before})
	}
	if err != nil {
		return scope.Fail(err)
	}
	return web.Back()
}

// Removal names the view to return to after a delete, the one the work item was
// opened from.
type Removal struct {
	View string `json:"view"`
}

func Destroy(r *web.Request) *web.Response {
	s, item, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := s.Allow(r, models.Editor); err != nil {
		return web.Fail(err)
	}
	if err := actions.DeleteWorkItem(r, s.Project, models.CurrentUser(r), item); err != nil {
		return scope.Fail(err)
	}
	project := "/w/" + s.Workspace.Slug + "/" + s.Project.Key
	in, _ := r.Query[Removal]()
	for _, v := range scope.Views(s.Config.Project) {
		if v.Name == in.View {
			return web.Redirect(project + "/views/" + v.Name)
		}
	}
	return web.Redirect(project)
}

func find(r *web.Request) (*scope.Project, *models.WorkItem, error) {
	s, err := scope.Find(r)
	if err != nil {
		return nil, nil, err
	}
	item, err := s.WorkItem(r)
	if err != nil {
		return nil, nil, err
	}
	return s, item, nil
}

// childrenPage is how many children a work item's page sends at a time.
const childrenPage = 50

// children is a page of the work item's children, in the order they were
// created, from the one after the id after, and how many there are in all.
func children(ctx context.Context, s *scope.Project, item *models.WorkItem, after int64) (map[string]any, error) {
	total, err := model.Query[models.WorkItem]().WhereEq("parent_id", item.ID).Count(ctx)
	if err != nil {
		return nil, err
	}
	found, err := model.Query[models.WorkItem]().WhereEq("parent_id", item.ID).WhereGt("id", after).
		OrderBy("id").Limit(childrenPage).Get(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]map[string]any, len(found))
	for i, t := range found {
		items[i] = row(&t)
	}
	return map[string]any{"items": items, "total": total}, nil
}

// links are the work items in each of the item's fields that hold several, by
// field and in the order the field holds them.
func links(ctx context.Context, s *scope.Project, item *models.WorkItem) ([]map[string]any, error) {
	var all []int64
	fields := slices.DeleteFunc(slices.Clone(s.Config.Project.Fields), func(f *engine.Field) bool {
		return f.Kind != engine.WorkItemKind || !f.Multiple || !f.Applies(item.Type, item.Status) || item.Fields.V[f.Name] == nil
	})
	for _, f := range fields {
		all = append(all, ids(item.Fields.V[f.Name])...)
	}
	out := []map[string]any{}
	if len(all) == 0 {
		return out, nil
	}
	found, err := model.Query[models.WorkItem]().WhereEq("project_id", s.Project.ID).WhereIn("id", all).Get(ctx)
	if err != nil {
		return nil, err
	}
	rows := map[int64]map[string]any{}
	for _, t := range found {
		rows[t.ID] = row(&t)
	}
	for _, f := range fields {
		var items []map[string]any
		for _, id := range ids(item.Fields.V[f.Name]) {
			if r, ok := rows[id]; ok {
				items = append(items, r)
			}
		}
		if len(items) > 0 {
			out = append(out, map[string]any{"field": f.Name, "items": items})
		}
	}
	return out, nil
}

// row is a work item as a list on another's page shows it.
func row(t *models.WorkItem) map[string]any {
	return map[string]any{"id": t.ID, "key": t.Key(), "title": t.Title, "type": t.Type, "status": t.Status}
}

// historyPage is how many changes the history sends at a time.
const historyPage = 50

// history is a page of the work item's changes, newest first, older than
// before when it's set, with the work items and people their diffs name, to show
// them by, and whether older changes remain.
func history(ctx context.Context, s *scope.Project, item *models.WorkItem, before int64) (map[string]any, error) {
	q := model.Query[models.WorkItemChange]().WhereEq("work_item_id", item.ID)
	if before > 0 {
		q = q.WhereLt("id", before)
	}
	changes, err := q.OrderByDesc("id").Limit(historyPage + 1).Get(ctx)
	if err != nil {
		return nil, err
	}
	older := len(changes) > historyPage
	changes = changes[:min(len(changes), historyPage)]
	var actorIDs, people, named []int64
	for _, c := range changes {
		people = append(people, peopleIn(s.Config.Project, c)...)
		if c.ActorID != nil {
			actorIDs = append(actorIDs, *c.ActorID)
		}
		for key, d := range c.Diff.V {
			f := s.Config.Project.Field(strings.TrimPrefix(key, "fields."))
			if key == "parent" || f != nil && f.Kind == engine.WorkItemKind {
				named = append(named, ids(d.Old)...)
				named = append(named, ids(d.New)...)
			}
		}
	}
	names := map[int64]string{}
	if userIDs := slices.Concat(actorIDs, people); len(userIDs) > 0 {
		users, err := model.Query[models.User]().WhereIn("id", userIDs).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, u := range users {
			names[u.ID] = u.Name
		}
	}
	users := []map[string]any{}
	slices.Sort(people)
	for _, id := range slices.Compact(people) {
		if name, ok := names[id]; ok {
			users = append(users, map[string]any{"id": id, "name": name})
		}
	}
	refs := []map[string]any{}
	if len(named) > 0 {
		found, err := model.Query[models.WorkItem]().WhereEq("project_id", s.Project.ID).WhereIn("id", named).OrderBy("id").Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, t := range found {
			refs = append(refs, map[string]any{"id": t.ID, "key": t.Key(), "title": t.Title, "type": t.Type})
		}
	}
	out := make([]map[string]any, len(changes))
	for i, c := range changes {
		row := map[string]any{
			"id": c.ID, "kind": c.Kind, "from": c.FromStatus, "to": c.ToStatus, "transition": c.Transition,
			"diff": c.Diff.V, "comment": c.Comment, "createdAt": c.CreatedAt, "source": c.Source.V,
		}
		if c.Error != nil {
			row["failures"] = c.Error.V["after"]
		}
		if c.ActorID != nil {
			row["actor"] = names[*c.ActorID]
		}
		out[i] = row
	}
	return map[string]any{"changes": out, "items": refs, "people": users, "older": older}, nil
}

// peopleIn are the ids of the people a change's user fields went from and to.
func peopleIn(p *engine.Project, c models.WorkItemChange) []int64 {
	var out []int64
	for key, d := range c.Diff.V {
		if f := p.Field(strings.TrimPrefix(key, "fields.")); f != nil && f.Kind == engine.UserKind {
			out = append(append(out, ids(d.Old)...), ids(d.New)...)
		}
	}
	return out
}

// ids are the ids a diff value holds: one, a list, or none.
func ids(v any) []int64 {
	switch x := v.(type) {
	case float64:
		return []int64{int64(x)}
	case int64:
		return []int64{x}
	case []any:
		var out []int64
		for _, e := range x {
			out = append(out, ids(e)...)
		}
		return out
	}
	return nil
}
