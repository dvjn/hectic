package feature_test

import (
	"context"
	"strings"
	"testing"

	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

type hooked struct {
	ctx     context.Context
	project *models.Project
	user    *models.User
}

// newHooked is a project whose automations are the given Lua, with a story
// that holds work items, and statuses todo, doing and done.
func newHooked(t *testing.T, automations string) hooked {
	t.Helper()
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User, func(u *models.User) { u.Handle = "dvjn"; u.Name = "Divya" })
	workspace, err := actions.CreateWorkspace(ctx, &user, "Team")
	if err != nil {
		t.Fatal(err)
	}
	project, err := actions.CreateProject(ctx, workspace, &user, `
local h = require("hectic")
local f = require("hectic.fields")
local work_items = require("hectic.work_items")

return h.project {
  key = "APP",
  name = "App",
  types = {
    story = { label = "Story", children = { "task" } },
    task = { label = "Task" },
  },
  fields = {
    area = f.select { label = "Area", options = { { "web", label = "Web" }, { "api", label = "API" } } },
    owner = f.user { label = "Owner" },
  },
  workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = { { "todo", label = "To Do" }, { "doing", label = "Doing" }, { "done", label = "Done" } },
      transitions = {
        { "finish", label = "Finish", from = "doing", to = "done", guard = function(item)
          if work_items.count { parent = item, status = { "todo", "doing" } } > 0 then
            return false, "open child work items"
          end
        end },
        { from = "*", to = "*" },
      },
    },
  },
  automations = {
`+automations+`
  },
}`)
	if err != nil {
		t.Fatal(err)
	}
	return hooked{ctx: ctx, project: project, user: &user}
}

func (h hooked) create(t *testing.T, typ, title string, parent *models.WorkItem) *models.WorkItem {
	t.Helper()
	in := actions.NewWorkItem{Type: typ, Title: title}
	if parent != nil {
		in.ParentID = &parent.ID
	}
	item, err := actions.CreateWorkItem(h.ctx, h.project, h.user, in)
	if err != nil {
		t.Fatalf("create %s: %v", title, err)
	}
	return item
}

func (h hooked) move(item *models.WorkItem, to string) error {
	return actions.TransitionWorkItem(h.ctx, h.project, h.user, item, actions.Move{To: to})
}

func (h hooked) reload(t *testing.T, item *models.WorkItem) *models.WorkItem {
	t.Helper()
	got, err := model.Find[models.WorkItem](h.ctx, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	return &got
}

func (h hooked) changes(t *testing.T, item *models.WorkItem) []models.WorkItemChange {
	t.Helper()
	rows, err := model.Query[models.WorkItemChange]().WhereEq("work_item_id", item.ID).OrderBy("id").Get(h.ctx)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestBeforeHooksEditTheProposedWorkItem(t *testing.T) {
	h := newHooked(t, `
    h.before { name = "Hook", on = "work_item.create", run = function(item, change)
      item.title = item.title:gsub("^%s*api:%s*", "")
      item.fields.area = item.fields.area or "api"
      item.fields.owner = change.actor
      table.insert(item.tags, change.source.kind)
    end },`)
	item := h.create(t, "task", "api: Rate limits", nil)
	if item.Title != "Rate limits" || item.Fields.V["area"] != "api" || strings.Join(item.Tags.V, ",") != "user" {
		t.Fatalf("work item %q %v %v", item.Title, item.Fields.V, item.Tags.V)
	}
	if owner, _ := item.Fields.V["owner"].(float64); int64(owner) != h.user.ID {
		t.Fatalf("owner %v", item.Fields.V["owner"])
	}
	if d := h.changes(t, item)[0].Diff.V; d["title"].New != "Rate limits" {
		t.Fatalf("the history holds what was saved: %v", d)
	}
}

func TestBeforeHooksAreCheckedLikeAnyEdit(t *testing.T) {
	h := newHooked(t, `
    h.before { name = "Hook", on = "work_item.create", run = function(item)
      item.fields.area = "mobile"
    end },`)
	_, err := actions.CreateWorkItem(h.ctx, h.project, h.user, actions.NewWorkItem{Type: "task", Title: "Push"})
	if got := problems(t, err)["fields.area"]; got != `has no option "mobile"` {
		t.Fatalf("got %q", got)
	}
}

func TestBeforeHooksAndGuardsRefuseChanges(t *testing.T) {
	h := newHooked(t, `
    h.before { name = "Hook", on = "work_item.transition", to = "doing", run = function(item)
      if item.fields.owner == nil then
        return false, "Assign it before starting"
      end
    end },
    h.before { name = "Hook", on = "work_item.update", fields = { "area" }, run = function(item, change)
      return change.old.fields.area == nil
    end },
    h.before { name = "Hook", on = "work_item.delete", run = function(item)
      error("work items are kept")
    end },`)
	story := h.create(t, "story", "Checkout", nil)
	if got := problems(t, h.move(story, "doing"))["change"]; got != "Assign it before starting" {
		t.Fatalf("before hook: %q", got)
	}

	area := func(v string) error {
		return actions.UpdateWorkItem(h.ctx, h.project, h.user, story, actions.WorkItemEdit{Fields: map[string]any{"area": v}})
	}
	if err := area("web"); err != nil {
		t.Fatal(err)
	}
	if got := problems(t, area("api"))["change"]; got != "refused by Hook" {
		t.Fatalf("a bare false names the hook: %q", got)
	}

	if got := problems(t, actions.DeleteWorkItem(h.ctx, h.project, h.user, story))["change"]; !strings.Contains(got, "work items are kept") {
		t.Fatalf("an error refuses with its message: %q", got)
	}

	owner := actions.WorkItemEdit{Fields: map[string]any{"owner": h.user.ID}}
	if err := actions.UpdateWorkItem(h.ctx, h.project, h.user, story, owner); err != nil {
		t.Fatal(err)
	}
	h.create(t, "task", "Cart", story)
	if err := h.move(story, "doing"); err != nil {
		t.Fatal(err)
	}
	if got := problems(t, h.move(story, "done"))["change"]; got != "open child work items" {
		t.Fatalf("guard: %q", got)
	}
	if h.reload(t, story).Status != "doing" {
		t.Fatal("a refused move was saved")
	}
}

func TestAfterHooksCascadeInOneChain(t *testing.T) {
	h := newHooked(t, `
    h.after { name = "Hook", on = "work_item.transition", types = { "task" }, to = "doing", run = function(item)
      local parent = item.parent
      if parent and parent.status == "todo" then
        parent:transition("doing", { comment = "Started via " .. item.key })
      end
    end },`)
	story := h.create(t, "story", "Checkout", nil)
	item := h.create(t, "task", "Cart", story)
	if err := h.move(item, "doing"); err != nil {
		t.Fatal(err)
	}
	if h.reload(t, story).Status != "doing" {
		t.Fatal("the story didn't start")
	}
	moved := h.changes(t, item)[1]
	started := h.changes(t, story)[1]
	if started.ChainID != moved.ChainID || moved.Depth != 1 || started.Depth != 2 {
		t.Fatalf("chain %v/%d and %v/%d", moved.ChainID, moved.Depth, started.ChainID, started.Depth)
	}
	if src := started.Source.V; src.Kind != "hook" || src.Name != "Hook" || *started.Comment != "Started via APP-2" || *started.ActorID != h.user.ID {
		t.Fatalf("source %+v, comment %v, actor %v", src, *started.Comment, *started.ActorID)
	}
}

func TestChainsStopFiveChangesDeep(t *testing.T) {
	h := newHooked(t, `
    h.after { name = "Hook", on = "work_item.transition", to = "doing", run = function(item) item:transition("todo") end },
    h.after { name = "Hook", on = "work_item.transition", to = "todo", run = function(item) item:transition("doing") end },`)
	item := h.create(t, "task", "Loop", nil)
	if err := h.move(item, "doing"); err != nil {
		t.Fatalf("the first change stands: %v", err)
	}
	rows := h.changes(t, item)
	last := rows[len(rows)-1]
	if len(rows) != 6 || last.Depth != 5 || last.Error == nil {
		t.Fatalf("%d rows, last at depth %d with error %v", len(rows), last.Depth, last.Error)
	}
	msg := last.Error.V["after"].([]any)[0].(map[string]any)["message"].(string)
	if !strings.Contains(msg, "at most 5 changes deep: APP-1 → doing, APP-1 → todo, APP-1 → doing, APP-1 → todo, APP-1 → doing, APP-1 → todo") {
		t.Fatalf("message %q", msg)
	}
}

func TestChangesThatChangeNothingRunNoHooks(t *testing.T) {
	h := newHooked(t, `
    h.after { name = "Hook", on = "work_item.update", run = function(item)
      item:update { fields = { area = "web" } }
    end },`)
	item := h.create(t, "task", "Cart", nil)
	edit := actions.WorkItemEdit{Fields: map[string]any{"area": "web"}}
	if err := actions.UpdateWorkItem(h.ctx, h.project, h.user, item, edit); err != nil {
		t.Fatal(err)
	}
	if rows := h.changes(t, item); len(rows) != 2 || rows[1].Error != nil {
		t.Fatalf("rows %d, error %v", len(rows), rows[len(rows)-1].Error)
	}
}

func TestBeforeHooksCantMakeChanges(t *testing.T) {
	h := newHooked(t, `
    h.before { name = "Hook", on = "work_item.create", run = function(item)
      item:update { title = "x" }
    end },`)
	_, err := actions.CreateWorkItem(h.ctx, h.project, h.user, actions.NewWorkItem{Type: "task", Title: "Cart"})
	if got := problems(t, err)["change"]; !strings.Contains(got, "item:update can't be called here") {
		t.Fatalf("before hooks can't write: %q", got)
	}
}

func TestAfterHookErrorsAreRecorded(t *testing.T) {
	h := newHooked(t, `
    h.after { name = "Hook", on = "work_item.create", run = function(item)
      item:update { fields = { area = "mobile" } }
    end },`)
	item := h.create(t, "task", "Cart", nil)
	rows := h.changes(t, item)
	if len(rows) != 1 || rows[0].Error == nil {
		t.Fatalf("rows %d, error %v", len(rows), rows[0].Error)
	}
	failure := rows[0].Error.V["after"].([]any)[0].(map[string]any)
	if !strings.Contains(failure["message"].(string), `has no option "mobile"`) || failure["line"] == nil {
		t.Fatalf("failure %v", failure)
	}
}

func TestChangesFromAViewSayWhichView(t *testing.T) {
	h := newHooked(t, `
    h.before { name = "Hook", on = "work_item.transition", run = function(item, change)
      if change.source.view == "board" then
        return false, "not from the board"
      end
    end },`)
	item := h.create(t, "task", "Cart", nil)
	err := actions.TransitionWorkItem(actions.FromView(h.ctx, "board"), h.project, h.user, item, actions.Move{To: "doing"})
	if got := problems(t, err)["change"]; got != "not from the board" {
		t.Fatalf("got %q", got)
	}
	if err := h.move(item, "doing"); err != nil {
		t.Fatal(err)
	}
}

func TestCommandsRunAsWhoeverRunsThem(t *testing.T) {
	h := newHooked(t, `
    h.command {
      name = "Split into Tasks",
      types = { "story" },
      input = f.text { label = "One per Line", multiline = true },
      run = function(story, input)
        for line in input:gmatch("[^\n]+") do
          work_items.create { type = "task", parent = story, title = line }
        end
      end,
    },
    h.command {
      name = "Fail",
      run = function(item) error("no luck") end,
    },`)
	story := h.create(t, "story", "Checkout", nil)
	if err := actions.RunCommand(h.ctx, h.project, h.user, story, "Split into Tasks", "Cart\nPay"); err != nil {
		t.Fatal(err)
	}
	children, err := model.Query[models.WorkItem]().WhereEq("parent_id", story.ID).OrderBy("id").Get(h.ctx)
	if err != nil || len(children) != 2 || children[1].Title != "Pay" {
		t.Fatalf("children %v, %v", children, err)
	}
	made := h.changes(t, &children[0])[0]
	if made.Source.V.Kind != "command" || *made.ActorID != h.user.ID {
		t.Fatalf("source %+v, actor %v", made.Source.V, made.ActorID)
	}

	item := &children[0]
	if got := problems(t, actions.RunCommand(h.ctx, h.project, h.user, item, "Split into Tasks", "x"))["command"]; got != "Split into Tasks isn't offered for a task" {
		t.Fatalf("types: %q", got)
	}
	if got := problems(t, actions.RunCommand(h.ctx, h.project, h.user, item, "Fail", nil))["change"]; !strings.Contains(got, "no luck") {
		t.Fatalf("error: %q", got)
	}
}
