package feature_test

import (
	"fmt"
	"net/url"
	"slices"
	"testing"
	"time"

	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

// newCalendar is a project with a calendar by a start and an end date, which
// refuses to move work items in the frozen area, a calendar by the end date
// alone, and a calendar by when work items were created.
func newCalendar(t *testing.T) paged {
	t.Helper()
	client := tests.New(t)
	client.TravelTo(time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC))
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
  types = { story = { label = "Story" } },
  fields = {
    starts_on = f.date { label = "Starts On" },
    ends_on = f.date { label = "Ends On" },
    area = f.select { label = "Area", options = { { "web", label = "Web" }, { "frozen", label = "Frozen" } } },
  },
  workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = { { "todo", label = "To Do" }, { "done", label = "Done" } },
      transitions = { { from = "*", to = "*" } },
    },
  },
  automations = {
    h.before { name = "Freeze", on = "work_item.update", fields = { "starts_on" }, run = function(item, change)
      if item.fields.area == "frozen" then
        return false, "Frozen work stays put"
      end
    end },
  },
  views = {
    calendar = h.view {
      label = "Calendar",
      layout = "calendar",
      starts = "starts_on",
      ends = "ends_on",
      show = { "area" },
    },
    due = h.view { label = "Due", layout = "calendar", ends = "ends_on" },
    created = h.view { label = "Created", layout = "calendar", starts = "created_at" },
  },
}`)
	if err != nil {
		t.Fatal(err)
	}
	return paged{kanban{client: client, project: project, user: &user}, "/w/" + workspace.Slug + "/APP"}
}

func (p paged) dated(t *testing.T, title string, fields map[string]any) *models.WorkItem {
	t.Helper()
	return p.create(t, actions.NewWorkItem{Type: "story", Title: title, Fields: fields})
}

func sortedTitles(t *testing.T, items []any) string {
	t.Helper()
	titles := titlesOf(t, items)
	slices.Sort(titles)
	return fmt.Sprint(titles)
}

func TestACalendarSendsTheWorkItemsOnItsMonthsWeeks(t *testing.T) {
	p := newCalendar(t)
	p.dated(t, "In December", map[string]any{"starts_on": "2026-12-10"})
	p.dated(t, "Into December", map[string]any{"starts_on": "2026-11-20", "ends_on": "2026-12-02"})
	p.dated(t, "Out of December", map[string]any{"starts_on": "2026-12-28", "ends_on": "2027-01-15"})
	p.dated(t, "Across December", map[string]any{"starts_on": "2026-11-01", "ends_on": "2027-02-01"})
	p.dated(t, "Leading Week", map[string]any{"starts_on": "2026-11-30"})
	p.dated(t, "Trailing Week", map[string]any{"starts_on": "2027-01-03"})
	p.dated(t, "November", map[string]any{"starts_on": "2026-11-10", "ends_on": "2026-11-29"})
	p.dated(t, "January", map[string]any{"starts_on": "2027-01-04"})
	p.dated(t, "Ends Before It Starts", map[string]any{"starts_on": "2026-11-20", "ends_on": "2026-11-01"})
	p.dated(t, "Ends Only", map[string]any{"ends_on": "2026-12-18"})
	p.dated(t, "Ends Only in February", map[string]any{"ends_on": "2027-02-18"})
	client := p.client.ActingAs(p.user)

	res := client.Get(p.base+"/views/calendar").AssertOK().
		AssertProp("view.layout", "calendar").
		AssertProp("view.starts", "starts_on").
		AssertProp("view.ends", "ends_on").
		AssertProp("calendar", map[string]any{"month": "2026-12", "from": "2026-11-30", "to": "2027-01-03", "today": "2026-12-16"})
	want := "[Across December Ends Only In December Into December Leading Week Out of December Trailing Week]"
	if got := sortedTitles(t, res.Prop[[]any]("items")); got != want {
		t.Fatalf("December = %s", got)
	}

	res = client.Get(p.base+"/views/calendar?month=2026-11").AssertOK().
		AssertProp("calendar.month", "2026-11").
		AssertProp("calendar.from", "2026-10-26").
		AssertProp("calendar.to", "2026-12-06")
	want = "[Across December Ends Before It Starts Into December Leading Week November]"
	if got := sortedTitles(t, res.Prop[[]any]("items")); got != want {
		t.Fatalf("November = %s", got)
	}
}

func TestACalendarByItsEndsAloneShowsEachWorkItemOnItsEnd(t *testing.T) {
	p := newCalendar(t)
	p.dated(t, "Due", map[string]any{"ends_on": "2026-12-18"})
	p.dated(t, "Spans", map[string]any{"starts_on": "2026-11-20", "ends_on": "2026-12-02"})
	p.dated(t, "Starts Only", map[string]any{"starts_on": "2026-12-10"})
	p.dated(t, "Due in January", map[string]any{"ends_on": "2027-01-18"})
	client := p.client.ActingAs(p.user)

	res := client.Get(p.base+"/views/due").AssertOK().
		AssertProp("view.starts", "").
		AssertProp("view.ends", "ends_on").
		AssertProp("paging", map[string]any{"rows": 1, "total": 1})
	if got := titlesOf(t, res.Prop[[]any]("items")); fmt.Sprint(got) != "[Spans Due Starts Only]" {
		t.Fatalf("December = %v", got)
	}
}

func TestAnUnreadableMonthIsNotFound(t *testing.T) {
	p := newCalendar(t)
	client := p.client.ActingAs(p.user)
	client.Get(p.base + "/views/calendar?month=december").AssertNotFound()
	client.Get(p.base + "/views/calendar?month=2026-13").AssertNotFound()
	client.Get(p.base + "/views/calendar?month=2026-12-01").AssertNotFound()
}

func TestACalendarListsWorkItemsWithNoDateInPages(t *testing.T) {
	p := newCalendar(t)
	p.dated(t, "Dated", map[string]any{"starts_on": "2026-12-10"})
	p.dated(t, "Ends Only", map[string]any{"ends_on": "2026-12-10"})
	p.stories(t, 120, nil)
	client := p.client.ActingAs(p.user)

	res := client.Get(p.base+"/views/calendar").AssertOK().
		AssertProp("paging", map[string]any{"rows": 100, "total": 120})
	items := res.Prop[[]any]("items")
	if len(items) != 102 || titlesOf(t, items)[0] != "Dated" || titlesOf(t, items)[1] != "Ends Only" {
		t.Fatalf("first page: %d items, %v", len(items), titlesOf(t, items)[:2])
	}

	res = client.Get(p.base+"/views/calendar?after=100").ReloadOnly("items", "paging").AssertOK().
		AssertProp("paging", map[string]any{"rows": 120, "total": 120})
	if got := titlesOf(t, res.Prop[[]any]("items")); len(got) != 20 || got[0] != "Story 100" {
		t.Fatalf("next page: %v", got)
	}

	client.Get(p.base+"/views/created").AssertOK().AssertProp("paging", map[string]any{"rows": 0, "total": 0})
}

func TestDroppingAWorkItemOnADayMovesItsSpan(t *testing.T) {
	p := newCalendar(t)
	span := p.dated(t, "Span", map[string]any{"starts_on": "2026-12-10", "ends_on": "2026-12-12"})
	undated := p.dated(t, "Undated", nil)
	client := p.client.ActingAs(p.user).WithoutRedirects()
	calendar := p.base + "/views/calendar"

	client.WithHeader("Referer", calendar).
		PutJSON(fmt.Sprintf("%s/items/%d/date", p.base, span.Number), map[string]any{"view": "calendar", "date": "2026-12-01"}).
		AssertRedirect(calendar)
	client.Get(p.base+"/items/APP-1").AssertOK().
		AssertProp("item.fields.starts_on", "2026-12-01").
		AssertProp("item.fields.ends_on", "2026-12-03")

	client.WithHeader("Referer", calendar).
		PutJSON(fmt.Sprintf("%s/items/%d/date", p.base, undated.Number), map[string]any{"view": "calendar", "date": "2026-12-20"}).
		AssertRedirect(calendar)
	client.Get(p.base+"/items/APP-2").AssertOK().
		AssertProp("item.fields.starts_on", "2026-12-20").
		AssertPropMissing("item.fields.ends_on")

	due := p.dated(t, "Due", map[string]any{"ends_on": "2026-12-18"})
	client.WithHeader("Referer", calendar).
		PutJSON(fmt.Sprintf("%s/items/%d/date", p.base, due.Number), map[string]any{"view": "calendar", "date": "2026-12-21"}).
		AssertRedirect(calendar)
	client.Get(p.base+"/items/APP-3").AssertOK().
		AssertPropMissing("item.fields.starts_on").
		AssertProp("item.fields.ends_on", "2026-12-21")

	backwards := p.dated(t, "Backwards", map[string]any{"starts_on": "2026-12-10", "ends_on": "2026-12-08"})
	client.WithHeader("Referer", calendar).
		PutJSON(fmt.Sprintf("%s/items/%d/date", p.base, backwards.Number), map[string]any{"view": "calendar", "date": "2026-12-11"}).
		AssertRedirect(calendar)
	client.Get(p.base+"/items/APP-4").AssertOK().
		AssertProp("item.fields.starts_on", "2026-12-11").
		AssertProp("item.fields.ends_on", "2026-12-09")

	undue := p.dated(t, "Undue", nil)
	client.WithHeader("Referer", p.base+"/views/due").
		PutJSON(fmt.Sprintf("%s/items/%d/date", p.base, undue.Number), map[string]any{"view": "due", "date": "2026-12-24"}).
		AssertRedirect(p.base + "/views/due")
	client.Get(p.base+"/items/APP-5").AssertOK().
		AssertPropMissing("item.fields.starts_on").
		AssertProp("item.fields.ends_on", "2026-12-24")
}

func TestACalendarDropGoesThroughHooks(t *testing.T) {
	p := newCalendar(t)
	frozen := p.dated(t, "Frozen", map[string]any{"starts_on": "2026-12-10", "area": "frozen"})
	client := p.client.ActingAs(p.user)

	client.PutJSON(fmt.Sprintf("%s/items/%d/date", p.base, frozen.Number), map[string]any{"view": "calendar", "date": "2026-12-11"}).
		AssertInvalidMessage("change", "Frozen work stays put")
	client.Get(p.base+"/items/APP-1").AssertProp("item.fields.starts_on", "2026-12-10")
}

func TestACalendarByATimestampIsReadOnly(t *testing.T) {
	p := newCalendar(t)
	item := p.dated(t, "Made Today", nil)
	client := p.client.ActingAs(p.user)

	res := client.Get(p.base+"/views/created").AssertOK().AssertProp("view.starts", "created_at")
	if got := sortedTitles(t, res.Prop[[]any]("items")); got != "[Made Today]" {
		t.Fatalf("created = %s", got)
	}
	client.Get(p.base+"/views/created?month=2026-11").AssertOK().AssertProp("items", []any{})

	client.PutJSON(fmt.Sprintf("%s/items/%d/date", p.base, item.Number), map[string]any{"view": "created", "date": "2026-12-11"}).
		AssertInvalid("date")
	client.PutJSON(fmt.Sprintf("%s/items/%d/date", p.base, item.Number), map[string]any{"view": "calendar", "date": "soon"}).
		AssertInvalid("date")
	client.PutJSON(fmt.Sprintf("%s/items/%d/date", p.base, item.Number), map[string]any{"view": "nope", "date": "2026-12-11"}).
		AssertInvalid("view")
}

func TestViewersCantDropOnACalendar(t *testing.T) {
	p := newCalendar(t)
	item := p.dated(t, "Mine", map[string]any{"starts_on": "2026-12-10"})
	ctx := p.client.Context()
	viewer := p.client.Create(factories.User)
	workspace, err := model.Find[models.Workspace](ctx, p.project.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if err := actions.AddMember(ctx, &workspace, viewer.ID, models.Member); err != nil {
		t.Fatal(err)
	}
	p.client.ActingAs(p.user).Put(p.base+"/members/"+id(viewer), url.Values{"role": {"viewer"}}).AssertValid()

	p.client.ActingAs(&viewer).
		PutJSON(fmt.Sprintf("%s/items/%d/date", p.base, item.Number), map[string]any{"view": "calendar", "date": "2026-12-11"}).
		AssertForbidden()
	p.client.ActingAs(p.user).Get(p.base+"/items/APP-1").AssertProp("item.fields.starts_on", "2026-12-10")
}
