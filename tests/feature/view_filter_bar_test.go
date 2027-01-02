package feature_test

import (
	"fmt"
	"testing"
	"time"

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
    chosen = h.view { label = "Chosen", layout = "list", sort = { "title" }, filter_by = { "owner", "status", more = { "points" } } },
    text = h.view { label = "Text", layout = "list", filter_by = {} },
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
		AssertProp("bar.fields", []any{"status", "type", "owner", "priority", "tags", "points"}).
		AssertProp("bar.values", map[string]any{"status": []any{"todo", "doing"}}).
		AssertProp("paging", map[string]any{"rows": 2, "total": 2})
}

func TestAViewChoosesTheFieldsItsFilterBarHas(t *testing.T) {
	b := newBarred(t)
	b.create(t, actions.NewWorkItem{Type: "story", Title: "Large", Fields: map[string]any{"points": 8}})
	b.create(t, actions.NewWorkItem{Type: "bug", Title: "Small", Fields: map[string]any{"points": 1}})
	views := b.base + "/views/"

	b.client.ActingAs(b.user).Get(views+"list").AssertOK().AssertProp("bar.more", []any{"points"})
	b.client.ActingAs(b.user).Get(views+"text").AssertOK().AssertProp("bar.fields", []any{}).AssertProp("bar.more", []any{})
	b.client.ActingAs(b.user).Get(views+"chosen?points=5..").AssertOK().
		AssertProp("bar.fields", []any{"owner", "status", "points"}).
		AssertProp("bar.more", []any{"points"}).
		AssertProp("items.0.title", "Large").AssertPropMissing("items.1")
	// Type isn't among its fields.
	b.client.ActingAs(b.user).Get(views+"chosen?type=bug").AssertOK().AssertProp("bar.values", map[string]any{}).AssertProp("items.1.title", "Small")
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

// ranged is a project with tags, a list, dates, numbers, parents and work item
// fields to narrow by, on Wednesday 16 December 2026.
func newRanged(t *testing.T) barred {
	t.Helper()
	client := tests.New(t)
	client.TravelTo(time.Date(2026, 12, 16, 23, 30, 0, 0, time.UTC))
	user := client.Create(factories.User)
	workspace, err := actions.CreateWorkspace(client.Context(), &user, "Team")
	if err != nil {
		t.Fatal(err)
	}
	project, err := actions.CreateProject(client.Context(), workspace, &user, `
local h = require("hectic")
local f = require("hectic.fields")
return h.project {
  key = "APP",
  name = "App",
  types = {
    epic = { label = "Epic", children = { "story" } },
    sprint = { label = "Sprint" },
    story = { label = "Story" },
  },
  fields = {
    blocks = f.work_item { label = "Blocks", multiple = true },
    due = f.date { label = "Due" },
    no_gos = f.list { label = "No-Gos" },
    points = f.number { label = "Points" },
    section = f.date { label = "Section" },
    sprint = f.work_item { label = "Sprint", to = { "sprint" }, choices = { status = "todo" } },
  },
  workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = { { "todo", label = "To Do" }, { "done", label = "Done" } },
      transitions = { { from = "*", to = "*" } },
    },
  },
  views = {
    list = h.view { label = "List", layout = "list", query = { type = "story" }, sort = { "title" } },
    board = h.view { label = "Board", layout = "board", query = { type = "story" }, columns = "status" },
    plan = h.view { label = "Plan", layout = "backlog", query = { type = "story" } },
    sprints = h.view { label = "Sprints", layout = "backlog", query = { type = "story" }, sections = "sprint" },
    calendar = h.view { label = "Calendar", layout = "calendar", query = { type = "story" }, ends = "due" },
  },
}`)
	if err != nil {
		t.Fatal(err)
	}
	return barred{paged: paged{kanban{client: client, project: project, user: &user}, "/w/" + workspace.Slug + "/APP"}}
}

func (b barred) story(t *testing.T, title string, fields map[string]any, tags ...string) *models.WorkItem {
	t.Helper()
	return b.create(t, actions.NewWorkItem{Type: "story", Title: title, Fields: fields, Tags: tags})
}

// expect checks what the list view shows for each query string.
func (b barred) expect(t *testing.T, cases map[string]string) {
	t.Helper()
	for url, want := range cases {
		if got := b.listed(t, url); got != want {
			t.Errorf("%s = %s, want %s", url, got, want)
		}
	}
}

func TestTheFilterBarMatchesTagsAndListItems(t *testing.T) {
	b := newRanged(t)
	b.story(t, "A", map[string]any{"no_gos": []any{"No app, yet", "No email"}}, "urgent", "web")
	b.story(t, "B", map[string]any{"no_gos": []any{"No email"}}, "web")
	b.story(t, "C", nil, "a,b", `back\slash`)
	b.story(t, "D", nil, "none")
	b.story(t, "E", nil)

	b.expect(t, map[string]string{
		"?tags=urgent":                 "[A]",
		"?tags=urgent,web":             "[A B]",
		"?tags=urgent,none":            "[A E]",
		`?tags=\none`:                  "[D]",
		`?tags=a\,b`:                   "[C]",
		`?tags=back\\slash`:            "[C]",
		"?tags=a,b":                    "[]",
		"?tags=URGENT":                 "[]",
		"?tags=,":                      "[A B C D E]",
		"?tags=%00":                    "[A B C D E]",
		"?tags=%ff":                    "[A B C D E]",
		"?no_gos=No+email":             "[A B]",
		`?no_gos=No+app\,+yet`:         "[A]",
		"?no_gos=none&tags=none,a\\,b": "[C E]",
	})
	client := b.client.ActingAs(b.user)
	client.Get(b.base+`/views/list?tags=none,a\,b`).AssertOK().
		AssertProp("bar.values.tags", []any{"none", `a\,b`}).
		AssertPropMissing("held")
}

func TestTheFilterBarOffersTheTagsInUse(t *testing.T) {
	b := newRanged(t)
	b.story(t, "A", map[string]any{"no_gos": []any{"No app, yet"}}, "web", "none", "a,b")
	b.story(t, "B", nil, "web", "50%")
	client := b.client.ActingAs(b.user)
	choice := func(value, label string) map[string]any { return map[string]any{"value": value, "label": label} }

	client.Get(b.base+"/views/list?pick=tags&q=").ReloadOnly("held").AssertOK().
		AssertProp("held", []any{choice("50%", "50%"), choice(`a\,b`, "a,b"), choice(`\none`, "none"), choice("web", "web")})
	client.Get(b.base+"/views/list?pick=tags&q=WE").ReloadOnly("held").AssertProp("held", []any{choice("web", "web")})
	client.Get(b.base+"/views/list?pick=tags&q=%25").ReloadOnly("held").AssertProp("held", []any{choice("50%", "50%")})
	client.Get(b.base+"/views/list?pick=no_gos").ReloadOnly("held").AssertProp("held", []any{choice(`No app\, yet`, "No app, yet")})
	for _, pick := range []string{"points", "nope", "status", ""} {
		client.Get(b.base+"/views/list?pick="+pick).ReloadOnly("held").AssertOK().AssertProp("held", []any{})
	}

	for i := range 60 {
		b.story(t, "Many", nil, fmt.Sprintf("tag %02d", i))
	}
	client.Get(b.base+"/views/list?pick=tags&q=tag").ReloadOnly("held").
		AssertProp("held.49.label", "tag 49").
		AssertPropMissing("held.50")
}

func TestTheFilterBarMatchesDates(t *testing.T) {
	b := newRanged(t)
	for title, due := range map[string]any{
		"A Past": "2026-12-15", "B Today": "2026-12-16", "C Six Days": "2026-12-22", "D Week": "2026-12-23", "E Undated": nil,
	} {
		b.story(t, title, map[string]any{"due": due})
	}
	all := "[A Past B Today C Six Days D Week E Undated]"
	b.expect(t, map[string]string{
		"?due=before-today":              "[A Past]",
		"?due=today":                     "[B Today]",
		"?due=next-7-days":               "[B Today C Six Days]",
		"?due=before-today,none":         "[A Past E Undated]",
		"?due=2026-12-16..2026-12-22":    "[B Today C Six Days]",
		"?due=2026-12-22..":              "[C Six Days D Week]",
		"?due=..2026-12-15":              "[A Past]",
		"?due=..2026-12-15,2026-12-23..": "[A Past D Week]",
		"?due=2026-12-23..2026-12-15":    "[]",
		"?due=..":                        all,
		"?due=2026-12-16":                all,
		"?due=2026-02-30..":              all,
		"?due=0000-01-01..":              all,
		"?due=tomorrow":                  all,
		"?due=..2026-12-15..":            all,
		"?section=today":                 all,
	})
	b.client.ActingAs(b.user).Get(b.base+"/views/list?due=today,soon,..2026-01-01").AssertOK().
		AssertProp("bar.values", map[string]any{"due": []any{"today", "..2026-01-01"}})

	// A shared link keeps its meaning.
	b.client.TravelTo(time.Date(2026, 12, 23, 0, 30, 0, 0, time.UTC))
	b.expect(t, map[string]string{"?due=today": "[D Week]", "?due=before-today": "[A Past B Today C Six Days]"})
}

func TestTheFilterBarMatchesNumbers(t *testing.T) {
	b := newRanged(t)
	for title, points := range map[string]any{"A": -1, "B": 2.5, "C": 3, "D": 8, "E": nil} {
		b.story(t, title, map[string]any{"points": points})
	}
	b.expect(t, map[string]string{
		"?points=3..8":      "[C D]",
		"?points=2.5..3":    "[B C]",
		"?points=3..":       "[C D]",
		"?points=..0":       "[A]",
		"?points=-1..-1":    "[A]",
		"?points=none":      "[E]",
		"?points=8..,none":  "[D E]",
		"?points=..":        "[A B C D E]",
		"?points=3":         "[A B C D E]",
		"?points=NaN..":     "[A B C D E]",
		"?points=0x1..":     "[A B C D E]",
		"?points=1e999..":   "[A B C D E]",
		"?points=3..high":   "[A B C D E]",
		"?points=8..3":      "[]",
		"?points=x..,none":  "[E]",
		"?points=before..1": "[A B C D E]",
	})
}

func TestTheFilterBarMatchesWorkItems(t *testing.T) {
	b := newRanged(t)
	epic := b.create(t, actions.NewWorkItem{Type: "epic", Title: "Checkout"})
	one := b.create(t, actions.NewWorkItem{Type: "sprint", Title: "Sprint 1"})
	two := b.create(t, actions.NewWorkItem{Type: "sprint", Title: "Sprint 2"})
	b.move(t, one, "done")
	a := b.create(t, actions.NewWorkItem{Type: "story", Title: "A", ParentID: &epic.ID, Fields: map[string]any{"sprint": one.ID}})
	b.story(t, "B", map[string]any{"sprint": two.ID, "blocks": []any{a.ID, one.ID}})
	b.story(t, "C", map[string]any{"blocks": []any{}})

	b.expect(t, map[string]string{
		"?sprint=" + one.Key():                      "[A]",
		"?sprint=" + one.Key() + "," + two.Key():    "[A B]",
		"?sprint=" + one.Key() + ",none":            "[A C]",
		"?parent=" + epic.Key():                     "[A]",
		"?parent=none":                              "[B C]",
		"?blocks=" + a.Key():                        "[B]",
		"?blocks=none":                              "[A C]",
		"?sprint=" + epic.Key():                     "[]",
		"?sprint=APP-999,APP,app-1,APP-":            "[A B C]",
		"?sprint=APP-9999999999":                    "[A B C]",
		"?sprint=APP-999," + two.Key():              "[B]",
		"?sprint=" + one.Key() + "&parent=none":     "[]",
		"?sprint=" + two.Key() + "&q=b&blocks=none": "[]",
	})
	client := b.client.ActingAs(b.user)
	client.Get(b.base+"/views/list?sprint="+one.Key()).AssertOK().
		AssertProp("bar.items", []any{map[string]any{"id": one.ID, "key": one.Key(), "title": "Sprint 1", "type": "sprint", "icon": ""}})

	// Narrowing offers every sprint, not only those its picker would set.
	client.Get(b.base+"/views/list?pick=filter:sprint&q=").ReloadOnly("matches").
		AssertProp("matches.items.0.key", two.Key()).
		AssertProp("matches.items.1.key", one.Key()).
		AssertPropMissing("matches.items.2")
	client.Get(b.base+"/views/list?pick=filter:parent&q=check").ReloadOnly("matches").
		AssertProp("matches.items.0.key", epic.Key()).
		AssertPropMissing("matches.items.1")
	client.Get(b.base+"/views/list?pick=filter:points&q=").ReloadOnly("matches").
		AssertProp("matches.items", []any{})
}

func TestTheFilterBarNarrowsEveryLayoutByItsFieldsTogether(t *testing.T) {
	b := newRanged(t)
	sprint := b.create(t, actions.NewWorkItem{Type: "sprint", Title: "Sprint"})
	in := b.story(t, "In", map[string]any{"due": "2026-12-17", "points": 5, "sprint": sprint.ID}, "web")
	b.story(t, "Late", map[string]any{"due": "2026-12-30", "points": 5, "sprint": sprint.ID}, "web")
	b.story(t, "Small", map[string]any{"due": "2026-12-17", "points": 1, "sprint": sprint.ID}, "web")
	b.story(t, "Untagged", map[string]any{"due": "2026-12-17", "points": 5, "sprint": sprint.ID})
	b.story(t, "Unplanned", map[string]any{"due": "2026-12-17", "points": 5}, "web")
	narrowed := "?tags=web&due=next-7-days&points=3..&sprint=" + sprint.Key()
	only := idsOf([]*models.WorkItem{in})
	client := b.client.ActingAs(b.user)

	b.expect(t, map[string]string{narrowed: "[In]"})
	client.Get(b.base+"/views/plan"+narrowed).AssertOK().AssertProp("paging.total", 1)
	client.Get(b.base+"/views/board"+narrowed).AssertOK().
		AssertProp("board.cells.0.0.items", only).
		AssertProp("board.cells.0.1.count", 0)
	client.Get(b.base+"/views/sprints"+narrowed).AssertOK().
		AssertProp("sections.0.items", only).
		AssertProp("sections.1.count", 0)
	res := client.Get(b.base+"/views/calendar"+narrowed).AssertOK().AssertProp("paging.total", 0)
	if got := sortedTitles(t, res.Prop[[]any]("items")); got != "[In]" {
		t.Fatalf("calendar = %s", got)
	}
}
