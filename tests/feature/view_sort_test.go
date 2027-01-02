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

// sortings are the sorts newSorted declares a list for, by view.
var sortings = map[string]string{
	"by_status":   `"status"`,
	"by_type":     `"type", "-status"`,
	"by_parent":   `"-parent"`,
	"by_owner":    `"owner"`,
	"by_owner_d":  `"-owner"`,
	"by_sprint":   `"sprint"`,
	"by_due":      `"due"`,
	"by_due_d":    `"-due"`,
	"by_points":   `"-points", "title"`,
	"by_computed": `"length"`,
	"by_mixed":    `"status", "-length", "title"`,
}

func sortedConfig(views map[string]string) string {
	var lists strings.Builder
	for name, sort := range views {
		fmt.Fprintf(&lists, "%s = h.view { label = %q, layout = \"list\", sort = { %s } },\n", name, name, sort)
	}
	return `
local h = require("hectic")
local f = require("hectic.fields")
return h.project {
  key = "APP",
  name = "App",
  types = {
    bug = { label = "Bug", workflow = "bugs" },
    sprint = { label = "Sprint", key = "SPRINT" },
    story = { label = "Story", children = { "bug" } },
  },
  fields = {
    owner = f.user { label = "Owner" },
    sprint = f.work_item { label = "Sprint", to = { "sprint" } },
    due = f.date { label = "Due" },
    points = f.number { label = "Points" },
    length = f.computed { label = "Length", value = function(item)
      if item.title == "Broken" then error("no length") end
      if #item.title > 5 then return #item.title end
    end },
  },
  workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = { { "todo", label = "To Do" }, { "doing", label = "Doing" }, { "done", label = "Done" } },
      transitions = { { from = "*", to = "*" } },
    },
    bugs = h.workflow {
      initial = "new",
      statuses = { { "new", label = "New" }, { "confirmed", label = "Confirmed" }, { "done", label = "Done" } },
      transitions = { { from = "*", to = "*" } },
    },
  },
  views = {
    bugs = h.view { label = "Bugs", layout = "list", query = { type = "bug" }, sort = { "-status" } },
` + lists.String() + `  },
}`
}

func newSorted(t *testing.T) paged {
	t.Helper()
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)
	workspace, err := actions.CreateWorkspace(ctx, &user, "Team")
	if err != nil {
		t.Fatal(err)
	}
	project, err := actions.CreateProject(ctx, workspace, &user, sortedConfig(sortings))
	if err != nil {
		t.Fatal(err)
	}
	return paged{kanban{client: client, project: project, user: &user}, "/w/" + workspace.Slug + "/APP"}
}

// add creates a work item and moves it to a status.
func (p paged) add(t *testing.T, in actions.NewWorkItem, status string) *models.WorkItem {
	t.Helper()
	item := p.create(t, in)
	if status != item.Status {
		if err := actions.TransitionWorkItem(p.client.Context(), p.project, p.user, item, actions.Move{To: status}); err != nil {
			t.Fatal(err)
		}
	}
	return item
}

// found is the titles work_items.find gives for a sort, in its order.
func (p paged) found(t *testing.T, sort string) string {
	t.Helper()
	ctx := p.client.Context()
	cfg, err := actions.LoadedConfig(ctx, p.project)
	if err != nil {
		t.Fatal(err)
	}
	var names []any
	for name := range strings.SplitSeq(sort, ", ") {
		names = append(names, strings.Trim(name, `"`))
	}
	opts, err := cfg.Project.WorkItemFindOptions(map[string]any{"sort": names})
	if err != nil {
		t.Fatal(err)
	}
	items, err := actions.FindWorkItemsBy(ctx, p.project, nil, nil, opts)
	if err != nil {
		t.Fatal(err)
	}
	titles := make([]string, len(items))
	for i, item := range items {
		titles[i] = item.Title
	}
	return fmt.Sprint(titles)
}

// expect checks what each view lists, and that work_items.find, given the same
// sort, agrees.
func (p paged) expect(t *testing.T, cases map[string]string) {
	t.Helper()
	for view, want := range cases {
		if got := p.ordered(t, "/views/"+view); got != want {
			t.Errorf("%s (%s) = %s, want %s", view, sortings[view], got, want)
		}
		if strings.Contains(sortings[view], "length") {
			continue
		}
		if got := p.found(t, sortings[view]); got != want {
			t.Errorf("find sorted by %s = %s, want %s", sortings[view], got, want)
		}
	}
}

func TestAListSortsByStatusAndTypeInTheConfigsOrder(t *testing.T) {
	p := newSorted(t)
	p.add(t, actions.NewWorkItem{Type: "story", Title: "S-done"}, "done")
	p.add(t, actions.NewWorkItem{Type: "bug", Title: "B-confirmed"}, "confirmed")
	p.add(t, actions.NewWorkItem{Type: "story", Title: "S-doing"}, "doing")
	p.add(t, actions.NewWorkItem{Type: "bug", Title: "B-done"}, "done")
	p.add(t, actions.NewWorkItem{Type: "bug", Title: "B-new"}, "new")
	p.add(t, actions.NewWorkItem{Type: "story", Title: "S-todo"}, "todo")

	p.expect(t, map[string]string{
		"by_status": "[S-todo S-doing S-done B-done B-new B-confirmed]",
		"by_type":   "[B-confirmed B-new B-done S-done S-doing S-todo]",
	})
	if got := p.ordered(t, "/views/bugs"); got != "[B-done B-confirmed B-new]" {
		t.Fatalf("bugs follow their own workflow: %s", got)
	}
}

func TestAListSortsPeopleByNameAndWorkItemsByKey(t *testing.T) {
	p := newSorted(t)
	ctx := p.client.Context()
	workspace, err := model.Find[models.Workspace](ctx, p.project.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	people := map[string]models.User{}
	for _, name := range []string{"Zoe", "Ada"} {
		user := p.client.Create(factories.User, func(u *models.User) { u.Name = name })
		if err := actions.AddMember(ctx, &workspace, user.ID, models.Member); err != nil {
			t.Fatal(err)
		}
		people[name] = user
	}
	first := p.create(t, actions.NewWorkItem{Type: "sprint", Title: "S1"})
	second := p.create(t, actions.NewWorkItem{Type: "sprint", Title: "S2"})
	// A key's number, not when it was created, orders it: make S1 the later key.
	if _, err := db.Table("work_items").WhereEq("id", first.ID).Update(ctx, db.Values{"number": 10}); err != nil {
		t.Fatal(err)
	}
	p.create(t, actions.NewWorkItem{Type: "story", Title: "Zoe's", Fields: map[string]any{"owner": people["Zoe"].ID, "sprint": first.ID}})
	p.create(t, actions.NewWorkItem{Type: "story", Title: "Ada's", Fields: map[string]any{"owner": people["Ada"].ID, "sprint": second.ID}})
	p.create(t, actions.NewWorkItem{Type: "bug", Title: "Child", ParentID: &p.create(t, actions.NewWorkItem{Type: "story", Title: "Parent"}).ID})

	p.expect(t, map[string]string{
		"by_owner":   "[Ada's Zoe's S1 S2 Parent Child]",
		"by_owner_d": "[Zoe's Ada's S1 S2 Parent Child]",
		"by_sprint":  "[Ada's Zoe's S1 S2 Parent Child]",
		"by_parent":  "[Child S1 S2 Zoe's Ada's Parent]",
	})
}

func TestAListPutsWorkItemsWithoutAValueLastEitherWay(t *testing.T) {
	p := newSorted(t)
	p.create(t, actions.NewWorkItem{Type: "story", Title: "None"})
	p.create(t, actions.NewWorkItem{Type: "story", Title: "Late", Fields: map[string]any{"due": "2026-12-20", "points": 10}})
	early := p.create(t, actions.NewWorkItem{Type: "story", Title: "Early", Fields: map[string]any{"due": "2026-12-10", "points": 9}})
	want := map[string]string{
		"by_due":    "[Early Late None]",
		"by_due_d":  "[Late Early None]",
		"by_points": "[Late Early None]",
	}
	p.expect(t, want)

	// What a field held while it was of another kind doesn't break the list.
	_, err := db.Exec(p.client.Context(), `update work_items set fields = fields || '{"points": "many", "owner": [1, 2]}' where id = ?`, early.ID)
	if err != nil {
		t.Fatal(err)
	}
	p.ordered(t, "/views/by_points")
	p.ordered(t, "/views/by_owner")
}

func TestAListSortsByAComputedField(t *testing.T) {
	p := newSorted(t)
	for title, status := range map[string]string{"Broken": "todo", "Short": "todo"} {
		p.add(t, actions.NewWorkItem{Type: "story", Title: title}, status)
	}
	p.add(t, actions.NewWorkItem{Type: "story", Title: "Longest title"}, "done")
	p.add(t, actions.NewWorkItem{Type: "story", Title: "Longer"}, "done")
	p.add(t, actions.NewWorkItem{Type: "story", Title: "Long enough"}, "todo")

	if got := p.ordered(t, "/views/by_computed"); !strings.HasPrefix(got, "[Longer Long enough Longest title ") {
		t.Fatalf("by length = %s", got)
	}
	if got := p.ordered(t, "/views/by_mixed"); got != "[Long enough Broken Short Longest title Longer]" {
		t.Fatalf("by status, then the longest = %s", got)
	}
}

func TestAStoredSortByWhatCantBeSortedIsLeftOut(t *testing.T) {
	p := newSorted(t)
	ctx := p.client.Context()
	source := sortedConfig(map[string]string{"stored": `"tags", "-title"`})
	stored := models.ProjectConfig{ProjectID: p.project.ID, Version: 2, Source: source}
	if err := model.Create(ctx, &stored); err != nil {
		t.Fatal(err)
	}
	if err := model.Update(ctx, p.project, db.Values{"config_version": 2}); err != nil {
		t.Fatal(err)
	}
	p.create(t, actions.NewWorkItem{Type: "story", Title: "A", Tags: []string{"b"}})
	p.create(t, actions.NewWorkItem{Type: "story", Title: "B", Tags: []string{"a"}})
	if got := p.ordered(t, "/views/stored"); got != "[B A]" {
		t.Fatalf("stored = %s", got)
	}

	problems := configProblems(t, actions.SaveProjectConfig(ctx, p.project, p.user, source))
	if len(problems) != 1 || problems[0].Path != "views.stored.sort" {
		t.Fatalf("problems %v", problems)
	}
}
