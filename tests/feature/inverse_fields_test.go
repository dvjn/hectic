package feature_test

import (
	"fmt"
	"io/fs"
	"strings"
	"testing"

	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/examples"
	"app/models"
	"app/tests"
)

// inverseConfig has a pair of each shape: many to many, one to many, one to
// one, and a field that is its own inverse.
const inverseConfig = `
local h = require("hectic")
local f = require("hectic.fields")
return h.project {
  key = "APP",
  name = "App",
  types = { story = { label = "Story" }, sprint = { label = "Sprint" } },
  fields = {
    blocks = f.work_item { label = "Blocks", multiple = true, inverse = "blocked_by" },
    blocked_by = f.work_item { label = "Blocked By", multiple = true, statuses = { "todo" } },
    sprint = f.work_item { label = "Sprint", types = { "story" }, to = { "sprint" }, inverse = "stories" },
    stories = f.work_item { label = "Stories", multiple = true },
    replaces = f.work_item { label = "Replaces", inverse = "replaced_by" },
    replaced_by = f.work_item { label = "Replaced By" },
    related = f.work_item { label = "Related", multiple = true, inverse = "related" },
    log = f.text { label = "Log" },
  },
  workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = { { "todo", label = "To Do" }, { "done", label = "Done" } },
      transitions = { { from = "*", to = "*" } },
    },
  },
  automations = {
    h.before {
      name = "Full Sprint",
      on = "work_item.update",
      fields = { "stories" },
      run = function(sprint) return #(sprint.fields.stories or {}) <= 2, "the sprint is full" end,
    },
    h.after {
      name = "Log Blockers",
      on = "work_item.update",
      fields = { "blocked_by" },
      run = function(item, change)
        item:update { fields = { log = (item.fields.log or "") .. #(change.old.fields.blocked_by or {}) .. ">" .. #(item.fields.blocked_by or {}) .. " " } }
      end,
    },
  },
  views = {
    list = h.view { label = "List", layout = "list" },
    blocked = h.view { label = "Blocked", layout = "list", query = { blocked_by = { status = "todo" } } },
  },
}`

type pairs struct {
	paged
	t *testing.T
}

func newPairs(t *testing.T) pairs {
	t.Helper()
	return pairsIn(t, inverseConfig)
}

// pairsIn is a project with the given config.
func pairsIn(t *testing.T, config string) pairs {
	t.Helper()
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)
	workspace, err := actions.CreateWorkspace(ctx, &user, "Team")
	if err != nil {
		t.Fatal(err)
	}
	project, err := actions.CreateProject(ctx, workspace, &user, config)
	if err != nil {
		t.Fatal(err)
	}
	return pairs{paged{kanban{client: client, project: project, user: &user}, "/w/" + workspace.Slug + "/" + project.Key}, t}
}

func (p pairs) add(typ, title string, fields map[string]any) *models.WorkItem {
	p.t.Helper()
	return p.create(p.t, actions.NewWorkItem{Type: typ, Title: title, Fields: fields})
}

func (p pairs) set(item *models.WorkItem, field string, v any) error {
	return actions.UpdateWorkItem(p.client.Context(), p.project, p.user, item, actions.WorkItemEdit{Fields: map[string]any{field: v}})
}

func (p pairs) must(err error) {
	p.t.Helper()
	if err != nil {
		p.t.Fatal(err)
	}
}

// holds checks what a field holds once saved, as the titles of its work items.
func (p pairs) holds(item *models.WorkItem, field, want string) {
	p.t.Helper()
	ctx := p.client.Context()
	now, err := model.Find[models.WorkItem](ctx, item.ID)
	p.must(err)
	var titles []string
	list, ok := now.Fields.V[field].([]any)
	if !ok && now.Fields.V[field] != nil {
		list = []any{now.Fields.V[field]}
	}
	for _, id := range list {
		t, err := model.Find[models.WorkItem](ctx, int64(id.(float64)))
		p.must(err)
		titles = append(titles, t.Title)
	}
	if got := strings.Join(titles, " "); got != want {
		p.t.Errorf("%s's %s = %q, want %q", item.Title, field, got, want)
	}
}

func (p pairs) refused(err error, want string) {
	p.t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		p.t.Errorf("error = %v, want %q", err, want)
	}
}

func TestBothSidesOfAPairChangeTogether(t *testing.T) {
	p := newPairs(t)
	a, b := p.add("story", "a", nil), p.add("story", "b", nil)
	c := p.add("story", "c", map[string]any{"blocks": []any{a.ID}})
	p.holds(a, "blocked_by", "c")

	p.must(p.set(a, "blocks", []any{b.ID, c.ID}))
	p.holds(b, "blocked_by", "a")
	p.holds(c, "blocked_by", "a")
	p.must(p.set(b, "blocked_by", []any{c.ID}))
	p.holds(a, "blocks", "c")
	p.holds(c, "blocks", "a b")

	p.must(p.set(a, "related", []any{b.ID}))
	p.holds(b, "related", "a")
	p.must(p.set(b, "related", nil))
	p.holds(a, "related", "")
}

func TestAWorkItemThatHoldsOneLeavesTheOneItHeld(t *testing.T) {
	p := newPairs(t)
	one, two := p.add("sprint", "one", nil), p.add("sprint", "two", nil)
	a := p.add("story", "a", map[string]any{"sprint": one.ID})
	p.holds(one, "stories", "a")
	p.must(p.set(two, "stories", []any{a.ID}))
	p.holds(a, "sprint", "two")
	p.holds(one, "stories", "")

	b, c := p.add("story", "b", nil), p.add("story", "c", nil)
	p.must(p.set(b, "replaces", a.ID))
	p.must(p.set(c, "replaces", a.ID))
	p.holds(a, "replaced_by", "c")
	p.holds(b, "replaces", "")
}

func TestTheOtherSidesRulesHold(t *testing.T) {
	p := newPairs(t)
	sprint := p.add("sprint", "sprint", nil)
	var s []*models.WorkItem
	for _, title := range []string{"a", "b", "c"} {
		s = append(s, p.add("story", title, nil))
	}
	p.refused(p.set(s[0], "sprint", s[1].ID), "must be work items of type sprint")
	p.refused(p.set(s[0], "blocks", []any{s[0].ID}), "can't hold the work item itself")
	p.must(p.set(s[0], "sprint", sprint.ID))
	p.must(p.set(s[1], "sprint", sprint.ID))
	p.refused(p.set(s[2], "sprint", sprint.ID), "fields.sprint: APP-1: the sprint is full")
	p.holds(s[2], "sprint", "")

	// Blocked By applies only in To Do, so leaving it clears both sides.
	p.must(p.set(s[0], "blocks", []any{s[1].ID}))
	p.must(actions.TransitionWorkItem(p.client.Context(), p.project, p.user, s[1], actions.Move{To: "done"}))
	p.holds(s[0], "blocks", "")
	p.refused(p.set(s[0], "blocks", []any{s[1].ID}), "fields.blocks: APP-3: Blocked By doesn't apply in done")
}

func TestHooksRunForTheOtherSideOnce(t *testing.T) {
	p := newPairs(t)
	a, b := p.add("story", "a", nil), p.add("story", "b", nil)
	p.must(p.set(a, "blocks", []any{b.ID}))
	p.must(p.set(b, "blocked_by", nil))
	now, err := model.Find[models.WorkItem](p.client.Context(), b.ID)
	p.must(err)
	if now.Fields.V["log"] != "0>1 1>0 " {
		t.Errorf("log = %q", now.Fields.V["log"])
	}
}

func TestDeletingAWorkItemInAPair(t *testing.T) {
	p := newPairs(t)
	ctx := p.client.Context()
	sprint := p.add("sprint", "sprint", nil)
	a := p.add("story", "a", map[string]any{"sprint": sprint.ID})
	b := p.add("story", "b", map[string]any{"blocks": []any{a.ID}})
	p.refused(actions.DeleteWorkItem(ctx, p.project, p.user, sprint), "1 work item points to it as its sprint")
	p.must(actions.DeleteWorkItem(ctx, p.project, p.user, a))
	p.holds(sprint, "stories", "")
	p.holds(b, "blocks", "")
}

func TestViewsReadTheOtherSide(t *testing.T) {
	p := newPairs(t)
	a, b := p.add("story", "a", nil), p.add("story", "b", nil)
	p.must(p.set(a, "blocks", []any{b.ID}))
	items := p.client.ActingAs(p.user).Get(p.base + "/views/blocked").AssertOK().Prop[[]any]("items")
	if len(items) != 1 || items[0].(map[string]any)["title"] != "b" {
		t.Errorf("blocked = %v", items)
	}
}

func TestSavingAConfigPairsWhatItsFieldsHold(t *testing.T) {
	p := newPairs(t)
	ctx := p.client.Context()
	apart := strings.NewReplacer(`, inverse = "blocked_by"`, "", `, inverse = "stories"`, "", `inverse = "replaced_by"`, "").Replace(inverseConfig)
	p.must(actions.SaveProjectConfig(ctx, p.project, p.user, apart))
	a, b, c := p.add("story", "a", nil), p.add("story", "b", nil), p.add("story", "c", nil)
	p.must(p.set(a, "blocks", []any{b.ID}))
	p.must(p.set(a, "blocked_by", []any{c.ID}))
	p.holds(b, "blocked_by", "")
	p.must(p.set(a, "replaces", c.ID))
	p.must(p.set(b, "replaces", c.ID))

	p.refused(actions.SaveProjectConfig(ctx, p.project, p.user, inverseConfig), "holds one work item, and APP-3 is the replaces of 2")
	p.must(p.set(b, "replaces", nil))
	p.must(actions.SaveProjectConfig(ctx, p.project, p.user, inverseConfig))
	p.holds(b, "blocked_by", "a")
	p.holds(c, "blocks", "a")
	p.holds(c, "replaced_by", "a")
}

func TestAddingAndRemovingLinksOnAPage(t *testing.T) {
	p := newPairs(t)
	a, b, c := p.add("story", "a", nil), p.add("story", "b", nil), p.add("story", "c", nil)
	client := p.client.ActingAs(p.user)
	url := func(item *models.WorkItem) string { return fmt.Sprintf("%s/items/%d", p.base, item.Number) }
	client.PostJSON(url(a)+"/links", map[string]any{"field": "blocks", "item": b.ID}).AssertValid()
	client.PostJSON(url(b)+"/links", map[string]any{"field": "blocked_by", "item": c.ID}).AssertValid()
	p.holds(b, "blocked_by", "a c")
	client.Get(url(b)).AssertOK().
		AssertProp("links.0.field", "blocked_by").
		AssertProp("links.0.items.0.key", "APP-1").
		AssertProp("links.0.items.1.key", "APP-3").
		AssertPropMissing("links.1")

	client.Delete(fmt.Sprintf("%s/links/blocked_by/%d", url(b), a.ID)).AssertValid()
	p.holds(a, "blocks", "")
	p.holds(b, "blocked_by", "c")
	client.PostJSON(url(a)+"/links", map[string]any{"field": "blocks", "item": a.ID}).AssertInvalid("fields.blocks")
	client.PostJSON(url(a)+"/links", map[string]any{"field": "log", "item": b.ID}).AssertNotFound()

	viewer := p.client.Create(factories.User)
	workspace, err := model.Find[models.Workspace](p.client.Context(), p.project.WorkspaceID)
	p.must(err)
	p.must(actions.AddMember(p.client.Context(), &workspace, viewer.ID, models.Member))
	client.PutJSON(p.base+"/members/"+id(viewer), map[string]any{"role": "viewer"}).AssertValid()
	p.client.ActingAs(&viewer).PostJSON(url(a)+"/links", map[string]any{"field": "blocks", "item": b.ID}).AssertForbidden()
}

func TestTheScrumExamplesSprintsListTheirWork(t *testing.T) {
	source, _ := fs.ReadFile(examples.Configs, "scrum.lua")
	p := pairsIn(t, string(source))
	first := p.add("sprint", "", map[string]any{"starts_on": "2027-01-04", "ends_on": "2027-01-15", "goal": "Ship"})
	story := p.add("story", "story", map[string]any{"points": 3})
	p.must(p.set(story, "sprint", first.ID))
	p.holds(first, "work", "story")
	p.client.ActingAs(p.user).Get(p.base+"/items/SPRINT-1").AssertOK().
		AssertProp("links.0.field", "work").
		AssertProp("links.0.items.0.key", "MOBILE-1")

	bug := p.add("bug", "bug", nil)
	p.refused(p.set(first, "work", []any{story.ID, bug.ID}), "Estimate before planning into a sprint")

	ctx := p.client.Context()
	for _, to := range []string{"active", "done"} {
		p.must(actions.TransitionWorkItem(ctx, p.project, p.user, first, actions.Move{To: to}))
	}
	next, err := model.Query[models.WorkItem]().WhereEq("title", "Sprint 2").First(ctx)
	p.must(err)
	p.holds(first, "work", "")
	p.holds(&next, "work", "story")
}
