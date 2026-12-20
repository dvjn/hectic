package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestTimedMovesFollowDates(t *testing.T) {
	client := tests.New(t)
	client.TravelTo(time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)) // a Monday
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
  types = { sprint = { label = "Sprint" } },
  fields = {
    starts_on = f.date { label = "Starts" },
    ends_on = f.date { label = "Ends" },
    goal = f.text { label = "Goal" },
  },
  workflows = {
    default = h.workflow {
      initial = "planned",
      statuses = { { "planned", label = "Planned" }, { "active", label = "Active" }, { "done", label = "Done" } },
      transitions = {
        { from = "planned", to = "active", requires = { "goal" } },
        { from = "active", to = "done" },
      },
    },
  },
  automations = {
    h.timed {
      name = "Sprint Dates",
      types = { "sprint" },
      moves = {
        { field = "ends_on", after = true, from = "active", to = "done" },
        { field = "starts_on", from = "planned", to = "active" },
      },
    },
  },
}`)
	if err != nil {
		t.Fatal(err)
	}
	k := kanban{client: client, project: project, user: &user}
	past := k.create(t, actions.NewWorkItem{Type: "sprint", Title: "Past", Fields: map[string]any{"starts_on": "2026-12-21", "ends_on": "2027-01-01", "goal": "Old"}})
	now := k.create(t, actions.NewWorkItem{Type: "sprint", Title: "Now", Fields: map[string]any{"starts_on": "2027-01-04", "ends_on": "2027-01-15"}})
	later := k.create(t, actions.NewWorkItem{Type: "sprint", Title: "Later", Fields: map[string]any{"starts_on": "2027-01-18", "ends_on": "2027-01-29", "goal": "Next"}})

	pass := func() {
		t.Helper()
		if err := actions.RunSchedule(ctx); err != nil {
			t.Fatal(err)
		}
	}
	status := func(item *models.WorkItem) string {
		t.Helper()
		got, err := model.Find[models.WorkItem](ctx, item.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got.Status
	}

	pass() // a new job counts from now
	client.TravelTo(time.Date(2027, 1, 4, 9, 1, 0, 0, time.UTC))
	pass()
	// The past sprint caught up through both moves; Now waits for a goal.
	if got := []string{status(past), status(now), status(later)}; got[0] != "done" || got[1] != "planned" || got[2] != "planned" {
		t.Fatalf("first pass: %v", got)
	}

	if err := actions.UpdateWorkItem(ctx, project, &user, now, actions.WorkItemEdit{Fields: map[string]any{"goal": "Checkout"}}); err != nil {
		t.Fatal(err)
	}
	client.TravelTo(time.Date(2027, 1, 4, 9, 2, 0, 0, time.UTC))
	pass()
	if got := status(now); got != "active" {
		t.Fatalf("with a goal: %s", got)
	}
	started, err := model.Query[models.WorkItemChange]().WhereEq("work_item_id", now.ID).WhereEq("to_status", "active").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if started.ActorID != nil || started.Source.V.Kind != "job" || started.Source.V.Name != "Sprint Dates" {
		t.Fatalf("started by %v, %+v", started.ActorID, started.Source.V)
	}

	client.TravelTo(time.Date(2027, 1, 18, 0, 1, 0, 0, time.UTC))
	pass()
	if got := []string{status(now), status(later)}; got[0] != "done" || got[1] != "active" {
		t.Fatalf("next sprint: %v", got)
	}
}

func TestJobsRunOncePerTimeTheyComeDue(t *testing.T) {
	client := tests.New(t)
	client.TravelTo(time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC))
	ctx := client.Context()
	user := client.Create(factories.User)
	workspace, err := actions.CreateWorkspace(ctx, &user, "Team")
	if err != nil {
		t.Fatal(err)
	}
	project, err := actions.CreateProject(ctx, workspace, &user, `
local h = require("hectic")
local work_items = require("hectic.work_items")
return h.project {
  key = "APP",
  name = "App",
  types = { task = { label = "Task" } },
  workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = { { "todo", label = "To Do" }, { "done", label = "Done" } },
      transitions = { { from = "*", to = "*" } },
    },
  },
  automations = {
    h.schedule { name = "Hook", when = "daily 10:00", run = function()
      work_items.create { type = "task", title = "Standup" }
    end },
  },
}`)
	if err != nil {
		t.Fatal(err)
	}
	count := func() int64 {
		t.Helper()
		n, err := model.Query[models.WorkItem]().WhereEq("project_id", project.ID).Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return int64(n)
	}
	pass := func(at time.Time) {
		t.Helper()
		client.TravelTo(at)
		if err := actions.RunSchedule(ctx); err != nil {
			t.Fatal(err)
		}
	}

	pass(time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)) // first seen: counts from now
	pass(time.Date(2027, 1, 4, 9, 59, 0, 0, time.UTC))
	if n := count(); n != 0 {
		t.Fatalf("before 10:00: %d", n)
	}
	pass(time.Date(2027, 1, 4, 10, 0, 0, 0, time.UTC))
	pass(time.Date(2027, 1, 4, 10, 1, 0, 0, time.UTC))
	if n := count(); n != 1 {
		t.Fatalf("at 10:00, once: %d", n)
	}
	pass(time.Date(2027, 1, 8, 12, 0, 0, 0, time.UTC)) // down for days: runs once on return
	if n := count(); n != 2 {
		t.Fatalf("after downtime: %d", n)
	}
}

func TestBacklogSectionsByAWorkItemField(t *testing.T) {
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
  types = { story = { label = "Story" }, sprint = { label = "Sprint", workflow = "sprint", key = "SPRINT" } },
  fields = {
    sprint = f.work_item { label = "Sprint", to = { "sprint" }, types = { "story" } },
    goal = f.text { label = "Goal", types = { "sprint" } },
  },
  workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = { { "todo", label = "To Do" }, { "done", label = "Done" } },
      transitions = { { from = "*", to = "*" } },
    },
    sprint = h.workflow {
      initial = "planned",
      statuses = { { "planned", label = "Planned" }, { "active", label = "Active" }, { "done", label = "Done" } },
      transitions = { { from = "planned", to = "active" }, { from = "active", to = "done" } },
    },
  },
  views = {
    plan = h.view {
      label = "Plan",
      layout = "backlog",
      query = { type = "story" },
      sections = { by = "sprint", show = { "status", "goal" } },
      new = { "sprint", "story" },
    },
  },
}`)
	if err != nil {
		t.Fatal(err)
	}
	k := kanban{client: client, project: project, user: &user}
	over := k.create(t, actions.NewWorkItem{Type: "sprint", Title: "Over"})
	if err := actions.TransitionWorkItem(ctx, project, &user, over, actions.Move{To: "active"}); err != nil {
		t.Fatal(err)
	}
	if err := actions.TransitionWorkItem(ctx, project, &user, over, actions.Move{To: "done"}); err != nil {
		t.Fatal(err)
	}
	k.create(t, actions.NewWorkItem{Type: "sprint", Title: "Finished and empty"}) // planned, so offered
	next := k.create(t, actions.NewWorkItem{Type: "sprint", Title: "Next", Fields: map[string]any{"goal": "Checkout"}})
	carried := k.create(t, actions.NewWorkItem{Type: "story", Title: "Carried", Fields: map[string]any{"sprint": over.ID}})
	planned := k.create(t, actions.NewWorkItem{Type: "story", Title: "Planned", Fields: map[string]any{"sprint": next.ID}})
	loose := k.create(t, actions.NewWorkItem{Type: "story", Title: "Loose"})
	workspaceRow, err := model.Find[models.Workspace](ctx, project.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&user).Get("/w/"+workspaceRow.Slug+"/APP/views/plan").
		AssertOK().
		AssertProp("view.new", []any{"sprint", "story"}).
		AssertProp("view.sectionShow", []any{"status", "goal"}).
		AssertProp("sections.0.label", "Over").
		AssertProp("sections.0.items", []any{float64(carried.ID)}).
		AssertProp("sections.1.label", "Finished and empty").
		AssertProp("sections.2.label", "Next").
		AssertProp("sections.2.item.fields.goal", "Checkout").
		AssertProp("sections.2.drop.fields.sprint", float64(next.ID)).
		AssertProp("sections.2.items", []any{float64(planned.ID)}).
		AssertProp("sections.3.label", "No Sprint").
		AssertProp("sections.3.items", []any{float64(loose.ID)}).
		AssertPropMissing("sections.4")
}

func TestStatusColumnsAreTheViewTypesStatuses(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)
	workspace, err := actions.CreateWorkspace(ctx, &user, "Team")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := actions.CreateProject(ctx, workspace, &user, `
local h = require("hectic")
return h.project {
  key = "APP",
  name = "App",
  types = { story = { label = "Story" }, sprint = { label = "Sprint", workflow = "sprint" } },
  workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = { { "todo", label = "To Do" }, { "done", label = "Done" } },
      transitions = { { from = "*", to = "*" } },
    },
    sprint = h.workflow {
      initial = "planned",
      statuses = { { "planned", label = "Planned" }, { "active", label = "Active" }, { "done", label = "Done" } },
      transitions = { { from = "planned", to = "active" }, { from = "active", to = "done" } },
    },
  },
  views = {
    stories = h.view { label = "Stories", layout = "board", query = { type = "story" }, columns = "status" },
    all = h.view { label = "All", layout = "board", columns = "status" },
  },
}`); err != nil {
		t.Fatal(err)
	}
	page := "/w/" + workspace.Slug + "/APP/views/"

	client.ActingAs(&user).Get(page+"stories").
		AssertOK().
		AssertProp("board.columns.0.label", "To Do").
		AssertProp("board.columns.1.label", "Done").
		AssertPropMissing("board.columns.2")
	client.ActingAs(&user).Get(page+"all").
		AssertOK().
		AssertProp("board.columns.2.label", "Planned").
		AssertProp("board.columns.3.label", "Active").
		AssertPropMissing("board.columns.4")
}

func TestDeclaredColumnsHoldEachWorkItemOnceInTheFirstItMatches(t *testing.T) {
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
  types = { story = { label = "Story" } },
  workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = { { "todo", label = "To Do" }, { "doing", label = "Doing" }, { "done", label = "Done" } },
      transitions = { { from = "*", to = "*" } },
    },
  },
  views = {
    board = h.view {
      label = "Board",
      layout = "board",
      query = { status = { "todo", "doing" } },
      columns = {
        { label = "Urgent", where = { tags = "urgent" } },
        { label = "Open", where = { status = { "todo", "doing" } } },
      },
    },
  },
}`)
	if err != nil {
		t.Fatal(err)
	}
	k := kanban{client: client, project: project, user: &user}
	urgent := k.create(t, actions.NewWorkItem{Type: "story", Title: "Urgent", Tags: []string{"urgent"}})
	plain := k.create(t, actions.NewWorkItem{Type: "story", Title: "Plain"})
	done := k.create(t, actions.NewWorkItem{Type: "story", Title: "Done", Tags: []string{"urgent"}})
	if err := actions.TransitionWorkItem(ctx, project, &user, done, actions.Move{To: "done"}); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&user).Get("/w/"+workspace.Slug+"/APP/views/board").
		AssertOK().
		AssertProp("board.cells.0.0.items", []any{float64(urgent.ID)}).
		AssertProp("board.cells.0.1.items", []any{float64(plain.ID)})
}
