package feature_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/engine"
	"app/models"
	"app/tests"
)

func keyedConfig(sprint string, cooldown ...string) string {
	return `
local h = require("hectic")
local f = require("hectic.fields")
return h.project {
  key = "APP",
  name = "App",
  types = {
    story = { label = "Story" },
    sprint = { label = "Sprint", ` + sprint + ` },
    cooldown = { label = "Cool-Down", ` + strings.Join(cooldown, "") + ` },
  },
  workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = { { "todo", label = "To Do" }, { "done", label = "Done" } },
      transitions = { { from = "*", to = "*" } },
    },
  },
  fields = { sprint = f.work_item { label = "Sprint", to = { "sprint" }, types = { "story" } } },
  automations = {
    h.before { name = "Hook", on = "work_item.create", types = { "sprint" }, run = function(sprint)
      if sprint.title == "" then
        sprint.title = ("Sprint %d"):format(sprint.number)
      end
    end },
  },
}`
}

func TestTypesNumberTheirOwnKeys(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)
	workspace, err := actions.CreateWorkspace(ctx, &user, "Team")
	if err != nil {
		t.Fatal(err)
	}
	project, err := actions.CreateProject(ctx, workspace, &user, keyedConfig(`key = "SPRINT"`))
	if err != nil {
		t.Fatal(err)
	}
	k := kanban{client: client, project: project, user: &user}

	story := k.create(t, actions.NewWorkItem{Type: "story", Title: "Checkout"})
	first := k.create(t, actions.NewWorkItem{Type: "sprint"})
	second := k.create(t, actions.NewWorkItem{Type: "sprint", Title: "Launch"})
	other := k.create(t, actions.NewWorkItem{Type: "story", Title: "Cart", Fields: map[string]any{"sprint": first.ID}})

	got := []string{story.Key(project), first.Key(project), first.Title, second.Key(project), second.Title, other.Key(project)}
	if want := []string{"APP-1", "SPRINT-1", "Sprint 1", "SPRINT-2", "Launch", "APP-2"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	// A refused work item gives its number back.
	_, err = actions.CreateWorkItem(ctx, project, &user, actions.NewWorkItem{Type: "story", Title: " "})
	if got := problems(t, err)["title"]; got != "can't be empty" {
		t.Fatalf("title: %q", got)
	}
	if third := k.create(t, actions.NewWorkItem{Type: "story", Title: "Pay"}); third.Key(project) != "APP-3" {
		t.Fatalf("after a refusal: %s", third.Key(project))
	}

	for key, want := range map[string]string{"SPRINT-2": "[SPRINT-2]", "APP-2": "[APP-2]", "SPRINT-9": "[]"} {
		if got := k.keys(t, map[string]any{"key": key}); got != want {
			t.Errorf("key %s: got %s, want %s", key, got, want)
		}
	}

	workspaceRow, err := model.Find[models.Workspace](ctx, project.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	page := fmt.Sprintf("/w/%s/APP/items/", workspaceRow.Slug)
	client.ActingAs(&user).Get(page+"SPRINT-1").AssertOK().AssertProp("item.title", "Sprint 1")
	client.ActingAs(&user).Get(page+"APP-1").AssertOK().AssertProp("item.title", "Checkout")
	client.ActingAs(&user).Get(page+"1").AssertOK().AssertProp("item.title", "Checkout")
	client.ActingAs(&user).Get(page + "SPRINT-7").AssertNotFound()
}

func TestTypesShareKeys(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)
	workspace, err := actions.CreateWorkspace(ctx, &user, "Team")
	if err != nil {
		t.Fatal(err)
	}

	shared, err := actions.CreateProject(ctx, workspace, &user, keyedConfig(`key = "TIME"`, `key = "TIME"`))
	if err != nil {
		t.Fatal(err)
	}
	k := kanban{client: client, project: shared, user: &user}
	got := []string{
		k.create(t, actions.NewWorkItem{Type: "sprint"}).Key(shared),
		k.create(t, actions.NewWorkItem{Type: "cooldown", Title: "Rest"}).Key(shared),
		k.create(t, actions.NewWorkItem{Type: "sprint"}).Key(shared),
	}
	if want := []string{"TIME-1", "TIME-2", "TIME-3"}; !slices.Equal(got, want) {
		t.Fatalf("shared: got %v, want %v", got, want)
	}

	config := strings.Replace(keyedConfig(`key = "OPS"`), `key = "APP"`, `key = "OPS"`, 1)
	withProject, err := actions.CreateProject(ctx, workspace, &user, config)
	if err != nil {
		t.Fatal(err)
	}
	k = kanban{client: client, project: withProject, user: &user}
	story := k.create(t, actions.NewWorkItem{Type: "story", Title: "Cart"})
	sprint := k.create(t, actions.NewWorkItem{Type: "sprint"})
	if got := []string{story.Key(withProject), sprint.Key(withProject), sprint.Title}; !slices.Equal(got, []string{"OPS-1", "OPS-2", "Sprint 2"}) {
		t.Fatalf("project key: got %v", got)
	}
	if got := k.keys(t, map[string]any{"key": "OPS-2"}); got != "[OPS-2]" {
		t.Fatalf("found by key: %s", got)
	}
}

func TestTypeKeysAreChecked(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)
	workspace := client.Create(factories.Workspace)
	for sprint, want := range map[string]string{
		`key = "sp"`: "must be 2 to 10 uppercase letters",
	} {
		_, err := actions.CreateProject(ctx, &workspace, &user, keyedConfig(sprint))
		if !slices.ContainsFunc(configProblems(t, err), func(p engine.Problem) bool {
			return p.Path == "types.sprint.key" && len(p.Message) >= len(want) && p.Message[:len(want)] == want
		}) {
			t.Errorf("%s: %v", sprint, configProblems(t, err))
		}
	}
}

func TestWorkItemsOthersPointToAreKeptUntilMoved(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)
	workspace, err := actions.CreateWorkspace(ctx, &user, "Team")
	if err != nil {
		t.Fatal(err)
	}
	project, err := actions.CreateProject(ctx, workspace, &user, keyedConfig(`key = "SPRINT"`))
	if err != nil {
		t.Fatal(err)
	}
	k := kanban{client: client, project: project, user: &user}
	sprint := k.create(t, actions.NewWorkItem{Type: "sprint"})
	story := k.create(t, actions.NewWorkItem{Type: "story", Title: "Cart", Fields: map[string]any{"sprint": sprint.ID}})

	err = actions.DeleteWorkItem(ctx, project, &user, sprint)
	if got := problems(t, err)["fields.sprint"]; got != "1 work item points to it as its sprint: move it first" {
		t.Fatalf("delete: %q", got)
	}
	if err := actions.UpdateWorkItem(ctx, project, &user, story, actions.WorkItemEdit{Fields: map[string]any{"sprint": nil}}); err != nil {
		t.Fatal(err)
	}
	if err := actions.DeleteWorkItem(ctx, project, &user, sprint); err != nil {
		t.Fatal(err)
	}
}

func TestWorkItemPickersOfferTheirChoices(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)
	workspace, err := actions.CreateWorkspace(ctx, &user, "Team")
	if err != nil {
		t.Fatal(err)
	}
	config := strings.Replace(keyedConfig(`key = "SPRINT"`), `to = { "sprint" },`, `to = { "sprint" }, choices = { status = "todo" },`, 1)
	project, err := actions.CreateProject(ctx, workspace, &user, config)
	if err != nil {
		t.Fatal(err)
	}
	k := kanban{client: client, project: project, user: &user}
	done := k.create(t, actions.NewWorkItem{Type: "sprint"})
	next := k.create(t, actions.NewWorkItem{Type: "sprint"})
	if err := actions.TransitionWorkItem(ctx, project, &user, done, actions.Move{To: "done"}); err != nil {
		t.Fatal(err)
	}
	story := k.create(t, actions.NewWorkItem{Type: "story", Title: "Cart"})

	workspaceRow, err := model.Find[models.Workspace](ctx, project.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	page := fmt.Sprintf("/w/%s/APP/items/%s", workspaceRow.Slug, story.Key(project))
	tags := []string{"web", "urgent"}
	if err := actions.UpdateWorkItem(ctx, project, &user, story, actions.WorkItemEdit{Tags: &tags}); err != nil {
		t.Fatal(err)
	}
	k.create(t, actions.NewWorkItem{Type: "story", Title: "Pay", Tags: []string{"web"}})
	client.ActingAs(&user).Get(page).
		AssertOK().
		AssertProp("tags", []any{"urgent", "web"}).
		AssertProp("current", "APP").
		AssertProp("projects.0.key", "APP").
		AssertProp("views.0.name", "board").
		AssertPropMissing("matches")
	client.ActingAs(&user).Get(page+"?pick=field:sprint&q=").
		ReloadOnly("matches").
		AssertProp("matches.pick", "field:sprint").
		AssertProp("matches.items.0.id", float64(next.ID)).
		AssertProp("matches.items.0.status", "To Do").
		AssertPropMissing("matches.items.1").
		AssertPropMissing("item").
		AssertPropMissing("projects")
	later := k.create(t, actions.NewWorkItem{Type: "sprint", Title: "Launch"})
	client.ActingAs(&user).Get(page+"?pick=field:sprint&q=laun").
		ReloadOnly("matches").
		AssertProp("matches.items.0.id", float64(later.ID)).
		AssertPropMissing("matches.items.1")
	client.ActingAs(&user).Get(page+"?pick=field:sprint&q=sprint-2").
		ReloadOnly("matches").
		AssertProp("matches.items.0.id", float64(next.ID)).
		AssertPropMissing("matches.items.1")
	client.ActingAs(&user).Get(page + "?pick=field:nope&q=").
		ReloadOnly("matches").
		AssertPropMissing("matches.items.0")
}
