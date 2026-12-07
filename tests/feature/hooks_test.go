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
// that holds tasks, and statuses todo, doing and done.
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
local tasks = require("hectic.tasks")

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
        { "finish", label = "Finish", from = "doing", to = "done", guard = function(task)
          if tasks.count { parent = task, status = { "todo", "doing" } } > 0 then
            return false, "open child tasks"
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

func (h hooked) create(t *testing.T, typ, title string, parent *models.Task) *models.Task {
	t.Helper()
	in := actions.NewTask{Type: typ, Title: title}
	if parent != nil {
		in.ParentID = &parent.ID
	}
	task, err := actions.CreateTask(h.ctx, h.project, h.user, in)
	if err != nil {
		t.Fatalf("create %s: %v", title, err)
	}
	return task
}

func (h hooked) move(task *models.Task, to string) error {
	return actions.TransitionTask(h.ctx, h.project, h.user, task, actions.Move{To: to})
}

func (h hooked) reload(t *testing.T, task *models.Task) *models.Task {
	t.Helper()
	got, err := model.Find[models.Task](h.ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	return &got
}

func (h hooked) changes(t *testing.T, task *models.Task) []models.TaskChange {
	t.Helper()
	rows, err := model.Query[models.TaskChange]().WhereEq("task_id", task.ID).OrderBy("id").Get(h.ctx)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestBeforeHooksEditTheProposedTask(t *testing.T) {
	h := newHooked(t, `
    h.before { name = "Hook", on = "task.create", run = function(task, change)
      task.title = task.title:gsub("^%s*api:%s*", "")
      task.fields.area = task.fields.area or "api"
      task.fields.owner = change.actor
      table.insert(task.tags, change.source.kind)
    end },`)
	task := h.create(t, "task", "api: Rate limits", nil)
	if task.Title != "Rate limits" || task.Fields.V["area"] != "api" || strings.Join(task.Tags.V, ",") != "user" {
		t.Fatalf("task %q %v %v", task.Title, task.Fields.V, task.Tags.V)
	}
	if owner, _ := task.Fields.V["owner"].(float64); int64(owner) != h.user.ID {
		t.Fatalf("owner %v", task.Fields.V["owner"])
	}
	if d := h.changes(t, task)[0].Diff.V; d["title"].New != "Rate limits" {
		t.Fatalf("the history holds what was saved: %v", d)
	}
}

func TestBeforeHooksAreCheckedLikeAnyEdit(t *testing.T) {
	h := newHooked(t, `
    h.before { name = "Hook", on = "task.create", run = function(task)
      task.fields.area = "mobile"
    end },`)
	_, err := actions.CreateTask(h.ctx, h.project, h.user, actions.NewTask{Type: "task", Title: "Push"})
	if got := problems(t, err)["fields.area"]; got != `has no option "mobile"` {
		t.Fatalf("got %q", got)
	}
}

func TestBeforeHooksAndGuardsRefuseChanges(t *testing.T) {
	h := newHooked(t, `
    h.before { name = "Hook", on = "task.transition", to = "doing", run = function(task)
      if task.fields.owner == nil then
        return false, "Assign it before starting"
      end
    end },
    h.before { name = "Hook", on = "task.update", fields = { "area" }, run = function(task, change)
      return change.old.fields.area == nil
    end },
    h.before { name = "Hook", on = "task.delete", run = function(task)
      error("tasks are kept")
    end },`)
	story := h.create(t, "story", "Checkout", nil)
	if got := problems(t, h.move(story, "doing"))["change"]; got != "Assign it before starting" {
		t.Fatalf("before hook: %q", got)
	}

	area := func(v string) error {
		return actions.UpdateTask(h.ctx, h.project, h.user, story, actions.TaskEdit{Fields: map[string]any{"area": v}})
	}
	if err := area("web"); err != nil {
		t.Fatal(err)
	}
	if got := problems(t, area("api"))["change"]; got != "refused by Hook" {
		t.Fatalf("a bare false names the hook: %q", got)
	}

	if got := problems(t, actions.DeleteTask(h.ctx, h.project, h.user, story))["change"]; !strings.Contains(got, "tasks are kept") {
		t.Fatalf("an error refuses with its message: %q", got)
	}

	owner := actions.TaskEdit{Fields: map[string]any{"owner": h.user.ID}}
	if err := actions.UpdateTask(h.ctx, h.project, h.user, story, owner); err != nil {
		t.Fatal(err)
	}
	h.create(t, "task", "Cart", story)
	if err := h.move(story, "doing"); err != nil {
		t.Fatal(err)
	}
	if got := problems(t, h.move(story, "done"))["change"]; got != "open child tasks" {
		t.Fatalf("guard: %q", got)
	}
	if h.reload(t, story).Status != "doing" {
		t.Fatal("a refused move was saved")
	}
}

func TestAfterHooksCascadeInOneChain(t *testing.T) {
	h := newHooked(t, `
    h.after { name = "Hook", on = "task.transition", types = { "task" }, to = "doing", run = function(task)
      local parent = task.parent
      if parent and parent.status == "todo" then
        parent:transition("doing", { comment = "Started via " .. task.key })
      end
    end },`)
	story := h.create(t, "story", "Checkout", nil)
	task := h.create(t, "task", "Cart", story)
	if err := h.move(task, "doing"); err != nil {
		t.Fatal(err)
	}
	if h.reload(t, story).Status != "doing" {
		t.Fatal("the story didn't start")
	}
	moved := h.changes(t, task)[1]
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
    h.after { name = "Hook", on = "task.transition", to = "doing", run = function(task) task:transition("todo") end },
    h.after { name = "Hook", on = "task.transition", to = "todo", run = function(task) task:transition("doing") end },`)
	task := h.create(t, "task", "Loop", nil)
	if err := h.move(task, "doing"); err != nil {
		t.Fatalf("the first change stands: %v", err)
	}
	rows := h.changes(t, task)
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
    h.after { name = "Hook", on = "task.update", run = function(task)
      task:update { fields = { area = "web" } }
    end },`)
	task := h.create(t, "task", "Cart", nil)
	edit := actions.TaskEdit{Fields: map[string]any{"area": "web"}}
	if err := actions.UpdateTask(h.ctx, h.project, h.user, task, edit); err != nil {
		t.Fatal(err)
	}
	if rows := h.changes(t, task); len(rows) != 2 || rows[1].Error != nil {
		t.Fatalf("rows %d, error %v", len(rows), rows[len(rows)-1].Error)
	}
}

func TestBeforeHooksCantMakeChanges(t *testing.T) {
	h := newHooked(t, `
    h.before { name = "Hook", on = "task.create", run = function(task)
      task:update { title = "x" }
    end },`)
	_, err := actions.CreateTask(h.ctx, h.project, h.user, actions.NewTask{Type: "task", Title: "Cart"})
	if got := problems(t, err)["change"]; !strings.Contains(got, "task:update can't be called here") {
		t.Fatalf("before hooks can't write: %q", got)
	}
}

func TestAfterHookErrorsAreRecorded(t *testing.T) {
	h := newHooked(t, `
    h.after { name = "Hook", on = "task.create", run = function(task)
      task:update { fields = { area = "mobile" } }
    end },`)
	task := h.create(t, "task", "Cart", nil)
	rows := h.changes(t, task)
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
    h.before { name = "Hook", on = "task.transition", run = function(task, change)
      if change.source.view == "board" then
        return false, "not from the board"
      end
    end },`)
	task := h.create(t, "task", "Cart", nil)
	err := actions.TransitionTask(actions.FromView(h.ctx, "board"), h.project, h.user, task, actions.Move{To: "doing"})
	if got := problems(t, err)["change"]; got != "not from the board" {
		t.Fatalf("got %q", got)
	}
	if err := h.move(task, "doing"); err != nil {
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
          tasks.create { type = "task", parent = story, title = line }
        end
      end,
    },
    h.command {
      name = "Fail",
      run = function(task) error("no luck") end,
    },`)
	story := h.create(t, "story", "Checkout", nil)
	if err := actions.RunCommand(h.ctx, h.project, h.user, story, "Split into Tasks", "Cart\nPay"); err != nil {
		t.Fatal(err)
	}
	children, err := model.Query[models.Task]().WhereEq("parent_id", story.ID).OrderBy("id").Get(h.ctx)
	if err != nil || len(children) != 2 || children[1].Title != "Pay" {
		t.Fatalf("children %v, %v", children, err)
	}
	made := h.changes(t, &children[0])[0]
	if made.Source.V.Kind != "command" || *made.ActorID != h.user.ID {
		t.Fatalf("source %+v, actor %v", made.Source.V, made.ActorID)
	}

	task := &children[0]
	if got := problems(t, actions.RunCommand(h.ctx, h.project, h.user, task, "Split into Tasks", "x"))["command"]; got != "Split into Tasks isn't offered for a task" {
		t.Fatalf("types: %q", got)
	}
	if got := problems(t, actions.RunCommand(h.ctx, h.project, h.user, task, "Fail", nil))["change"]; !strings.Contains(got, "no luck") {
		t.Fatalf("error: %q", got)
	}
}
