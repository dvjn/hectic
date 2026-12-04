package feature_test

import (
	"errors"
	"fmt"
	"io/fs"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/engine"
	"app/examples"
	"app/models"
	"app/tests"
)

type kanban struct {
	client  *laraveltest.Client
	project *models.Project
	user    *models.User
}

// newKanban is the kanban example with a workspace member to act as.
func newKanban(t *testing.T) kanban {
	t.Helper()
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)
	workspace, err := actions.CreateWorkspace(ctx, &user, "Shop")
	if err != nil {
		t.Fatal(err)
	}
	source, _ := fs.ReadFile(examples.Configs, "kanban.lua")
	project, err := actions.CreateProject(ctx, workspace, &user, string(source))
	if err != nil {
		t.Fatal(err)
	}
	return kanban{client: client, project: project, user: &user}
}

func (k kanban) create(t *testing.T, in actions.NewTask) *models.Task {
	t.Helper()
	task, err := actions.CreateTask(k.client.Context(), k.project, k.user, in)
	if err != nil {
		t.Fatalf("create %+v: %v", in, err)
	}
	return task
}

func (k kanban) query(t *testing.T, q map[string]any) engine.Query {
	t.Helper()
	cfg, err := actions.LoadedConfig(k.client.Context(), k.project)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := cfg.Project.TaskQuery(q)
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

func (k kanban) keys(t *testing.T, q map[string]any) string {
	t.Helper()
	found, err := actions.FindTasks(k.client.Context(), k.project, k.query(t, q), k.user)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, task := range found {
		keys = append(keys, task.Key(k.project))
	}
	return fmt.Sprint(keys)
}

func problems(t *testing.T, err error) map[string]string {
	t.Helper()
	var invalid *actions.Invalid
	if !errors.As(err, &invalid) {
		t.Fatalf("want *actions.Invalid, got %v", err)
	}
	return invalid.Problems
}

func TestTasksAreNumberedInTheirProject(t *testing.T) {
	k := newKanban(t)

	first := k.create(t, actions.NewTask{Type: "story", Title: "  Checkout  ", Tags: []string{"web", " ", "web"}})
	second := k.create(t, actions.NewTask{Type: "bug", Title: "Crash", Fields: map[string]any{"severity": "high"}})

	if first.Key(k.project) != "SHOP-1" || second.Key(k.project) != "SHOP-2" {
		t.Fatalf("keys %s %s", first.Key(k.project), second.Key(k.project))
	}
	if first.Title != "Checkout" || fmt.Sprint(first.Tags.V) != "[web]" || first.Status != "todo" || second.Status != "new" {
		t.Fatalf("first %+v second %+v", first, second)
	}
	k.client.AssertDatabaseHas("task_changes", db.Values{"task_id": first.ID, "kind": "create", "actor_id": k.user.ID})

	change, _ := model.Query[models.TaskChange]().WhereEq("task_id", second.ID).First(k.client.Context())
	if d := change.Diff.V; d["title"].New != "Crash" || d["fields.severity"].New != "high" || d["title"].Old != nil {
		t.Fatalf("diff %+v", d)
	}
}

func TestCreatingATaskChecksTheProjectsRules(t *testing.T) {
	k := newKanban(t)
	outsider := k.client.Create(factories.User)
	story := k.create(t, actions.NewTask{Type: "story", Title: "Story"})

	cases := []struct {
		in   actions.NewTask
		key  string
		want string
	}{
		{actions.NewTask{Type: "epic", Title: "x"}, "type", `no type named "epic"`},
		{actions.NewTask{Type: "story", Title: " "}, "title", "can't be empty"},
		{actions.NewTask{Type: "bug", Title: "x"}, "fields.severity", "is required"},
		{actions.NewTask{Type: "story", Title: "x", Fields: map[string]any{"area": "mobile"}}, "fields.area", `has no option "mobile"`},
		{actions.NewTask{Type: "story", Title: "x", Fields: map[string]any{"estimate": "big"}}, "fields.estimate", "must be a number"},
		{actions.NewTask{Type: "story", Title: "x", Fields: map[string]any{"due": "soon"}}, "fields.due", "must be a date such as 2026-12-31"},
		{actions.NewTask{Type: "story", Title: "x", Fields: map[string]any{"assignee": outsider.ID}}, "fields.assignee", "must be people in this workspace"},
		{actions.NewTask{Type: "story", Title: "x", Fields: map[string]any{"severity": "low"}}, "fields.severity", "doesn't apply to story"},
		{actions.NewTask{Type: "story", Title: "x", Fields: map[string]any{"progress": 1}}, "fields.progress", "is computed and can't be set"},
		{actions.NewTask{Type: "story", Title: "x", Fields: map[string]any{"colour": "red"}}, "fields.colour", "no field named colour"},
		{actions.NewTask{Type: "story", Title: "x", ParentID: &story.ID}, "parent", "a story can't hold a story"},
	}
	for _, c := range cases {
		_, err := actions.CreateTask(k.client.Context(), k.project, k.user, c.in)
		if got := problems(t, err)[c.key]; got != c.want {
			t.Errorf("%+v: %s = %q, want %q", c.in, c.key, got, c.want)
		}
	}
	k.client.AssertDatabaseCount("tasks", 1)
}

func TestUpdatingATaskRecordsWhatChanged(t *testing.T) {
	k := newKanban(t)
	ctx := k.client.Context()
	bug := k.create(t, actions.NewTask{Type: "bug", Title: "Crash", Fields: map[string]any{"severity": "low", "area": "web"}})

	title := "Crash on checkout"
	err := actions.UpdateTask(ctx, k.project, k.user, bug, actions.TaskEdit{
		Title:   &title,
		Fields:  map[string]any{"severity": "critical", "area": nil, "assignee": k.user.ID, "due": date.Date{Year: 2026, Month: 12, Day: 24}},
		Comment: "Seen in production",
	})
	if err != nil {
		t.Fatal(err)
	}

	if bug.Title != title || bug.Fields.V["area"] != nil || bug.Fields.V["due"] != "2026-12-24" {
		t.Fatalf("task %+v", bug)
	}
	changes, _ := model.Query[models.TaskChange]().WhereEq("task_id", bug.ID).OrderBy("id").Get(ctx)
	update := changes[1]
	if update.Kind != models.Updated || *update.Comment != "Seen in production" || len(update.Diff.V) != 5 {
		t.Fatalf("change %+v", update)
	}
	if d := update.Diff.V["fields.area"]; d.Old != "web" || d.New != nil {
		t.Fatalf("area diff %+v", d)
	}
	if d := update.Diff.V["fields.assignee"]; d.New != float64(k.user.ID) {
		t.Fatalf("assignee diff %+v", d)
	}

	if err := actions.UpdateTask(ctx, k.project, k.user, bug, actions.TaskEdit{Title: &title}); err != nil {
		t.Fatal(err)
	}
	k.client.AssertDatabaseCount("task_changes", 2)

	err = actions.UpdateTask(ctx, k.project, k.user, bug, actions.TaskEdit{Fields: map[string]any{"severity": nil}})
	if got := problems(t, err)["fields.severity"]; got != "is required and can't be cleared" {
		t.Fatalf("severity: %q", got)
	}
}

func TestTransitionsFollowTheWorkflow(t *testing.T) {
	k := newKanban(t)
	ctx := k.client.Context()
	story := k.create(t, actions.NewTask{Type: "story", Title: "Checkout"})

	err := actions.TransitionTask(ctx, k.project, k.user, story, actions.Move{To: "review"})
	if got := problems(t, err)["status"]; got != "no transition moves todo to review" {
		t.Fatalf("todo → review: %q", got)
	}

	k.client.TravelTo(time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))
	for _, to := range []string{"doing", "review"} {
		if err := actions.TransitionTask(ctx, k.project, k.user, story, actions.Move{To: to}); err != nil {
			t.Fatalf("→ %s: %v", to, err)
		}
	}
	if story.Status != "review" || !story.StatusChangedAt.Equal(time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("story %+v", story)
	}
	k.client.AssertDatabaseHas("task_changes", db.Values{"task_id": story.ID, "kind": "transition", "from_status": "doing", "to_status": "review", "transition": "submit"})

	err = actions.TransitionTask(ctx, k.project, k.user, story, actions.Move{To: "doing", Via: "send_back"})
	if got := problems(t, err)["comment"]; got != "is required for this move" {
		t.Fatalf("send back without a comment: %q", got)
	}
	err = actions.TransitionTask(ctx, k.project, k.user, story, actions.Move{To: "done", Via: "send_back"})
	if got := problems(t, err)["status"]; got != `the "send_back" transition doesn't move review to done` {
		t.Fatalf("via the wrong transition: %q", got)
	}
	if err := actions.TransitionTask(ctx, k.project, k.user, story, actions.Move{To: "doing", Via: "send_back", Comment: "Tests fail"}); err != nil {
		t.Fatal(err)
	}

	err = actions.TransitionTask(ctx, k.project, k.user, story, actions.Move{To: "wontdo"})
	if got := problems(t, err)["fields.reason"]; got != "is required for this move" {
		t.Fatalf("won't do without a reason: %q", got)
	}
	err = actions.TransitionTask(ctx, k.project, k.user, story, actions.Move{To: "wontdo", Fields: map[string]any{"reason": "Out of scope"}})
	if err != nil || story.Status != "wontdo" || story.Fields.V["reason"] != "Out of scope" {
		t.Fatalf("won't do: %v %+v", err, story)
	}

	before, _ := model.Query[models.TaskChange]().WhereEq("task_id", story.ID).Count(ctx)
	if err := actions.TransitionTask(ctx, k.project, k.user, story, actions.Move{To: "wontdo"}); err != nil {
		t.Fatal(err)
	}
	if after, _ := model.Query[models.TaskChange]().WhereEq("task_id", story.ID).Count(ctx); after != before {
		t.Fatal("a move to the current status is no change")
	}
}

func TestDeletingATaskKeepsItsHistory(t *testing.T) {
	k := newKanban(t)
	ctx := k.client.Context()
	story := k.create(t, actions.NewTask{Type: "story", Title: "Checkout"})
	task := k.create(t, actions.NewTask{Type: "task", Title: "Cart", ParentID: &story.ID})

	err := actions.DeleteTask(ctx, k.project, k.user, story)
	if got := problems(t, err)["children"]; got != "has 1 child tasks: delete or move them first" {
		t.Fatalf("children: %q", got)
	}
	if err := actions.DeleteTask(ctx, k.project, k.user, task); err != nil {
		t.Fatal(err)
	}

	k.client.AssertModelMissing(task)
	deleted, _ := model.Query[models.TaskChange]().WhereEq("task_id", task.ID).WhereEq("kind", "delete").First(ctx)
	if s := deleted.Snapshot.V; s["key"] != "SHOP-2" || s["title"] != "Cart" || s["parent"] != float64(story.ID) {
		t.Fatalf("snapshot %+v", s)
	}
}

func TestQueriesFindTasks(t *testing.T) {
	k := newKanban(t)
	ctx := k.client.Context()
	other := k.client.Create(factories.User, func(u *models.User) { u.Handle = "ana" })
	if err := model.AttachWith(ctx, &models.Workspace{ID: k.project.WorkspaceID}, "users", map[int64]db.Values{other.ID: {"role": models.Member}}); err != nil {
		t.Fatal(err)
	}

	k.client.TravelTo(time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))
	story := k.create(t, actions.NewTask{Type: "story", Title: "Checkout", Tags: []string{"web", "urgent"}, Fields: map[string]any{"estimate": 5, "assignee": k.user.ID, "due": "2026-11-30"}})
	k.client.TravelTo(time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC))
	k.create(t, actions.NewTask{Type: "task", Title: "Cart", ParentID: &story.ID, Tags: []string{"web"}, Fields: map[string]any{"estimate": 2, "assignee": other.ID}})
	k.create(t, actions.NewTask{Type: "bug", Title: "Crash", Fields: map[string]any{"severity": "high", "due": "2026-12-10"}})
	k.client.TravelTo(time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC))

	today := engine.Relative{Base: "today"}
	cases := []struct {
		q    map[string]any
		want string
	}{
		{map[string]any{}, "[SHOP-1 SHOP-2 SHOP-3]"},
		{map[string]any{"type": []any{"story", "bug"}}, "[SHOP-1 SHOP-3]"},
		{map[string]any{"status": "todo"}, "[SHOP-1 SHOP-2]"},
		{map[string]any{"tags": "urgent"}, "[SHOP-1]"},
		{map[string]any{"tags": []any{"urgent", "web"}}, "[SHOP-1 SHOP-2]"},
		{map[string]any{"tags": engine.None{}}, "[SHOP-3]"},
		{map[string]any{"parent": engine.TaskRef{ID: story.ID}}, "[SHOP-2]"},
		{map[string]any{"parent": "SHOP-1"}, "[SHOP-2]"},
		{map[string]any{"parent": engine.None{}}, "[SHOP-1 SHOP-3]"},
		{map[string]any{"key": "SHOP-3"}, "[SHOP-3]"},
		{map[string]any{"key": "OPS-3"}, "[]"},
		{map[string]any{"title": "Cart"}, "[SHOP-2]"},
		{map[string]any{"estimate": engine.Op{Op: "gt", Value: 2.0}}, "[SHOP-1]"},
		{map[string]any{"estimate": engine.Op{Op: "lte", Value: 5.0}}, "[SHOP-1 SHOP-2]"},
		{map[string]any{"estimate": engine.Op{Op: "ne", Value: 5.0}}, "[SHOP-2 SHOP-3]"},
		{map[string]any{"assignee": "ana"}, "[SHOP-2]"},
		{map[string]any{"assignee": engine.User{ID: k.user.ID}}, "[SHOP-1]"},
		{map[string]any{"assignee": engine.None{}}, "[SHOP-3]"},
		{map[string]any{"assignee": "nobody"}, "[]"},
		{map[string]any{"severity": "high"}, "[SHOP-3]"},
		{map[string]any{"due": engine.Op{Op: "lt", Value: today}}, "[SHOP-1]"},
		{map[string]any{"due": engine.Op{Op: "gte", Value: date.Date{Year: 2026, Month: 12, Day: 1}}}, "[SHOP-3]"},
		{map[string]any{"created_at": engine.Op{Op: "gt", Value: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)}}, "[SHOP-2 SHOP-3]"},
		{map[string]any{"created_at": engine.Op{Op: "lt", Value: engine.Relative{Base: "now", Offset: -95 * time.Hour}}}, "[SHOP-1]"},
	}
	for _, c := range cases {
		if got := k.keys(t, c.q); got != c.want {
			t.Errorf("%v: got %s, want %s", c.q, got, c.want)
		}
	}

	n, err := actions.CountTasks(ctx, k.project, k.query(t, map[string]any{"type": "story"}), nil)
	if err != nil || n != 1 {
		t.Fatalf("count %d %v", n, err)
	}
}

func TestComputedFieldsRunOnEveryRead(t *testing.T) {
	k := newKanban(t)
	ctx := k.client.Context()
	k.client.TravelTo(time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))
	story := k.create(t, actions.NewTask{Type: "story", Title: "Checkout"})
	for _, title := range []string{"Cart", "Pay", "Ship", "Track"} {
		k.create(t, actions.NewTask{Type: "task", Title: title, ParentID: &story.ID})
	}
	k.client.TravelTo(time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC))

	read := func() map[string]actions.Computed {
		t.Helper()
		values, err := actions.ComputedFields(ctx, k.project, story, k.user)
		if err != nil {
			t.Fatal(err)
		}
		return values
	}
	values := read()
	if values["days_in_status"].Value != 3.0 || values["progress"].Value != 0.0 {
		t.Fatalf("values %+v", values)
	}

	cart, _ := model.Query[models.Task]().WhereEq("title", "Cart").First(ctx)
	for _, to := range []string{"doing", "review", "done"} {
		if err := actions.TransitionTask(ctx, k.project, k.user, &cart, actions.Move{To: to}); err != nil {
			t.Fatal(err)
		}
	}
	if values := read(); values["progress"].Value != 0.25 {
		t.Fatalf("progress after one of four is done: %+v", values["progress"])
	}
}

func TestFunctionsSeeTasksAndUsers(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User, func(u *models.User) { u.Handle = "dvjn"; u.Name = "Divya" })
	workspace, _ := actions.CreateWorkspace(ctx, &user, "Team")
	project, err := actions.CreateProject(ctx, workspace, &user, `
local h = require("hectic")
local f = require("hectic.fields")
local tasks = require("hectic.tasks")
local users = require("hectic.users")

return h.project {
  key = "APP",
  name = "App",
  types = {
    story = { label = "Story", children = { "task" } },
    task = { label = "Task" },
  },
  fields = {
    owner = f.user { label = "Owner" },
    summary = f.computed {
      label = "Summary",
      value = function(task)
        local parent = task.parent
        local open = parent and #parent:children { status = "todo" } or 0
        local me = users.get("dvjn")
        local mine = tasks.count { owner = me }
        return ("%s under %s by %s, %d open, %d mine, %s"):format(
          task.key, parent and parent.title or "-", task.fields.owner.name, open, mine, tostring(task.fields.owner == me))
      end,
    },
  },
  workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = { { "todo", label = "To Do" }, { "done", label = "Done" } },
      transitions = { { from = "*", to = "*" } },
    },
  },
}`)
	if err != nil {
		t.Fatal(err)
	}
	story, _ := actions.CreateTask(ctx, project, &user, actions.NewTask{Type: "story", Title: "Checkout"})
	task, err := actions.CreateTask(ctx, project, &user, actions.NewTask{Type: "task", Title: "Cart", ParentID: &story.ID, Fields: map[string]any{"owner": user.ID}})
	if err != nil {
		t.Fatal(err)
	}

	values, err := actions.ComputedFields(ctx, project, task, &user)
	if err != nil {
		t.Fatal(err)
	}
	if s := values["summary"]; s.Err != nil || s.Value != "APP-2 under Checkout by Divya, 1 open, 1 mine, true" {
		t.Fatalf("summary %+v", s)
	}
}
