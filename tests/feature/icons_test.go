package feature_test

import (
	"fmt"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

const iconned = `
local h = require("hectic")
local f = require("hectic.fields")
return h.project {
  key = "ICON",
  name = "Icons",
  types = { task = { label = "Task", icon = "check", color = "red" } },
  fields = {
    area = f.select { label = "Area", options = { { "api", label = "API", icon = "equal" }, { "web", label = "Web", color = "blue" } } },
  },
  workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = { { "todo", label = "To Do", icon = "minus", color = "gray" } },
      transitions = {},
    },
  },
  filters = { api = h.filter { label = "API", icon = "check", color = "pink", where = { area = "api" } } },
  views = {
    board = h.view { label = "Board", icon = "x", color = "teal", layout = "board", columns = "status" },
    areas = h.view { label = "Areas", layout = "list", sections = "area" },
    now = h.view { label = "Now", layout = "board", columns = { { label = "Now", icon = "equal", color = "green", where = { status = "todo" } } } },
  },
}`

func newIconned(t *testing.T) paged {
	t.Helper()
	client := tests.New(t)
	user := client.Create(factories.User)
	workspace, err := actions.CreateWorkspace(client.Context(), &user, "Team")
	if err != nil {
		t.Fatal(err)
	}
	project, err := actions.CreateProject(client.Context(), workspace, &user, iconned)
	if err != nil {
		t.Fatal(err)
	}
	return paged{kanban{client: client, project: project, user: &user}, "/w/" + workspace.Slug + "/ICON"}
}

// shape is an icon of one path, as a page gets it.
func shape(d string) []any { return []any{[]any{"path", map[string]any{"d": d}}} }

func TestAPageGetsTheIconsItsProjectUses(t *testing.T) {
	b := newIconned(t)
	item, err := actions.CreateWorkItem(b.client.Context(), b.project, b.user, actions.NewWorkItem{Type: "task", Title: "Cart"})
	if err != nil {
		t.Fatal(err)
	}
	icons := map[string]any{
		"check": shape("M20 6 9 17l-5-5"),
		"minus": shape("M5 12h14"),
		"equal": []any{[]any{"line", map[string]any{"x1": "5", "x2": "19", "y1": "9", "y2": "9"}}, []any{"line", map[string]any{"x1": "5", "x2": "19", "y1": "15", "y2": "15"}}},
		"x":     []any{[]any{"path", map[string]any{"d": "M18 6 6 18"}}, []any{"path", map[string]any{"d": "m6 6 12 12"}}},
	}
	for _, page := range []string{"/views/board", "/items/" + item.Key(), "/config", "/access"} {
		b.client.ActingAs(b.user).Get(b.base+page).AssertOK().
			AssertProp("icons", icons).
			AssertProp("views.0.icon", "").
			AssertProp("views.1.icon", "x:teal")
	}
	b.client.ActingAs(b.user).Get(b.base+"/views/now").
		AssertProp("board.columns.0.icon", "equal:green").
		AssertProp("bar.filters.0.icon", "check:pink")
	b.client.ActingAs(b.user).Get(b.base+"/views/board").AssertProp("board.columns.0.icon", "minus:gray")
	b.client.ActingAs(b.user).Get(b.base+"/views/areas").
		AssertProp("sections.0.icon", "equal").
		AssertProp("sections.1.icon", ":blue").
		AssertPropMissing("sections.2.icon")
	b.client.ActingAs(b.user).Get(b.base+"/views/board?preview="+item.Key()).ReloadOnly("preview").
		AssertProp("preview.typeIcon", "check:red").
		AssertProp("preview.statusIcon", "minus:gray")
	b.client.ActingAs(b.user).Get(b.base+"/access?find=cart").ReloadOnly("found").AssertProp("found.items.0.icon", "check:red")
}

func TestEveryPageOfAWorkspaceGetsItsProjectsIcons(t *testing.T) {
	b := newIconned(t)
	ctx := b.client.Context()
	workspace, err := model.Find[models.Workspace](ctx, b.project.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	named := func(icon string) string {
		return strings.Replace(actions.StarterConfig("OPS", "Ops"), `name = "Ops",`, `name = "Ops", color = "blue", icon = "`+icon+`",`, 1)
	}
	ops, err := actions.CreateProject(ctx, &workspace, b.user, named("minus"))
	if err != nil {
		t.Fatal(err)
	}
	client := b.client.ActingAs(b.user)
	members := "/w/" + workspace.Slug + "/settings/members"
	for _, page := range []string{members, "/account", b.base + "/views/board"} {
		client.Get(page).AssertOK().
			AssertProp("projects", []map[string]any{{"key": "ICON", "name": "Icons", "icon": ""}, {"key": "OPS", "name": "Ops", "icon": "minus:blue"}}).
			AssertProp("icons.minus", shape("M5 12h14"))
	}

	// A browser says by their key which icons it holds. It gets them again once
	// another project's change.
	type visited struct {
		Props     map[string]any `json:"props"`
		OnceProps map[string]any `json:"onceProps"`
	}
	visit := client.WithHeader("X-Inertia", "true").WithHeader("X-Requested-With", "XMLHttpRequest")
	visit = visit.WithHeader("X-Inertia-Version", visit.Get(members).Header.Get("X-Inertia-Version"))
	pages := []string{members, b.base + "/views/board"}
	held := map[string]string{}
	for _, page := range pages {
		for key := range visit.Get(page).JSON[visited]().OnceProps {
			held[page] = key
		}
		if got := visit.WithHeader("X-Inertia-Except-Once-Props", held[page]).Get(page).JSON[visited](); held[page] == "" || got.Props["icons"] != nil {
			t.Fatalf("%s sent the icons the browser holds as %q", page, held[page])
		}
	}
	if err := actions.SaveProjectConfig(ctx, ops, b.user, named("check")); err != nil {
		t.Fatal(err)
	}
	for _, page := range pages {
		if got := visit.WithHeader("X-Inertia-Except-Once-Props", held[page]).Get(page).JSON[visited](); got.Props["icons"] == nil {
			t.Fatalf("%s kept the icons from before a project's changed", page)
		}
	}
}

func TestAStoredConfigWithAnUnknownIconOrColorKeepsWorking(t *testing.T) {
	b := newIconned(t)
	ctx := b.client.Context()
	unknown := strings.NewReplacer(`icon = "check", color = "red"`, `icon = "tick"`, `"teal"`, `"cyan"`).Replace(iconned)
	stored := models.ProjectConfig{ProjectID: b.project.ID, Version: 2, Source: unknown}
	if err := model.Create(ctx, &stored); err != nil {
		t.Fatal(err)
	}
	if err := model.Update(ctx, b.project, db.Values{"config_version": 2}); err != nil {
		t.Fatal(err)
	}

	b.client.ActingAs(b.user).Get(b.base+"/views/board").AssertOK().
		AssertProp("schema.types.0.icon", "").
		AssertPropMissing("icons.tick").
		AssertProp("views.1.icon", "x")

	problems := configProblems(t, actions.SaveProjectConfig(ctx, b.project, b.user, unknown))
	if len(problems) != 2 || problems[0].Path != "types.task.icon" || problems[1].Path != "views.board.color" {
		t.Fatalf("problems %v", problems)
	}
}

func TestAnAgentGetsNoIconsPastTheNamesOfTheTypes(t *testing.T) {
	tm := newAgentTeam(t)
	project := tm.ok(t, "check_project_config", map[string]any{"source": iconned})["project"].(map[string]any)
	for _, key := range []string{"workflows", "fields", "views"} {
		if got := fmt.Sprint(project[key]); strings.Contains(got, "icon") {
			t.Fatalf("%s = %s", key, got)
		}
	}
	if got := project["types"].([]any)[0].(map[string]any)["icon"]; got != "check" {
		t.Fatalf("type icon %v", got)
	}
}
