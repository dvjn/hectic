package feature_test

import (
	"fmt"
	"net/url"
	"testing"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

// paged is a project whose views page: a list sorted by title, a backlog in
// sections by area, and a board by status.
type paged struct {
	kanban
	base string
}

func newPaged(t *testing.T) paged {
	t.Helper()
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)
	workspace, err := actions.CreateWorkspace(ctx, &user, "Team")
	if err != nil {
		t.Fatal(err)
	}
	project, err := actions.CreateProject(ctx, workspace, &user, `
local h = require("hectic")
local f = require("hectic.fields")
return h.project {
  key = "APP",
  name = "App",
  types = { story = { label = "Story" } },
  fields = {
    points = f.number { label = "Points" },
    area = f.select { label = "Area", options = { { "api", label = "API" }, { "web", label = "Web" } } },
  },
  workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = { { "todo", label = "To Do" }, { "done", label = "Done" } },
      transitions = { { from = "*", to = "*" } },
    },
  },
  views = {
    list = h.view { label = "List", layout = "list", sort = { "-title" } },
    plan = h.view { label = "Plan", layout = "backlog", sections = "area", show = { "points" } },
    board = h.view { label = "Board", layout = "board", columns = "status" },
  },
}`)
	if err != nil {
		t.Fatal(err)
	}
	return paged{kanban{client: client, project: project, user: &user}, "/w/" + workspace.Slug + "/APP"}
}

func (p paged) stories(t *testing.T, n int, fields func(i int) map[string]any) []*models.WorkItem {
	t.Helper()
	out := make([]*models.WorkItem, n)
	for i := range n {
		var f map[string]any
		if fields != nil {
			f = fields(i)
		}
		out[i] = p.create(t, actions.NewWorkItem{Type: "story", Title: fmt.Sprintf("Story %03d", i), Fields: f})
	}
	return out
}

func idsOf(items []*models.WorkItem) []any {
	out := make([]any, len(items))
	for i, t := range items {
		out[i] = float64(t.ID)
	}
	return out
}

func TestAListSendsAHundredRowsThenTheNextInOrder(t *testing.T) {
	p := newPaged(t)
	items := p.stories(t, 130, nil)
	client := p.client.ActingAs(p.user)

	first := client.Get(p.base+"/views/list").AssertOK().
		AssertProp("paging", map[string]any{"rows": 100, "total": 130}).
		AssertProp("items.0.title", "Story 129").
		AssertProp("items.99.title", "Story 030").
		AssertPropMissing("items.100")
	if len(first.Prop[[]any]("items")) != 100 {
		t.Fatal("want 100 rows")
	}

	client.Get(p.base+"/views/list?after=100").ReloadOnly("items", "paging").AssertOK().
		AssertProp("paging", map[string]any{"rows": 130, "total": 130}).
		AssertProp("items.0.title", "Story 029").
		AssertProp("items.29.title", "Story 000").
		AssertPropMissing("items.30").
		AssertProp("items.29.id", float64(items[0].ID))

	// Returning to the page after a change keeps the rows it held.
	client.Get(p.base+"/views/list?rows=200").AssertOK().
		AssertProp("paging", map[string]any{"rows": 130, "total": 130}).
		AssertProp("items.129.title", "Story 000")
}

func TestASectionSendsFiftyRowsThenItsNext(t *testing.T) {
	p := newPaged(t)
	items := p.stories(t, 150, func(i int) map[string]any {
		if i%3 == 0 {
			return map[string]any{"area": "web", "points": 2}
		}
		return map[string]any{"area": "api", "points": 1}
	})
	var api, web []*models.WorkItem
	for i, t := range items {
		if i%3 == 0 {
			web = append(web, t)
		} else {
			api = append(api, t)
		}
	}
	client := p.client.ActingAs(p.user)

	first := client.Get(p.base+"/views/plan").AssertOK().
		AssertPropMissing("paging").
		AssertPropMissing("section").
		AssertProp("sections.0.label", "API").
		AssertProp("sections.0.count", 100).
		AssertProp("sections.0.sum", 100).
		AssertProp("sections.0.items", idsOf(api[:50])).
		AssertProp("sections.1.label", "Web").
		AssertProp("sections.1.count", 50).
		AssertProp("sections.1.sum", 100).
		AssertProp("sections.1.items", idsOf(web)).
		AssertProp("sections.2.label", "No Area").
		AssertProp("sections.2.count", 0).
		AssertProp("sections.2.items", []any{})
	if len(first.Prop[[]any]("items")) != 100 {
		t.Fatal("want the first 50 of each section")
	}

	client.Get(p.base+"/views/plan?section=0&after=50").ReloadOnly("items", "section").AssertOK().
		AssertProp("section", map[string]any{"section": 0, "items": idsOf(api[50:])}).
		AssertProp("items.0.id", float64(api[50].ID)).
		AssertPropMissing("items.50").
		AssertPropMissing("sections")

	// A row moved into a section takes its place in the section's full order.
	plan := p.base + "/views/plan"
	client.WithoutRedirects().WithHeader("Referer", plan).
		PatchJSON(fmt.Sprintf("%s/items/%d", p.base, items[1].Number), map[string]any{"fields": map[string]any{"area": "web"}, "view": "plan"}).
		AssertRedirect(plan)
	client.Get(plan).AssertOK().
		AssertProp("sections.0.count", 99).
		AssertProp("sections.0.items.0", float64(items[2].ID)).
		AssertProp("sections.1.count", 51).
		AssertProp("sections.1.items.0", float64(items[0].ID)).
		AssertProp("sections.1.items.1", float64(items[1].ID)).
		AssertProp("sections.1.items.2", float64(items[3].ID))
	client.Get(p.base+"/views/plan?section=1&after=50").ReloadOnly("section").AssertOK().
		AssertProp("section.items", idsOf(web[49:]))
}

func TestABoardCellSendsFiftyCardsThenItsNext(t *testing.T) {
	p := newPaged(t)
	items := p.stories(t, 60, nil)
	client := p.client.ActingAs(p.user)

	client.Get(p.base+"/views/board").AssertOK().
		AssertPropMissing("paging").
		AssertProp("board.columns.0.label", "To Do").
		AssertProp("board.cells.0.0.count", 60).
		AssertProp("board.cells.0.0.items", idsOf(items[:50])).
		AssertProp("board.cells.0.1", map[string]any{"items": []any{}, "count": 0}).
		AssertProp("items.49.id", float64(items[49].ID)).
		AssertPropMissing("items.50").
		AssertPropMissing("cell")

	client.Get(p.base+"/views/board?lane=0&column=0&after=50").ReloadOnly("items", "cell").AssertOK().
		AssertProp("cell", map[string]any{"lane": 0, "column": 0, "items": idsOf(items[50:])}).
		AssertProp("items.0.id", float64(items[50].ID)).
		AssertPropMissing("items.10").
		AssertPropMissing("board")
}

func TestADropIntoAPartlyLoadedCellTakesItsPlaceInTheFullOrder(t *testing.T) {
	p := newPaged(t)
	ctx := p.client.Context()
	early := p.create(t, actions.NewWorkItem{Type: "story", Title: "Early"})
	if err := actions.TransitionWorkItem(ctx, p.project, p.user, early, actions.Move{To: "done"}); err != nil {
		t.Fatal(err)
	}
	items := p.stories(t, 60, nil)
	late := items[55]
	if err := actions.TransitionWorkItem(ctx, p.project, p.user, late, actions.Move{To: "done"}); err != nil {
		t.Fatal(err)
	}
	client := p.client.ActingAs(p.user)
	client.Get(p.base+"/views/board").AssertOK().
		AssertProp("board.cells.0.0.count", 59).
		AssertProp("board.cells.0.1.items", idsOf([]*models.WorkItem{early, late}))

	// Each card lands where the server's order puts it among every card of the
	// cell, loaded or not: the first on the first page, the last past it.
	board := p.base + "/views/board"
	moves := client.WithoutRedirects().WithHeader("Referer", board)
	for _, item := range []*models.WorkItem{early, late} {
		moves.Post(fmt.Sprintf("%s/items/%d/moves", p.base, item.Number), url.Values{"to": {"todo"}, "view": {"board"}}).AssertRedirect(board)
	}
	want := append([]*models.WorkItem{early}, items[:49]...)
	client.Get(p.base+"/views/board").AssertOK().
		AssertProp("board.cells.0.0.count", 61).
		AssertProp("board.cells.0.0.items", idsOf(want)).
		AssertProp("board.cells.0.1.count", 0)
	client.Get(p.base+"/views/board?lane=0&column=0&after=50").ReloadOnly("cell").AssertOK().
		AssertProp("cell.items", idsOf(items[49:]))
}

func TestHistorySendsTheLatestFiftyChangesThenOlder(t *testing.T) {
	p := newPaged(t)
	ctx := p.client.Context()
	item := p.create(t, actions.NewWorkItem{Type: "story", Title: "Story"})
	for i := range 55 {
		title := fmt.Sprintf("Story %d", i)
		if err := actions.UpdateWorkItem(ctx, p.project, p.user, item, actions.WorkItemEdit{Title: &title}); err != nil {
			t.Fatal(err)
		}
	}
	client := p.client.ActingAs(p.user)
	page := fmt.Sprintf("%s/items/%d", p.base, item.Number)

	latest := client.Get(page).AssertOK().
		AssertProp("history.older", true).
		AssertProp("history.changes.0.diff.title.new", "Story 54").
		AssertProp("history.changes.49.diff.title.new", "Story 5").
		AssertPropMissing("history.changes.50")
	last := latest.Prop[float64]("history.changes.49.id")

	client.Get(fmt.Sprintf("%s?before=%d", page, int64(last))).ReloadOnly("history").AssertOK().
		AssertProp("history.older", false).
		AssertProp("history.changes.0.diff.title.new", "Story 4").
		AssertProp("history.changes.5.kind", "create").
		AssertPropMissing("history.changes.6")
}
