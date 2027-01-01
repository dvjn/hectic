package feature_test

import (
	"fmt"
	"strings"
	"testing"

	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

const linksConfig = `
local h = require("hectic")
return h.project {
  key = "APP",
  name = "App",
  types = { story = { label = "Story" } },
  links = { blocks = { label = "Blocks", inverse = "Blocked By" }, related = { label = "Related" } },
  workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = { { "todo", label = "To Do" } },
      transitions = { { from = "*", to = "*" } },
    },
  },
  views = { list = h.view { label = "List", layout = "list" } },
}`

// newLinked is a project whose work items can block or relate to one another, with three stories.
func newLinked(t *testing.T) (paged, []*models.WorkItem) {
	t.Helper()
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)
	workspace, err := actions.CreateWorkspace(ctx, &user, "Team")
	if err != nil {
		t.Fatal(err)
	}
	project, err := actions.CreateProject(ctx, workspace, &user, linksConfig)
	if err != nil {
		t.Fatal(err)
	}
	p := paged{kanban{client: client, project: project, user: &user}, "/w/" + workspace.Slug + "/APP"}
	return p, p.stories(t, 3, nil)
}

// links are a work item's links as its page shows them, and its latest change.
func (p paged) links(t *testing.T, item *models.WorkItem) (links string, change map[string]any) {
	t.Helper()
	res := p.client.ActingAs(p.user).Get(fmt.Sprintf("%s/items/%d", p.base, item.Number)).AssertOK()
	var out []string
	for _, l := range res.Prop[[]any]("links") {
		m := l.(map[string]any)
		out = append(out, fmt.Sprintf("%s %s", m["label"], m["item"].(map[string]any)["key"]))
	}
	return fmt.Sprint(out), res.Prop[map[string]any]("history.changes.0")["diff"].(map[string]any)
}

func TestALinkShowsOnBothWorkItemsAndInTheirHistories(t *testing.T) {
	p, s := newLinked(t)
	client := p.client.ActingAs(p.user)
	url := fmt.Sprintf("%s/items/%d/links", p.base, s[0].Number)
	client.PostJSON(url, map[string]any{"link": "blocks", "item": s[1].ID}).AssertValid()

	links, diff := p.links(t, s[0])
	if links != "[Blocks APP-2]" || fmt.Sprint(diff["links.blocks"]) != fmt.Sprintf("map[new:%d old:<nil>]", s[1].ID) {
		t.Fatalf("APP-1: %s %v", links, diff)
	}
	links, diff = p.links(t, s[1])
	if links != "[Blocked By APP-1]" || fmt.Sprint(diff["links.blocks.inverse"]) != fmt.Sprintf("map[new:%d old:<nil>]", s[0].ID) {
		t.Fatalf("APP-2: %s %v", links, diff)
	}

	// Made from the other side, and again: the same link.
	client.PostJSON(fmt.Sprintf("%s/items/%d/links", p.base, s[1].Number), map[string]any{"link": "blocks", "inverse": true, "item": s[0].ID}).AssertValid()
	rows, err := model.Query[models.WorkItemLink]().Get(p.client.Context())
	if err != nil || len(rows) != 1 {
		t.Fatalf("links = %v, %v", rows, err)
	}

	client.Delete(fmt.Sprintf("%s/items/%d/links/%d", p.base, s[2].Number, rows[0].ID)).AssertNotFound()
	client.Delete(fmt.Sprintf("%s/items/%d/links/%d", p.base, s[1].Number, rows[0].ID)).AssertValid()
	links, diff = p.links(t, s[0])
	if links != "[]" || fmt.Sprint(diff["links.blocks"]) != fmt.Sprintf("map[new:<nil> old:%d]", s[1].ID) {
		t.Fatalf("APP-1 once removed: %s %v", links, diff)
	}
}

func TestALinkWithoutAnInverseReadsTheSameFromBoth(t *testing.T) {
	p, s := newLinked(t)
	client := p.client.ActingAs(p.user)
	for _, pair := range [][2]int{{2, 0}, {0, 2}} {
		client.PostJSON(fmt.Sprintf("%s/items/%d/links", p.base, s[pair[0]].Number), map[string]any{"link": "related", "item": s[pair[1]].ID}).AssertValid()
	}
	if links, _ := p.links(t, s[0]); links != "[Related APP-3]" {
		t.Fatalf("APP-1: %s", links)
	}
	if links, _ := p.links(t, s[2]); links != "[Related APP-1]" {
		t.Fatalf("APP-3: %s", links)
	}

	// Deleting a linked work item takes its links along.
	if err := actions.DeleteWorkItem(p.client.Context(), p.project, p.user, s[2]); err != nil {
		t.Fatal(err)
	}
	if links, _ := p.links(t, s[0]); links != "[]" {
		t.Fatalf("APP-1 after the delete: %s", links)
	}
}

func TestLinksThatAreRefused(t *testing.T) {
	p, s := newLinked(t)
	ctx := p.client.Context()
	url := fmt.Sprintf("%s/items/%d/links", p.base, s[0].Number)
	client := p.client.ActingAs(p.user)
	client.PostJSON(url, map[string]any{"link": "related", "item": s[0].ID}).AssertInvalid("item")
	client.PostJSON(url, map[string]any{"link": "related", "item": 0}).AssertInvalid("item")
	client.PostJSON(url, map[string]any{"link": "causes", "item": s[1].ID}).AssertInvalid("link")

	workspace, err := model.Find[models.Workspace](ctx, p.project.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	other, err := actions.CreateProject(ctx, &workspace, p.user, `
local h = require("hectic")
return h.project {
  key = "OTHER", name = "Other", types = { story = { label = "Story" } },
  workflows = { default = h.workflow { initial = "todo", statuses = { { "todo", label = "To Do" } }, transitions = {} } },
}`)
	if err != nil {
		t.Fatal(err)
	}
	elsewhere, err := actions.CreateWorkItem(ctx, other, p.user, actions.NewWorkItem{Type: "story", Title: "Elsewhere"})
	if err != nil {
		t.Fatal(err)
	}
	client.PostJSON(url, map[string]any{"link": "related", "item": elsewhere.ID}).AssertInvalid("item")

	viewer := p.client.Create(factories.User)
	if err := actions.AddMember(ctx, &workspace, viewer.ID, models.Member); err != nil {
		t.Fatal(err)
	}
	client.PutJSON(p.base+"/members/"+id(viewer), map[string]any{"role": "viewer"}).AssertValid()
	p.client.ActingAs(&viewer).PostJSON(url, map[string]any{"link": "related", "item": s[1].ID}).AssertForbidden()
	if links, _ := p.links(t, s[0]); links != "[]" {
		t.Fatalf("links = %s", links)
	}
}

func TestAgentsLinkWorkItems(t *testing.T) {
	tm := newAgentTeam(t)
	for _, title := range []string{"Checkout", "Payment"} {
		tm.ok(t, "create_work_item", map[string]any{"type": "story", "title": title})
	}
	pair := map[string]any{"key": "APP-2", "link": "related", "to": "APP-1"}
	tm.ok(t, "link_work_items", pair)
	links := tm.ok(t, "get_work_item", map[string]any{"key": "APP-1"})["links"].([]any)
	if len(links) != 1 || links[0].(map[string]any)["key"] != "APP-2" || links[0].(map[string]any)["label"] != "Related" {
		t.Fatalf("links = %v", links)
	}
	tm.refused(t, "link_work_items", map[string]any{"key": "APP-2", "link": "blocks", "to": "APP-1"}, `no link named "blocks"`)
	tm.ok(t, "unlink_work_items", pair)
	tm.ok(t, "unlink_work_items", pair)
	if links := tm.ok(t, "get_work_item", map[string]any{"key": "APP-1"})["links"].([]any); len(links) != 0 {
		t.Fatalf("links = %v", links)
	}
}

func TestAGuardReadsWhatBlocksAWorkItem(t *testing.T) {
	k := newKanban(t)
	ctx := k.client.Context()
	blocker := k.create(t, actions.NewWorkItem{Type: "story", Title: "Payment"})
	blocked := k.create(t, actions.NewWorkItem{Type: "story", Title: "Checkout"})
	if err := actions.LinkWorkItems(ctx, k.project, k.user, "blocks", blocker, blocked); err != nil {
		t.Fatal(err)
	}
	move := func(item *models.WorkItem, to string) error {
		return actions.TransitionWorkItem(ctx, k.project, k.user, item, actions.Move{To: to})
	}
	if err := move(blocked, "doing"); err == nil || !strings.Contains(err.Error(), "Blocked by "+blocker.Key()) {
		t.Fatalf("starting it while blocked: %v", err)
	}
	// The link holds back only the work item it's to.
	for _, to := range []string{"doing", "review", "done"} {
		if err := move(blocker, to); err != nil {
			t.Fatalf("moving the blocker to %s: %v", to, err)
		}
	}
	if err := move(blocked, "doing"); err != nil {
		t.Fatalf("starting it once its blocker is done: %v", err)
	}
}

func TestLinksAFunctionCantRead(t *testing.T) {
	client := tests.New(t)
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
    unknown = f.computed { label = "Unknown", value = function(item) return #item:links("blocks") end },
    both_ways = f.computed { label = "Both Ways", value = function(item) return #item:links("related", { inverse = true }) end },
    related = f.computed { label = "Related", value = function(item) return #item:links("related") end },
  },
  workflows = { default = h.workflow { initial = "todo", statuses = { { "todo", label = "To Do" } }, transitions = {} } },
}`)
	if err != nil {
		t.Fatal(err)
	}
	item, err := actions.CreateWorkItem(ctx, project, &user, actions.NewWorkItem{Type: "story", Title: "Story"})
	if err != nil {
		t.Fatal(err)
	}
	values, err := actions.ComputedFields(ctx, project, item, &user)
	if err != nil {
		t.Fatal(err)
	}
	if v := values["related"]; v.Err != nil || v.Value != 0.0 {
		t.Errorf("related = %+v", v)
	}
	for name, want := range map[string]string{"unknown": `no link named "blocks"`, "both_ways": "has no inverse"} {
		if v := values[name]; v.Err == nil || !strings.Contains(v.Err.Error(), want) {
			t.Errorf("%s = %+v, want %q", name, v, want)
		}
	}
}
