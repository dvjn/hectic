package feature_test

import (
	"fmt"
	"testing"

	"app/actions"
	"app/database/factories"
	"app/tests"
)

func TestAWorkItemsPageSendsItsChildrenFiftyAtATime(t *testing.T) {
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
      statuses = { { "todo", label = "To Do" }, { "done", label = "Done" } },
      transitions = { { from = "*", to = "*" } },
    },
  },
  views = { list = h.view { label = "List", layout = "list" } },
}`)
	if err != nil {
		t.Fatal(err)
	}
	epic, err := actions.CreateWorkItem(ctx, project, &user, actions.NewWorkItem{Type: "epic", Title: "Epic"})
	if err != nil {
		t.Fatal(err)
	}
	visit := client.ActingAs(&user)
	page := fmt.Sprintf("/w/%s/APP/items/%d", workspace.Slug, epic.Number)
	visit.Get(page).AssertOK().AssertProp("childItems.total", 0).AssertPropMissing("childItems.items.0")

	for i := range 52 {
		if _, err := actions.CreateWorkItem(ctx, project, &user, actions.NewWorkItem{
			Type: "story", Title: fmt.Sprintf("Story %d", i), ParentID: &epic.ID,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := actions.CreateWorkItem(ctx, project, &user, actions.NewWorkItem{Type: "story", Title: "Elsewhere"}); err != nil {
		t.Fatal(err)
	}

	first := visit.Get(page).AssertOK().
		AssertProp("childItems.total", 52).
		AssertProp("childItems.items.0.key", "APP-2").
		AssertProp("childItems.items.0.status", "todo").
		AssertProp("childItems.items.49.title", "Story 49").
		AssertPropMissing("childItems.items.50")
	last := first.Prop[float64]("childItems.items.49.id")
	visit.Get(fmt.Sprintf("%s?after=%d", page, int64(last))).ReloadOnly("childItems").AssertOK().
		AssertProp("childItems.total", 52).
		AssertProp("childItems.items.0.title", "Story 50").
		AssertProp("childItems.items.1.title", "Story 51").
		AssertPropMissing("childItems.items.2")
}
