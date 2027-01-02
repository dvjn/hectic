package feature_test

import (
	"fmt"
	"testing"

	"app/actions"
	"app/database/factories"
	"app/tests"
)

func TestComputedValuesInHeadingsAndOfEachKind(t *testing.T) {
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
local time = require("hectic.time")
return h.project {
  key = "APP",
  name = "App",
  types = { sprint = { label = "Sprint" }, story = { label = "Story" } },
  fields = {
    sprint = f.work_item { label = "Sprint", to = { "sprint" }, types = { "story" } },
    ends_on = f.date { label = "Ends On", types = { "sprint" } },
    review = f.computed { label = "Review", value = function(item) return item.fields.ends_on and item.fields.ends_on + time.days(1) end },
    since = f.computed { label = "Since", value = function(item) return item.created_at end },
    length = f.computed { label = "Length", value = function() return time.hours(36) end },
    looks = f.computed { label = "Looks", value = function() return "2026-12-10" end },
  },
  workflows = {
    default = h.workflow {
      initial = "open",
      statuses = { { "open", label = "Open" }, { "done", label = "Done" } },
      transitions = { { from = "*", to = "*" } },
    },
  },
  views = {
    plan = h.view { label = "Plan", layout = "backlog", query = { type = "story" }, sections = { by = "sprint", show = { "review" } }, show = { "looks" } },
  },
}`)
	if err != nil {
		t.Fatal(err)
	}
	sprint, err := actions.CreateWorkItem(ctx, project, &user, actions.NewWorkItem{Type: "sprint", Title: "Sprint 1", Fields: map[string]any{"ends_on": "2026-12-10"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := actions.CreateWorkItem(ctx, project, &user, actions.NewWorkItem{Type: "story", Title: "Cart"}); err != nil {
		t.Fatal(err)
	}
	base := "/w/" + workspace.Slug + "/APP"
	visit := client.ActingAs(&user)

	visit.Get(base+"/views/plan").AssertOK().
		AssertProp("sections.0.item.fields.review", map[string]any{"kind": "date", "value": "2026-12-11"}).
		AssertProp("items.0.fields.looks", "2026-12-10")

	page := visit.Get(fmt.Sprintf("%s/items/%d", base, sprint.Number)).AssertOK().
		AssertProp("computed.review.value", map[string]any{"kind": "date", "value": "2026-12-11"}).
		AssertProp("computed.length.value", map[string]any{"kind": "duration", "value": 36 * 3600.0}).
		AssertProp("computed.looks.value", "2026-12-10")
	if since := page.Prop[map[string]any]("computed.since.value"); since["kind"] != "time" {
		t.Fatalf("since = %v", since)
	}
}
