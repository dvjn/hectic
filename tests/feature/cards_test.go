package feature_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/models"
)

// A project whose card shows less than its work items hold, and boards with and
// without cards of their own.
const carded = `
local h = require("hectic")
local f = require("hectic.fields")
local q = require("hectic.query")
return h.project {
  key = "CARD",
  name = "Cards",
  types = { epic = { label = "Epic", children = { "task" } }, task = { label = "Task" } },
  fields = {
    area = f.select { label = "Area", options = { { "web", label = "Web" } } },
    points = f.number { label = "Points" },
    owner = f.user { label = "Owner" },
    watchers = f.user { label = "Watchers", multiple = true },
    secret = f.text { label = "Secret" },
    double = f.computed { label = "Double", value = function(item) return item.fields.points and item.fields.points * 2 end },
    unasked = f.computed { label = "Unasked", value = function(item) return item.fields.secret end },
  },
  workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = { { "todo", label = "To Do" }, { "doing", label = "Doing" }, { "done", label = "Done" } },
      transitions = { { from = "*", to = "*" } },
    },
  },
  card = h.card { h.row { "key", "status" }, "title", h.text { "description", lines = 1 }, h.divider, h.row { h.chip { "double", label = true }, "area" } },
  views = {
    all = h.view { label = "All", layout = "list" },
    board = h.view { label = "Board", layout = "board", columns = "status", swimlanes = "watchers" },
    shows = h.view { label = "Shows", layout = "board", columns = "status", show = { "points" } },
    own = h.view {
      label = "Own",
      layout = "board",
      columns = {
        { label = "Next", where = { status = "todo", area = q.none } },
        { label = "Web", where = { status = { "todo", "doing" }, area = "web", tags = "x" } },
      },
      swimlanes = "owner",
      card = h.card { "title", "unasked" },
    },
  },
}`

type cards struct {
	paged
	item *models.WorkItem
}

func newCards(t *testing.T) cards {
	t.Helper()
	b := newConfigured(t, carded)
	item, err := actions.CreateWorkItem(b.client.Context(), b.project, b.user, actions.NewWorkItem{
		Type: "task", Title: "Cart", Description: strings.Repeat("Long. ", 100), Tags: []string{"x"},
		Fields: map[string]any{"area": "web", "points": 3, "owner": b.user.ID, "secret": "shh"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return cards{b, item}
}

func fieldsOf(fields any) string {
	return fmt.Sprint(slices.Sorted(maps.Keys(fields.(map[string]any))))
}

func TestWhichCardABoardGets(t *testing.T) {
	c := newCards(t)
	client := c.client.ActingAs(c.user)
	projects := []any{
		[]any{map[string]any{"name": "key"}, map[string]any{"name": "status"}},
		[]any{map[string]any{"name": "title"}},
		[]any{map[string]any{"name": "description", "lines": 1.0}},
		[]any{},
		[]any{map[string]any{"name": "double", "chip": true, "label": true}, map[string]any{"name": "area"}},
	}
	client.Get(c.base+"/views/board").AssertOK().
		AssertProp("view.card", projects).
		AssertProp("view.previews", false).
		AssertProp("items.0.fields.double", 6.0).
		AssertPropMissing("items.0.fields.unasked")
	client.Get(c.base+"/views/own").AssertOK().
		AssertProp("card", projects).
		AssertProp("view.card", []any{[]any{map[string]any{"name": "title"}}, []any{map[string]any{"name": "unasked"}}}).
		AssertProp("view.previews", true).
		AssertProp("items.0.fields.unasked", "shh").
		AssertPropMissing("items.0.fields.double")
	client.Get(c.base+"/views/shows").AssertOK().
		AssertProp("view.card", []any{}).
		AssertProp("view.previews", true).
		AssertProp("view.show", []any{"points"}).
		AssertPropMissing("items.0.fields.double")
	client.Get(c.base+"/views/all").AssertOK().AssertProp("card", projects).AssertPropMissing("view.card")
	client.Get(c.base+"/items/"+c.item.Key()).AssertOK().AssertProp("card", projects)
}

func TestACardLeavesOutWhatItsGroupsSay(t *testing.T) {
	c := newCards(t)
	client := c.client.ActingAs(c.user)
	// Someone in a lane of many watchers may not be the only one.
	client.Get(c.base+"/views/board").
		AssertProp("board.columns.0.says", []any{"status"}).
		AssertPropMissing("board.lanes.0.says")
	client.Get(c.base+"/views/own").
		AssertProp("board.columns.0.says", []any{"area", "status"}).
		AssertProp("board.columns.1.says", []any{"area"}).
		AssertProp("board.lanes.0.says", []any{"owner"})
	client.Get(c.base + "/views/shows").AssertPropMissing("board.columns.0.says")
}

func TestAPreviewGetsWhatTheProjectsCardShows(t *testing.T) {
	c := newCards(t)
	page := c.base + "/views/own?preview=" + c.item.Key()
	res := c.client.ActingAs(c.user).Get(page).ReloadOnly("preview").
		AssertProp("preview.title", "Cart").
		AssertProp("preview.status", "todo").
		AssertProp("preview.fields.double", 6.0).
		AssertProp("preview.fields.area", "web").
		AssertProp("preview.tags", []any{})
	if got := fieldsOf(res.Prop[any]("preview.fields")); got != "[area double]" {
		t.Fatalf("a preview gets %s", got)
	}
	if got := res.Prop[string]("preview.description"); len(got) != 75 {
		t.Fatalf("a line's preview gets %d characters", len(got))
	}

	empty, err := actions.CreateWorkItem(c.client.Context(), c.project, c.user, actions.NewWorkItem{Type: "task", Title: "Bare"})
	if err != nil {
		t.Fatal(err)
	}
	c.client.ActingAs(c.user).Get(c.base+"/views/own?preview="+empty.Key()).ReloadOnly("preview").
		AssertProp("preview.description", nil).
		AssertProp("preview.fields", map[string]any{"double": nil})
}

func TestAViewerSeesTheProjectsCards(t *testing.T) {
	c := newCards(t)
	viewer := c.client.Create(factories.User)
	ctx := c.client.Context()
	workspace, err := model.Find[models.Workspace](ctx, c.project.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if err := actions.AddMember(ctx, &workspace, viewer.ID, models.Member); err != nil {
		t.Fatal(err)
	}
	if err := actions.SetProjectRole(ctx, c.project, viewer.ID, models.Viewer); err != nil {
		t.Fatal(err)
	}
	c.client.ActingAs(&viewer).Get(c.base+"/views/board").AssertOK().
		AssertProp("role", "viewer").
		AssertProp("items.0.fields.double", 6.0).
		AssertProp("board.columns.0.says", []any{"status"})
	c.client.ActingAs(&viewer).Get(c.base+"/views/own?preview="+c.item.Key()).ReloadOnly("preview").
		AssertProp("preview.fields.double", 6.0)
}
