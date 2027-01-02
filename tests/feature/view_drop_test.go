package feature_test

import (
	"testing"

	"app/actions"
	"app/database/factories"
	"app/tests"
)

func TestADeclaredColumnsDropSetsTagsAndParent(t *testing.T) {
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
local q = require("hectic.query")
return h.project {
  key = "APP",
  name = "App",
  types = { epic = { label = "Epic", children = { "story" } }, story = { label = "Story" } },
  fields = { points = f.number { label = "Points" } },
  workflows = {
    default = h.workflow { initial = "todo", statuses = { { "todo", label = "To Do" } }, transitions = {} },
  },
  views = {
    board = h.view {
      label = "Board",
      layout = "board",
      columns = {
        { label = "Checkout", where = { parent = "APP-1" }, drop = { tags = { "shop" }, parent = "APP-1", fields = { points = 3 } } },
        { label = "Gone", where = { tags = "gone" }, drop = { tags = "gone", parent = "APP-99" } },
        { label = "Loose", where = { parent = q.none }, drop = { tags = q.none, parent = q.none } },
      },
    },
  },
}`)
	if err != nil {
		t.Fatal(err)
	}
	epic, err := actions.CreateWorkItem(ctx, project, &user, actions.NewWorkItem{Type: "epic", Title: "Checkout"})
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&user).Get("/w/"+workspace.Slug+"/APP/views/board").AssertOK().
		AssertProp("board.columns.0.drop", map[string]any{
			"tags": []any{"shop"}, "fields": map[string]any{"points": 3.0}, "parent_id": float64(epic.ID),
			"parent": map[string]any{"id": float64(epic.ID), "key": "APP-1", "title": "Checkout", "type": "epic"},
		}).
		// A parent that isn't there is refused on the drop, rather than left out.
		AssertProp("board.columns.1.drop", map[string]any{"tags": []any{"gone"}, "parent_id": 0.0}).
		AssertProp("board.columns.2.drop", map[string]any{"tags": []any{}, "parent_id": nil})
}
