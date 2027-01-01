package feature_test

import (
	"fmt"
	"math/rand/v2"
	"net/url"
	"slices"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

// newOrdered is a project with a backlog of open stories, a backlog in
// sections by area, a list and a board by status.
func newOrdered(t *testing.T) paged {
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
    plan = h.view { label = "Plan", layout = "backlog", query = { status = "todo" } },
    areas = h.view { label = "Areas", layout = "backlog", sections = "area" },
    list = h.view { label = "List", layout = "list" },
    board = h.view { label = "Board", layout = "board", columns = "status" },
  },
}`)
	if err != nil {
		t.Fatal(err)
	}
	return paged{kanban{client: client, project: project, user: &user}, "/w/" + workspace.Slug + "/APP"}
}

// ordered is the titles a view shows at url, in its order.
func (p paged) ordered(t *testing.T, url string) string {
	t.Helper()
	res := p.client.ActingAs(p.user).Get(p.base + url).AssertOK()
	return fmt.Sprint(titlesOf(t, res.Prop[[]any]("items")))
}

// place moves item in view to after (or, with after nil, before before).
func (p paged) place(t *testing.T, view string, item *models.WorkItem, after, before *models.WorkItem) *webtest.Response {
	t.Helper()
	body := map[string]any{"view": view}
	if after != nil {
		body["after"] = after.ID
	}
	if before != nil {
		body["before"] = before.ID
	}
	return p.client.ActingAs(p.user).PutJSON(fmt.Sprintf("%s/items/%d/position", p.base, item.Number), body)
}

func TestABacklogKeepsTheOrderWorkItemsAreMovedInto(t *testing.T) {
	p := newOrdered(t)
	s := p.stories(t, 4, nil)
	if got := p.ordered(t, "/views/plan"); got != "[Story 000 Story 001 Story 002 Story 003]" {
		t.Fatalf("before any move = %s", got)
	}

	p.place(t, "plan", s[3], nil, s[0]).AssertValid()
	p.place(t, "plan", s[0], s[2], nil).AssertValid()
	if got := p.ordered(t, "/views/plan"); got != "[Story 003 Story 001 Story 002 Story 000]" {
		t.Fatalf("after moves = %s", got)
	}

	p.create(t, actions.NewWorkItem{Type: "story", Title: "New"})
	if got := p.ordered(t, "/views/plan"); got != "[Story 003 Story 001 Story 002 Story 000 New]" {
		t.Fatalf("a new work item joins the bottom: %s", got)
	}
	if got := p.ordered(t, "/views/areas"); got != "[Story 000 Story 001 Story 002 Story 003 New]" {
		t.Fatalf("another backlog keeps its own order: %s", got)
	}
	if got := p.ordered(t, "/views/list"); got != "[Story 000 Story 001 Story 002 Story 003 New]" {
		t.Fatalf("a list keeps creation order: %s", got)
	}
}

func TestABacklogFollowsAnyRunOfMoves(t *testing.T) {
	p := newOrdered(t)
	s := p.stories(t, 30, nil)
	want := slices.Clone(s)
	rng := rand.New(rand.NewPCG(1, 2))
	for range 200 {
		item := want[rng.IntN(len(want))]
		rest := slices.DeleteFunc(slices.Clone(want), func(w *models.WorkItem) bool { return w == item })
		at := rng.IntN(len(rest) + 1)
		// Moves to the ends come often, where ranks would grow fastest.
		switch rng.IntN(4) {
		case 0:
			at = 0
		case 1:
			at = len(rest)
		}
		if at == 0 {
			p.place(t, "plan", item, nil, rest[0]).AssertValid()
		} else {
			p.place(t, "plan", item, rest[at-1], nil).AssertValid()
		}
		want = slices.Insert(rest, at, item)
	}

	res := p.client.ActingAs(p.user).Get(p.base + "/views/plan").AssertOK()
	got := []any{}
	for _, it := range res.Prop[[]any]("items") {
		got = append(got, it.(map[string]any)["id"])
	}
	if fmt.Sprint(got) != fmt.Sprint(idsOf(want)) {
		t.Fatalf("order = %v, want %v", got, idsOf(want))
	}
	longest, err := db.SelectOne[int](p.client.Context(), "select max(length(rank)) from view_positions")
	if err != nil {
		t.Fatal(err)
	}
	if longest > 12 {
		t.Fatalf("ranks grew to %d characters", longest)
	}
}

func TestAMoveInANarrowedBacklogKeepsTheWholeOrder(t *testing.T) {
	p := newOrdered(t)
	s := p.stories(t, 4, func(i int) map[string]any { return map[string]any{"area": []string{"api", "web"}[i%2]} })

	// Narrowed to web, 003 goes right before 001, ahead of 002, which the bar hides.
	p.place(t, "areas", s[3], nil, s[1]).AssertValid()
	if got := p.ordered(t, "/views/areas"); got != "[Story 000 Story 003 Story 001 Story 002]" {
		t.Fatalf("areas = %s", got)
	}
	if got := p.ordered(t, "/views/areas?"+url.Values{"area": {"web"}}.Encode()); got != "[Story 003 Story 001]" {
		t.Fatalf("narrowed = %s", got)
	}
}

func TestAWorkItemOutsideABacklogCantMoveInIt(t *testing.T) {
	p := newOrdered(t)
	s := p.stories(t, 3, nil)
	if err := actions.TransitionWorkItem(p.client.Context(), p.project, p.user, s[2], actions.Move{To: "done"}); err != nil {
		t.Fatal(err)
	}

	p.place(t, "plan", s[2], s[0], nil).AssertInvalid("item")
	p.place(t, "plan", s[0], s[2], nil).AssertInvalid("after")
	p.place(t, "plan", s[0], nil, s[2]).AssertInvalid("before")
	p.place(t, "plan", s[0], nil, nil).AssertInvalid("after")
	p.place(t, "list", s[0], s[1], nil).AssertInvalid("view")
	p.place(t, "nope", s[0], s[1], nil).AssertInvalid("view")
}

func TestAWorkItemComingBackToABacklogTakesItsPlace(t *testing.T) {
	p := newOrdered(t)
	s := p.stories(t, 3, nil)
	p.place(t, "plan", s[2], nil, s[0]).AssertValid()
	ctx := p.client.Context()
	if err := actions.TransitionWorkItem(ctx, p.project, p.user, s[2], actions.Move{To: "done"}); err != nil {
		t.Fatal(err)
	}
	if err := actions.TransitionWorkItem(ctx, p.project, p.user, s[2], actions.Move{To: "todo"}); err != nil {
		t.Fatal(err)
	}
	if got := p.ordered(t, "/views/plan"); got != "[Story 002 Story 000 Story 001]" {
		t.Fatalf("plan = %s", got)
	}
}

func TestViewersCantMoveWorkItemsInABacklog(t *testing.T) {
	p := newOrdered(t)
	s := p.stories(t, 2, nil)
	ctx := p.client.Context()
	viewer := p.client.Create(factories.User)
	workspace, err := model.Find[models.Workspace](ctx, p.project.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if err := actions.AddMember(ctx, &workspace, viewer.ID, models.Member); err != nil {
		t.Fatal(err)
	}
	p.client.ActingAs(p.user).Put(p.base+"/members/"+id(viewer), url.Values{"role": {"viewer"}}).AssertValid()

	p.client.ActingAs(&viewer).
		PutJSON(fmt.Sprintf("%s/items/%d/position", p.base, s[1].Number), map[string]any{"view": "plan", "before": s[0].ID}).
		AssertForbidden()
	if got := p.ordered(t, "/views/plan"); got != "[Story 000 Story 001]" {
		t.Fatalf("plan = %s", got)
	}
}

// cell is the titles in a board's cell, in order.
func (p paged) cell(t *testing.T, column int) string {
	t.Helper()
	res := p.client.ActingAs(p.user).Get(p.base + "/views/board").AssertOK()
	titles := map[float64]string{}
	for _, it := range res.Prop[[]any]("items") {
		m := it.(map[string]any)
		titles[m["id"].(float64)] = m["title"].(string)
	}
	var out []string
	for _, id := range res.Prop[[]any](fmt.Sprintf("board.cells.0.%d.items", column)) {
		out = append(out, titles[id.(float64)])
	}
	return fmt.Sprint(out)
}

func TestABoardKeepsTheOrderCardsAreMovedIntoInEachColumn(t *testing.T) {
	p := newOrdered(t)
	s := p.stories(t, 3, nil)
	p.place(t, "board", s[2], nil, s[0]).AssertValid()
	if got := p.cell(t, 0); got != "[Story 002 Story 000 Story 001]" {
		t.Fatalf("to do = %s", got)
	}
}

func TestADropInAnotherColumnLandsWhereItWasDropped(t *testing.T) {
	p := newOrdered(t)
	s := p.stories(t, 4, nil)
	client := p.client.ActingAs(p.user)
	for _, item := range s[:2] {
		client.PostJSON(fmt.Sprintf("%s/items/%d/moves", p.base, item.Number), map[string]any{"to": "done", "view": "board"}).AssertValid()
	}
	if got := p.cell(t, 1); got != "[Story 000 Story 001]" {
		t.Fatalf("done = %s", got)
	}

	client.PostJSON(fmt.Sprintf("%s/items/%d/moves", p.base, s[3].Number),
		map[string]any{"to": "done", "view": "board", "before": s[0].ID}).AssertValid()
	client.PostJSON(fmt.Sprintf("%s/items/%d/moves", p.base, s[2].Number),
		map[string]any{"to": "done", "view": "board", "after": s[3].ID}).AssertValid()
	if got := p.cell(t, 1); got != "[Story 003 Story 002 Story 000 Story 001]" {
		t.Fatalf("done = %s", got)
	}
}

func TestADropInAnotherSectionLandsWhereItWasDropped(t *testing.T) {
	p := newOrdered(t)
	s := p.stories(t, 3, func(i int) map[string]any { return map[string]any{"area": []string{"api", "web", "web"}[i]} })
	p.client.ActingAs(p.user).PatchJSON(fmt.Sprintf("%s/items/%d", p.base, s[0].Number),
		map[string]any{"fields": map[string]any{"area": "web"}, "view": "areas", "after": s[1].ID}).AssertValid()
	if got := p.ordered(t, "/views/areas"); got != "[Story 001 Story 000 Story 002]" {
		t.Fatalf("areas = %s", got)
	}
}

func TestADropThatLeavesTheViewStillSaves(t *testing.T) {
	p := newOrdered(t)
	s := p.stories(t, 2, nil)
	p.client.ActingAs(p.user).PostJSON(fmt.Sprintf("%s/items/%d/moves", p.base, s[1].Number),
		map[string]any{"to": "done", "view": "plan", "before": s[0].ID}).AssertValid()
	if got := p.ordered(t, "/views/plan"); got != "[Story 000]" {
		t.Fatalf("plan = %s", got)
	}
}

func TestADropInAnotherColumnAndSwimlaneTakesTheLanesParent(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)
	workspace, err := actions.CreateWorkspace(ctx, &user, "Team")
	if err != nil {
		t.Fatal(err)
	}
	project, err := actions.CreateProject(ctx, workspace, &user, `
local h = require("hectic")
return h.project {
  key = "APP",
  name = "App",
  types = { epic = { label = "Epic", children = { "story" } }, story = { label = "Story" } },
  workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = { { "todo", label = "To Do" }, { "doing", label = "Doing" }, { "done", label = "Done" } },
      transitions = { { from = "*", to = "*" } },
    },
  },
  views = {
    board = h.view { label = "Board", layout = "board", query = { type = "story" }, columns = "status", swimlanes = "parent" },
  },
}`)
	if err != nil {
		t.Fatal(err)
	}
	create := func(in actions.NewWorkItem) *models.WorkItem {
		t.Helper()
		item, err := actions.CreateWorkItem(ctx, project, &user, in)
		if err != nil {
			t.Fatal(err)
		}
		return item
	}
	first := create(actions.NewWorkItem{Type: "epic", Title: "First"})
	second := create(actions.NewWorkItem{Type: "epic", Title: "Second"})
	story := create(actions.NewWorkItem{Type: "story", Title: "Story", ParentID: &first.ID})
	base := "/w/" + workspace.Slug + "/APP"
	moves := fmt.Sprintf("%s/items/%d/moves", base, story.Number)
	now := func() models.WorkItem {
		t.Helper()
		item, err := model.Find[models.WorkItem](ctx, story.ID)
		if err != nil {
			t.Fatal(err)
		}
		return item
	}
	visit := client.ActingAs(&user)

	visit.PostJSON(moves, map[string]any{"to": "doing", "view": "board", "parent_id": second.ID}).AssertValid()
	if got := now(); got.Status != "doing" || got.ParentID == nil || *got.ParentID != second.ID {
		t.Fatalf("after the drop: %s under %v", got.Status, got.ParentID)
	}

	visit.PostJSON(moves, map[string]any{"to": "done", "view": "board", "parent_id": story.ID}).AssertInvalid("parent")
	if got := now(); got.Status != "doing" {
		t.Fatalf("a refused parent still moved it to %s", got.Status)
	}

	lanes := visit.Get(base + "/views/board").AssertOK().Prop[[]any]("board.lanes")
	none := lanes[len(lanes)-1].(map[string]any)
	drop, _ := none["drop"].(map[string]any)
	if parent, sets := drop["parent_id"]; none["label"] != "No Parent" || !sets || parent != nil {
		t.Fatalf("the last lane = %v, want No Parent, removing the parent", none)
	}

	visit.PostJSON(moves, map[string]any{"to": "done", "view": "board", "remove_parent": true}).AssertValid()
	if got := now(); got.Status != "done" || got.ParentID != nil {
		t.Fatalf("after dropping in No Parent: %s under %v", got.Status, got.ParentID)
	}
}
