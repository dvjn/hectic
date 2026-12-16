package feature_test

import (
	"fmt"
	"testing"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

// newFiltered is a project whose views have filters: a list of open and done
// stories, and a board by status whose filters narrow it by area.
func newFiltered(t *testing.T) paged {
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
    list = h.view {
      label = "List",
      layout = "list",
      sort = { "title" },
      filters = {
        { "open", label = "Open", where = { status = "todo" } },
        { "done", label = "Done", where = { status = "done" } },
        { "all", label = "All" },
      },
    },
    board = h.view {
      label = "Board",
      layout = "board",
      columns = "status",
      filters = {
        { "web", label = "Web", where = { area = "web" } },
        { "todo", label = "To Do", where = { status = "todo" } },
        { "all", label = "All" },
      },
    },
    plain = h.view { label = "Plain", layout = "list" },
  },
}`)
	if err != nil {
		t.Fatal(err)
	}
	return paged{kanban{client: client, project: project, user: &user}, "/w/" + workspace.Slug + "/APP"}
}

func titlesOf(t *testing.T, items []any) []string {
	t.Helper()
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.(map[string]any)["title"].(string)
	}
	return out
}

func TestAViewOpensOnItsFirstFilter(t *testing.T) {
	p := newFiltered(t)
	p.create(t, actions.NewWorkItem{Type: "story", Title: "Todo"})
	done := p.create(t, actions.NewWorkItem{Type: "story", Title: "Done"})
	if err := actions.TransitionWorkItem(p.client.Context(), p.project, p.user, done, actions.Move{To: "done"}); err != nil {
		t.Fatal(err)
	}
	client := p.client.ActingAs(p.user)

	res := client.Get(p.base+"/views/list").AssertOK().
		AssertProp("view.filter", "open").
		AssertProp("view.filters", []any{
			map[string]any{"name": "open", "label": "Open"},
			map[string]any{"name": "done", "label": "Done"},
			map[string]any{"name": "all", "label": "All"},
		}).
		AssertProp("paging", map[string]any{"rows": 1, "total": 1})
	if got := fmt.Sprint(titlesOf(t, res.Prop[[]any]("items"))); got != "[Todo]" {
		t.Fatalf("open = %s", got)
	}

	res = client.Get(p.base+"/views/list?filter=done").AssertOK().AssertProp("view.filter", "done")
	if got := fmt.Sprint(titlesOf(t, res.Prop[[]any]("items"))); got != "[Done]" {
		t.Fatalf("done = %s", got)
	}
	res = client.Get(p.base+"/views/list?filter=all").AssertOK().AssertProp("view.filter", "all")
	if got := fmt.Sprint(titlesOf(t, res.Prop[[]any]("items"))); got != "[Done Todo]" {
		t.Fatalf("all = %s", got)
	}
}

func TestAnUnknownFilterIsNotFound(t *testing.T) {
	p := newFiltered(t)
	client := p.client.ActingAs(p.user)
	client.Get(p.base + "/views/list?filter=nope").AssertNotFound()
	client.Get(p.base + "/views/plain?filter=all").AssertNotFound()
	client.Get(p.base + "/views/plain").AssertOK().
		AssertPropMissing("view.filters").
		AssertPropMissing("view.filter")
}

func TestABoardFilterKeepsItsColumns(t *testing.T) {
	p := newFiltered(t)
	web := p.create(t, actions.NewWorkItem{Type: "story", Title: "Web", Fields: map[string]any{"area": "web"}})
	webDone := p.create(t, actions.NewWorkItem{Type: "story", Title: "Web Done", Fields: map[string]any{"area": "web"}})
	if err := actions.TransitionWorkItem(p.client.Context(), p.project, p.user, webDone, actions.Move{To: "done"}); err != nil {
		t.Fatal(err)
	}
	api := p.create(t, actions.NewWorkItem{Type: "story", Title: "API", Fields: map[string]any{"area": "api"}})
	client := p.client.ActingAs(p.user)

	client.Get(p.base+"/views/board").AssertOK().
		AssertProp("view.filter", "web").
		AssertProp("board.columns.0.label", "To Do").
		AssertProp("board.columns.0.statuses", []any{"todo"}).
		AssertProp("board.columns.1.label", "Done").
		AssertProp("board.cells.0.0.items", idsOf([]*models.WorkItem{web})).
		AssertProp("board.cells.0.1.items", idsOf([]*models.WorkItem{webDone}))
	client.Get(p.base+"/views/board?filter=all").AssertOK().
		AssertProp("board.cells.0.0.items", idsOf([]*models.WorkItem{web, api})).
		AssertProp("board.cells.0.1.count", 1)
	// A filter by status leaves the other statuses' columns in place, empty.
	client.Get(p.base+"/views/board?filter=todo").AssertOK().
		AssertProp("board.columns.1.label", "Done").
		AssertProp("board.cells.0.0.count", 2).
		AssertProp("board.cells.0.1.count", 0)
}

func TestPagingKeepsToTheFilter(t *testing.T) {
	p := newFiltered(t)
	items := p.stories(t, 130, nil)
	for _, item := range items[:20] {
		if err := actions.TransitionWorkItem(p.client.Context(), p.project, p.user, item, actions.Move{To: "done"}); err != nil {
			t.Fatal(err)
		}
	}
	client := p.client.ActingAs(p.user)

	client.Get(p.base+"/views/list").AssertOK().
		AssertProp("paging", map[string]any{"rows": 100, "total": 110}).
		AssertProp("items.0.title", "Story 020")
	client.Get(p.base+"/views/list?after=100").ReloadOnly("items", "paging").AssertOK().
		AssertProp("paging", map[string]any{"rows": 110, "total": 110}).
		AssertProp("items.0.title", "Story 120").
		AssertPropMissing("items.10")
	client.Get(p.base+"/views/list?filter=all&after=100").ReloadOnly("items", "paging").AssertOK().
		AssertProp("paging", map[string]any{"rows": 130, "total": 130}).
		AssertProp("items.0.title", "Story 100")
	client.Get(p.base+"/views/list?filter=done&rows=200").AssertOK().
		AssertProp("paging", map[string]any{"rows": 20, "total": 20})

	board := p.stories(t, 60, func(int) map[string]any { return map[string]any{"area": "web"} })
	client.Get(p.base+"/views/board?lane=0&column=0&after=50").ReloadOnly("items", "cell").AssertOK().
		AssertProp("cell.items", idsOf(board[50:]))
}
