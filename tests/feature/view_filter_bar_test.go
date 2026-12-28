package feature_test

import (
	"fmt"
	"testing"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

// barred is a project with a field for each kind the filter bar narrows by,
// two quick filters, and Ana, a second member, to be an owner.
type barred struct {
	paged
	ana *models.User
}

func newBarred(t *testing.T) barred {
	t.Helper()
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)
	ana := client.Create(factories.User, func(u *models.User) { u.Handle = "ana"; u.Name = "Ana" })
	workspace, err := actions.CreateWorkspace(ctx, &user, "Team")
	if err != nil {
		t.Fatal(err)
	}
	if err := actions.AddMember(ctx, workspace, ana.ID, models.Member); err != nil {
		t.Fatal(err)
	}
	project, err := actions.CreateProject(ctx, workspace, &user, `
local h = require("hectic")
local f = require("hectic.fields")
local q = require("hectic.query")
return h.project {
  key = "APP",
  name = "App",
  types = { story = { label = "Story" }, bug = { label = "Bug" } },
  fields = {
    points = f.number { label = "Points" },
    priority = f.select { label = "Priority", options = { { "high", label = "High" }, { "low", label = "Low" } } },
    owner = f.user { label = "Owner" },
    rows = f.select { label = "Rows", options = { { "one", label = "One" } } },
  },
  workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = { { "todo", label = "To Do" }, { "doing", label = "Doing" }, { "done", label = "Done" } },
      transitions = { { from = "*", to = "*" } },
    },
  },
  views = {
    list = h.view { label = "List", layout = "list", sort = { "title" } },
    plan = h.view { label = "Plan", layout = "backlog", sections = "priority", show = { "points" } },
    board = h.view { label = "Board", layout = "board", columns = "status" },
    urgent = h.view { label = "Urgent", layout = "list", sort = { "title" }, filters = { "urgent" } },
    bare = h.view { label = "Bare", layout = "list", filters = {} },
  },
  filters = {
    mine = h.filter { label = "Mine", where = { owner = q.me() } },
    urgent = h.filter { label = "Urgent", where = { priority = "high", status = q.ne("done") } },
  },
}`)
	if err != nil {
		t.Fatal(err)
	}
	return barred{paged{kanban{client: client, project: project, user: &user}, "/w/" + workspace.Slug + "/APP"}, &ana}
}

func (b barred) move(t *testing.T, item *models.WorkItem, to string) {
	t.Helper()
	if err := actions.TransitionWorkItem(b.client.Context(), b.project, b.user, item, actions.Move{To: to}); err != nil {
		t.Fatal(err)
	}
}

// listed is the titles the list view shows at url, in its order.
func (b barred) listed(t *testing.T, url string) string {
	t.Helper()
	res := b.client.ActingAs(b.user).Get(b.base + "/views/list" + url).AssertOK()
	return fmt.Sprint(titlesOf(t, res.Prop[[]any]("items")))
}

func titlesOf(t *testing.T, items []any) []string {
	t.Helper()
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.(map[string]any)["title"].(string)
	}
	return out
}

func TestTheFilterBarMatchesAnyOfAFieldsStatuses(t *testing.T) {
	b := newBarred(t)
	b.create(t, actions.NewWorkItem{Type: "story", Title: "A"})
	b.move(t, b.create(t, actions.NewWorkItem{Type: "story", Title: "B"}), "doing")
	b.move(t, b.create(t, actions.NewWorkItem{Type: "story", Title: "C"}), "done")

	if got := b.listed(t, "?status=todo,doing"); got != "[A B]" {
		t.Fatalf("todo, doing = %s", got)
	}
	b.client.ActingAs(b.user).Get(b.base+"/views/list?status=todo,doing").AssertOK().
		AssertProp("bar.fields", []any{"status", "type", "owner", "priority"}).
		AssertProp("bar.values", map[string]any{"status": []any{"todo", "doing"}}).
		AssertProp("paging", map[string]any{"rows": 2, "total": 2})
}

func TestTheFilterBarMatchesNoValueAndTheViewer(t *testing.T) {
	b := newBarred(t)
	b.create(t, actions.NewWorkItem{Type: "story", Title: "High", Fields: map[string]any{"priority": "high", "owner": b.user.ID}})
	b.create(t, actions.NewWorkItem{Type: "story", Title: "Low", Fields: map[string]any{"priority": "low", "owner": b.ana.ID}})
	b.create(t, actions.NewWorkItem{Type: "bug", Title: "Unset"})

	if got := b.listed(t, "?priority=high,none"); got != "[High Unset]" {
		t.Fatalf("high or none = %s", got)
	}
	if got := b.listed(t, "?owner=me"); got != "[High]" {
		t.Fatalf("me = %s", got)
	}
	if got := b.listed(t, "?owner=ana,none"); got != "[Low Unset]" {
		t.Fatalf("ana or none = %s", got)
	}
	if got := b.listed(t, "?type=bug"); got != "[Unset]" {
		t.Fatalf("bug = %s", got)
	}
	// Different fields all match.
	if got := b.listed(t, "?priority=high,low&owner=ana"); got != "[Low]" {
		t.Fatalf("priority and owner = %s", got)
	}
	b.client.ActingAs(b.user).Get(b.base+"/views/list?owner=me,ana").AssertOK().
		AssertProp("bar.values.owner", []any{"me", "ana"}).
		AssertProp("bar.people", []any{map[string]any{"id": float64(b.ana.ID), "handle": "ana", "name": "Ana"}})
}

func TestTheFilterBarMatchesTextInTheTitleOrKey(t *testing.T) {
	b := newBarred(t)
	b.create(t, actions.NewWorkItem{Type: "story", Title: "Fix login"})
	b.create(t, actions.NewWorkItem{Type: "story", Title: "Signup 100%"})
	b.create(t, actions.NewWorkItem{Type: "story", Title: "Other"})

	if got := b.listed(t, "?q=LOGIN"); got != "[Fix login]" {
		t.Fatalf("login = %s", got)
	}
	if got := b.listed(t, "?q=app-3"); got != "[Other]" {
		t.Fatalf("key = %s", got)
	}
	if got := b.listed(t, "?q=0%25"); got != "[Signup 100%]" {
		t.Fatalf("percent = %s", got)
	}
	b.client.ActingAs(b.user).Get(b.base+"/views/list?q=+login+").AssertOK().AssertProp("bar.q", "login")
}

func TestTheFilterBarIgnoresWhatTheProjectHasNot(t *testing.T) {
	b := newBarred(t)
	b.create(t, actions.NewWorkItem{Type: "story", Title: "A", Fields: map[string]any{"rows": "one"}})
	b.move(t, b.create(t, actions.NewWorkItem{Type: "story", Title: "B"}), "done")

	if got := b.listed(t, "?status=todo,nope&priority=urgent&nope=1&points=3"); got != "[A]" {
		t.Fatalf("unknown = %s", got)
	}
	b.client.ActingAs(b.user).Get(b.base+"/views/list?status=nope&priority=urgent").AssertOK().
		AssertProp("bar.values", map[string]any{}).
		AssertProp("paging.total", 2)
	// A field named like a view's own param is left to the view.
	b.client.ActingAs(b.user).Get(b.base+"/views/list?rows=one").AssertOK().
		AssertProp("paging.total", 2)
}

func TestTheFilterBarNarrowsBoardAndSectionCounts(t *testing.T) {
	b := newBarred(t)
	high := b.create(t, actions.NewWorkItem{Type: "story", Title: "High", Fields: map[string]any{"priority": "high", "points": 3}})
	b.create(t, actions.NewWorkItem{Type: "bug", Title: "High Bug", Fields: map[string]any{"priority": "high", "points": 5}})
	low := b.create(t, actions.NewWorkItem{Type: "story", Title: "Low", Fields: map[string]any{"priority": "low", "points": 1}})
	b.move(t, low, "doing")
	client := b.client.ActingAs(b.user)

	client.Get(b.base+"/views/board?type=story").AssertOK().
		AssertProp("board.cells.0.0.count", 1).
		AssertProp("board.cells.0.0.items", idsOf([]*models.WorkItem{high})).
		AssertProp("board.cells.0.1.count", 1).
		AssertProp("board.cells.0.2.count", 0)
	client.Get(b.base+"/views/plan?type=story").AssertOK().
		AssertProp("sections.0.label", "High").
		AssertProp("sections.0.count", 1).
		AssertProp("sections.0.sum", 3).
		AssertProp("sections.1.count", 1).
		AssertProp("sections.1.sum", 1)
	client.Get(b.base+"/views/plan?q=bug").AssertOK().
		AssertProp("sections.0.count", 1).
		AssertProp("sections.0.sum", 5).
		AssertProp("sections.1.count", 0)
}

func TestTheFilterBarKeepsToItsFieldsWhilePaging(t *testing.T) {
	b := newBarred(t)
	b.stories(t, 130, func(i int) map[string]any {
		if i%2 == 0 {
			return map[string]any{"priority": "high"}
		}
		return nil
	})
	client := b.client.ActingAs(b.user)
	client.Get(b.base+"/views/list?priority=high").AssertOK().
		AssertProp("paging", map[string]any{"rows": 65, "total": 65})
	client.Get(b.base+"/views/board?priority=none&lane=0&column=0&after=50").ReloadOnly("items", "cell").AssertOK().
		AssertPropMissing("cell.items.15").
		AssertProp("cell.items.14", float64(b.lastStory(t)))
}

func (b barred) lastStory(t *testing.T) int64 {
	t.Helper()
	found, err := actions.SearchWorkItems(b.client.Context(), b.project, nil, "Story 129", b.user, 0, 1)
	if err != nil || len(found) != 1 {
		t.Fatalf("Story 129: %v", err)
	}
	return found[0].ID
}

func TestTheFilterBarNarrowsACalendar(t *testing.T) {
	p := newCalendar(t)
	p.dated(t, "Web", map[string]any{"starts_on": "2026-12-10", "area": "web"})
	p.dated(t, "Other", map[string]any{"starts_on": "2026-12-10"})
	p.dated(t, "Web Undated", map[string]any{"area": "web"})
	p.dated(t, "Other Undated", nil)
	client := p.client.ActingAs(p.user)

	res := client.Get(p.base+"/views/calendar?month=2026-12&area=web").AssertOK().
		AssertProp("paging", map[string]any{"rows": 1, "total": 1})
	if got := sortedTitles(t, res.Prop[[]any]("items")); got != "[Web Web Undated]" {
		t.Fatalf("web = %s", got)
	}
	res = client.Get(p.base + "/views/calendar?month=2026-12&q=other").AssertOK()
	if got := sortedTitles(t, res.Prop[[]any]("items")); got != "[Other Other Undated]" {
		t.Fatalf("other = %s", got)
	}
}
