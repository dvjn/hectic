package feature_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

const agentConfig = `
local h = require("hectic")
local f = require("hectic.fields")
local work_items = require("hectic.work_items")

return h.project {
  key = "APP",
  name = "App",
  types = {
    story = { label = "Story", children = { "task" } },
    task = { label = "Task" },
  },
  fields = {
    owner = f.user { label = "Owner" },
    size = f.select { label = "Size", options = { { "small", label = "Small" }, { "large", label = "Large" } } },
  },
  workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = { { "todo", label = "To Do" }, { "done", label = "Done" } },
      transitions = { { "finish", label = "Finish", from = "todo", to = "done", requires = { "size" } }, { from = "*", to = "*" } },
    },
  },
  automations = {
    h.after { name = "Note Done", description = "Notes it", on = "work_item.transition", types = { "task" }, to = "done", run = function() end },
    h.schedule { name = "Nightly", when = "daily 03:00", run = function() end },
    h.command {
      name = "Split",
      types = { "story" },
      input = f.text { label = "Subtask" },
      run = function(item, input)
        work_items.create { type = "task", parent = item, title = input }
      end,
    },
  },
}`

// agentTeam is a workspace with the App project, its creator, who connects
// an agent, and a member who can only view App.
type agentTeam struct {
	client    *laraveltest.Client
	workspace *models.Workspace
	project   *models.Project
	user      models.User
	token     string
}

func newAgentTeam(t *testing.T) agentTeam {
	t.Helper()
	client := tests.New(t)
	user := client.Create(factories.User)
	workspace, err := actions.CreateWorkspace(client.Context(), &user, "Acme")
	if err != nil {
		t.Fatal(err)
	}
	project, err := actions.CreateProject(client.Context(), workspace, &user, agentConfig)
	if err != nil {
		t.Fatal(err)
	}
	_, tokens := connectAgent(t, client, &user)
	return agentTeam{client: client, workspace: workspace, project: project, user: user, token: tokens["access_token"].(string)}
}

// toolResult is what a tool call answered: its structured result, or the
// error it reported.
type toolResult struct {
	Data  map[string]any
	Error string
}

func call(t *testing.T, client *laraveltest.Client, token, tool string, args map[string]any) toolResult {
	t.Helper()
	body, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": tool, "arguments": args},
	})
	res := client.WithToken(token).
		WithHeader("Accept", "application/json, text/event-stream").
		WithHeader("Mcp-Protocol-Version", "2025-06-18").
		PostBody("/mcp", "application/json", body).
		AssertOK()
	var reply struct {
		Result struct {
			IsError           bool             `json:"isError"`
			Content           []map[string]any `json:"content"`
			StructuredContent map[string]any   `json:"structuredContent"`
		} `json:"result"`
		Error map[string]any `json:"error"`
	}
	if err := json.Unmarshal([]byte(res.Body), &reply); err != nil {
		t.Fatalf("decode %s: %v", res.Body, err)
	}
	if reply.Error != nil {
		t.Fatalf("%s: protocol error %v", tool, reply.Error)
	}
	if reply.Result.IsError {
		text, _ := reply.Result.Content[0]["text"].(string)
		return toolResult{Error: text}
	}
	return toolResult{Data: reply.Result.StructuredContent}
}

func (tm agentTeam) call(t *testing.T, tool string, args map[string]any) toolResult {
	t.Helper()
	if args == nil {
		args = map[string]any{}
	}
	if _, ok := args["workspace"]; !ok && tool != "list_workspaces" && tool != "read_config_docs" {
		args["workspace"] = tm.workspace.Slug
	}
	if _, ok := args["project"]; !ok && !slices.Contains([]string{"list_workspaces", "list_projects", "read_config_docs", "check_project_config", "create_project"}, tool) {
		args["project"] = "APP"
	}
	return call(t, tm.client, tm.token, tool, args)
}

func (tm agentTeam) ok(t *testing.T, tool string, args map[string]any) map[string]any {
	t.Helper()
	r := tm.call(t, tool, args)
	if r.Error != "" {
		t.Fatalf("%s: %s", tool, r.Error)
	}
	return r.Data
}

func (tm agentTeam) refused(t *testing.T, tool string, args map[string]any, want string) {
	t.Helper()
	r := tm.call(t, tool, args)
	if !strings.Contains(r.Error, want) {
		t.Fatalf("%s: got %q (data %v), want an error with %q", tool, r.Error, r.Data, want)
	}
}

func TestAnAgentReadsProjects(t *testing.T) {
	tm := newAgentTeam(t)

	projects := tm.ok(t, "list_projects", nil)["projects"].([]any)
	if len(projects) != 1 || projects[0].(map[string]any)["key"] != "APP" {
		t.Fatalf("projects = %v", projects)
	}
	project := tm.ok(t, "get_project", nil)
	if project["role"] != "maintainer" || len(project["types"].([]any)) != 2 || len(project["commands"].([]any)) != 1 {
		t.Fatalf("project = %v", project)
	}
	automations := project["automations"].(map[string]any)
	hook := automations["hooks"].([]any)[0].(map[string]any)
	job := automations["jobs"].([]any)[0].(map[string]any)
	if hook["name"] != "Note Done" || hook["description"] != "Notes it" || hook["runs"] != "after work_item.transition" || hook["to"].([]any)[0] != "done" ||
		job["schedule"] != "daily 03:00" || len(automations["commands"].([]any)) != 1 {
		t.Fatalf("automations = %v", automations)
	}
	tm.refused(t, "get_project", map[string]any{"project": "NOPE"}, `no project "NOPE"`)
	tm.refused(t, "list_projects", map[string]any{"workspace": "elsewhere"}, `no workspace "elsewhere"`)
}

func TestAnAgentSearchesPageByPage(t *testing.T) {
	tm := newAgentTeam(t)
	for _, title := range []string{"Cart", "Checkout", "Search"} {
		tm.ok(t, "create_work_item", map[string]any{"type": "task", "title": title})
	}

	first := tm.ok(t, "search_work_items", map[string]any{"text": "c", "limit": 2})
	items := first["work_items"].([]any)
	if len(items) != 2 || items[0].(map[string]any)["title"] != "Search" || first["cursor"] == nil {
		t.Fatalf("first page = %v", first)
	}
	second := tm.ok(t, "search_work_items", map[string]any{"text": "c", "limit": 2, "cursor": first["cursor"]})
	items = second["work_items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["title"] != "Cart" || second["cursor"] != nil {
		t.Fatalf("second page = %v", second)
	}
}

func TestAnAgentSeesACalendarAndSearchesIt(t *testing.T) {
	tm := newAgentTeam(t)
	v := tm.ok(t, "get_project_config", nil)["version"].(float64)
	tm.ok(t, "edit_project_config", map[string]any{"version": v, "edits": []map[string]any{
		{"old": "  fields = {", "new": "  fields = {\n    due = f.date { label = \"Due\" },"},
		{"old": "  automations = {", "new": `  views = {
    due = h.view { label = "Due", layout = "calendar", ends = "due", query = { type = "story" } },
  },
  automations = {`},
	}})
	tm.ok(t, "create_work_item", map[string]any{"type": "story", "title": "Next Year", "fields": map[string]any{"due": "2027-06-01"}})
	tm.ok(t, "create_work_item", map[string]any{"type": "story", "title": "Undated"})
	tm.ok(t, "create_work_item", map[string]any{"type": "task", "title": "Task", "fields": map[string]any{"due": "2026-12-20"}})

	view := tm.ok(t, "get_project", nil)["views"].([]any)[0].(map[string]any)
	if view["layout"] != "calendar" || view["ends"] != "due" || view["starts"] != nil {
		t.Fatalf("view = %v", view)
	}
	var titles []any
	for _, it := range tm.ok(t, "search_work_items", map[string]any{"view": "due"})["work_items"].([]any) {
		titles = append(titles, it.(map[string]any)["title"])
	}
	if fmt.Sprint(titles) != "[Undated Next Year]" {
		t.Fatalf("calendar = %v", titles)
	}
}

func TestAnAgentReadsComputedFieldsOfEachKind(t *testing.T) {
	tm := newAgentTeam(t)
	v := tm.ok(t, "get_project_config", nil)["version"].(float64)
	tm.ok(t, "edit_project_config", map[string]any{"version": v, "edits": []map[string]any{{"old": "  fields = {", "new": `  fields = {
    day = f.computed { label = "Day", value = function(item) return require("hectic.query").today() end },
    length = f.computed { label = "Length", value = function(item) return require("hectic.time").hours(36) end },`}}})
	key := tm.ok(t, "create_work_item", map[string]any{"type": "task", "title": "Cart"})["work_item"].(map[string]any)["key"]
	computed := tm.ok(t, "get_work_item", map[string]any{"key": key})["computed"].(map[string]any)
	if day, _ := computed["day"].(string); len(day) != len("2026-12-10") || computed["length"] != "36h0m0s" {
		t.Fatalf("computed = %v", computed)
	}
}

func TestAnAgentSearchesABuiltInView(t *testing.T) {
	tm := newAgentTeam(t)
	tm.ok(t, "create_work_item", map[string]any{"type": "task", "title": "Cart"})
	for _, v := range tm.ok(t, "get_project", nil)["views"].([]any) {
		name := v.(map[string]any)["name"]
		if found := tm.ok(t, "search_work_items", map[string]any{"view": name})["work_items"].([]any); len(found) != 1 {
			t.Fatalf("%s = %v", name, found)
		}
	}
	tm.refused(t, "search_work_items", map[string]any{"view": "nope"}, `no view "nope"`)
}

func TestAnAgentSearchesByQuickFilters(t *testing.T) {
	tm := newAgentTeam(t)
	v := tm.ok(t, "get_project_config", nil)["version"].(float64)
	tm.ok(t, "edit_project_config", map[string]any{"version": v, "edits": []map[string]any{
		{"old": "local f = require(\"hectic.fields\")", "new": "local f = require(\"hectic.fields\")\nlocal q = require(\"hectic.query\")"},
		{"old": "  automations = {", "new": `  filters = {
    mine = h.filter { label = "Mine", where = { owner = q.me() } },
    large = h.filter { label = "Large", where = { size = "large" } },
  },
  views = { all = h.view { label = "All", layout = "list", filters = { "mine" } } },
  automations = {`},
	}})
	handle := tm.user.Handle
	tm.ok(t, "create_work_item", map[string]any{"type": "story", "title": "Mine Large", "fields": map[string]any{"owner": handle, "size": "large"}})
	tm.ok(t, "create_work_item", map[string]any{"type": "story", "title": "Mine Small", "fields": map[string]any{"owner": handle, "size": "small"}})
	tm.ok(t, "create_work_item", map[string]any{"type": "story", "title": "Large"})

	if got := fmt.Sprint(tm.ok(t, "get_project", nil)["filters"]); got != "[map[label:Large name:large] map[label:Mine name:mine]]" {
		t.Fatalf("filters = %s", got)
	}
	if got := fmt.Sprint(tm.ok(t, "get_project", nil)["views"]); got != "[map[filters:[mine] label:All layout:list name:all]]" {
		t.Fatalf("views = %s", got)
	}
	var titles []any
	for _, it := range tm.ok(t, "search_work_items", map[string]any{"filters": []string{"mine", "large"}})["work_items"].([]any) {
		titles = append(titles, it.(map[string]any)["title"])
	}
	if fmt.Sprint(titles) != "[Mine Large]" {
		t.Fatalf("mine and large = %v", titles)
	}
	tm.refused(t, "search_work_items", map[string]any{"filters": []string{"nope"}}, `no quick filter "nope"`)
}

func TestAnAgentWorksOnWorkItems(t *testing.T) {
	tm := newAgentTeam(t)
	handle := tm.user.Handle

	story := tm.ok(t, "create_work_item", map[string]any{"type": "story", "title": "Checkout"})["work_item"].(map[string]any)
	task := tm.ok(t, "create_work_item", map[string]any{
		"type": "task", "title": "Cart", "parent": story["key"], "fields": map[string]any{"owner": handle},
	})["work_item"].(map[string]any)
	if task["key"] != "APP-2" || task["parent"].(map[string]any)["key"] != "APP-1" {
		t.Fatalf("task = %v", task)
	}
	if owner := task["fields"].(map[string]any)["owner"].(map[string]any); owner["handle"] != "@"+handle {
		t.Fatalf("owner = %v", owner)
	}

	tm.refused(t, "transition_work_item", map[string]any{"key": "APP-2", "to": "done", "via": "finish"}, "size")
	tm.ok(t, "update_work_item", map[string]any{"key": "APP-2", "fields": map[string]any{"size": "small"}, "comment": "Sized"})
	done := tm.ok(t, "transition_work_item", map[string]any{"key": "APP-2", "to": "done", "via": "finish"})["work_item"].(map[string]any)
	if done["status"] != "done" {
		t.Fatalf("done = %v", done)
	}

	tm.ok(t, "run_command", map[string]any{"key": "APP-1", "command": "Split", "input": "Payment"})
	got := tm.ok(t, "get_work_item", map[string]any{"key": "APP-1"})
	children := got["children"].([]any)
	if len(children) != 2 || children[1].(map[string]any)["title"] != "Payment" {
		t.Fatalf("children = %v", children)
	}

	history := tm.ok(t, "get_work_item", map[string]any{"key": "APP-2"})["history"].([]any)
	latest := history[0].(map[string]any)
	if latest["to"] != "done" || latest["by"] != "@"+handle || latest["via"] != "Test Agent" {
		t.Fatalf("latest change = %v", latest)
	}
}

func TestHistoryNamesPeopleByHandleAndWorkItemsByKey(t *testing.T) {
	tm := newAgentTeam(t)
	handle := tm.user.Handle
	tm.ok(t, "create_work_item", map[string]any{"type": "story", "title": "Checkout"})
	tm.ok(t, "create_work_item", map[string]any{"type": "story", "title": "Payment"})
	tm.ok(t, "create_work_item", map[string]any{"type": "task", "title": "Cart", "parent": "APP-1"})
	tm.ok(t, "update_work_item", map[string]any{"key": "APP-3", "parent": "APP-2", "fields": map[string]any{"owner": "@" + handle, "size": "small"}})

	history := tm.ok(t, "get_work_item", map[string]any{"key": "APP-3"})["history"].([]any)
	changes := history[0].(map[string]any)["changes"].(map[string]any)
	for key, want := range map[string]map[string]any{
		"parent":       {"old": "APP-1", "new": "APP-2"},
		"fields.owner": {"old": nil, "new": "@" + handle},
		"fields.size":  {"old": nil, "new": "small"},
	} {
		if got, _ := changes[key].(map[string]any); !maps.Equal(got, want) {
			t.Errorf("%s = %v, want %v", key, changes[key], want)
		}
	}
}

func TestRefusedChangesSayWhy(t *testing.T) {
	tm := newAgentTeam(t)

	tm.refused(t, "create_work_item", map[string]any{"type": "task", "title": ""}, "title: can't be empty")
	tm.refused(t, "create_work_item", map[string]any{"type": "epic", "title": "Big"}, `no type named "epic"`)
	tm.refused(t, "create_work_item", map[string]any{"type": "task", "title": "Cart", "fields": map[string]any{"owner": "nobody"}}, "no member @nobody")
	tm.refused(t, "update_work_item", map[string]any{"key": "APP-99", "title": "Gone"}, "no work item APP-99")
}

func TestAViewerCantChangeWorkItems(t *testing.T) {
	tm := newAgentTeam(t)
	viewer := tm.client.Create(factories.User)
	ctx := tm.client.Context()
	if err := actions.AddMember(ctx, tm.workspace, viewer.ID, models.Member); err != nil {
		t.Fatal(err)
	}
	if err := actions.SetProjectRole(ctx, tm.project, viewer.ID, models.Viewer); err != nil {
		t.Fatal(err)
	}
	_, tokens := connectAgent(t, tm.client, &viewer)
	as := tm
	as.token = tokens["access_token"].(string)

	as.ok(t, "search_work_items", nil)
	as.refused(t, "create_work_item", map[string]any{"type": "task", "title": "Cart"}, "needs the editor role")
	as.refused(t, "get_project_config", nil, "needs the maintainer role")
}

func TestAMaintainerEditsTheConfig(t *testing.T) {
	tm := newAgentTeam(t)

	config := tm.ok(t, "get_project_config", nil)
	if !strings.Contains(config["source"].(string), `key = "APP"`) {
		t.Fatalf("config = %v", config)
	}
	v := config["version"].(float64)
	tm.refused(t, "save_project_config", map[string]any{"version": v, "source": "return 1"}, "doesn't load")
	tm.refused(t, "save_project_config", map[string]any{"source": actions.StarterConfig("APP", "App")}, `missing properties: ["version"]`)
	saved := tm.ok(t, "save_project_config", map[string]any{"version": v, "source": actions.StarterConfig("APP", "App")})
	if saved["version"] != v+1 {
		t.Fatalf("saved = %v, was %v", saved, v)
	}
	tm.refused(t, "save_project_config", map[string]any{"version": v, "source": actions.StarterConfig("APP", "App")}, "the config changed since version")
}

func TestAMaintainerEditsPartOfTheConfig(t *testing.T) {
	tm := newAgentTeam(t)
	v := tm.ok(t, "get_project_config", nil)["version"].(float64)
	edit := func(edits ...map[string]any) map[string]any {
		return map[string]any{"version": v, "edits": edits}
	}

	tm.refused(t, "edit_project_config", edit(map[string]any{"old": `name = "Nope"`, "new": `name = "Shop"`}), "isn't in the config")
	tm.refused(t, "edit_project_config", edit(map[string]any{"old": `label = "`, "new": `label = "X`}), "appears")
	tm.refused(t, "edit_project_config", edit(map[string]any{"old": `key = "APP",`, "new": `key = 1,`}), "doesn't load")

	saved := tm.ok(t, "edit_project_config", edit(
		map[string]any{"old": `name = "App"`, "new": `name = "Shop"`},
		map[string]any{"old": `{ "large", label = "Large" }`, "new": `{ "large", label = "Large" }, { "huge", label = "Huge" }`},
	))
	if saved["version"] != v+1 {
		t.Fatalf("saved = %v", saved)
	}
	project := tm.ok(t, "get_project", nil)
	if project["name"] != "Shop" || !strings.Contains(fmt.Sprint(project["fields"]), "huge") {
		t.Fatalf("project = %v", project)
	}
	tm.refused(t, "edit_project_config", edit(map[string]any{"old": `name = "Shop"`, "new": `name = "Store"`}), "the config changed since version")
}

func TestAnAgentCreatesAProject(t *testing.T) {
	tm := newAgentTeam(t)

	index := tm.ok(t, "read_config_docs", nil)
	if !strings.Contains(index["page"].(string), "h.project") || !slices.Contains(index["pages"].([]any), any("fields")) || !slices.Contains(index["examples"].([]any), any("examples/scrum")) {
		t.Fatalf("index = %v", index)
	}
	if page := tm.ok(t, "read_config_docs", map[string]any{"page": "examples/scrum"})["page"].(string); !strings.Contains(page, "h.project") {
		t.Fatalf("example = %s", page)
	}
	tm.refused(t, "read_config_docs", map[string]any{"page": "../go.mod"}, `no page "../go.mod"`)

	ops := strings.Replace(agentConfig, `key = "APP"`, `key = "OPS"`, 1)
	if r := tm.ok(t, "check_project_config", map[string]any{"source": "return 1"}); r["loads"] != false || r["problems"] == "" {
		t.Fatalf("bad config = %v", r)
	}
	checked := tm.ok(t, "check_project_config", map[string]any{"source": ops})
	if checked["loads"] != true || checked["project"].(map[string]any)["key"] != "OPS" {
		t.Fatalf("checked = %v", checked)
	}

	if r := tm.ok(t, "create_project", map[string]any{"source": ops}); r["key"] != "OPS" {
		t.Fatalf("created = %v", r)
	}
	if r := tm.ok(t, "create_project", map[string]any{"key": "web", "name": "Web"}); r["key"] != "WEB" || r["name"] != "Web" {
		t.Fatalf("starter = %v", r)
	}
	tm.refused(t, "create_project", map[string]any{"source": ops}, `another project in this workspace has the key "OPS"`)
	tm.refused(t, "create_project", map[string]any{"key": "W"}, "a key of 2 to 10 letters")
	if got := tm.ok(t, "get_project", map[string]any{"project": "WEB"}); got["role"] != "maintainer" {
		t.Fatalf("WEB = %v", got)
	}
}

func TestAWorkspaceThatRequiresSSOWantsARecentSignIn(t *testing.T) {
	s := newSSOWorkspace(t, true)
	member := s.client.Create(factories.User)
	s.join(t, member, models.Member)
	_, tokens := connectAgent(t, s.client, &member)
	token := tokens["access_token"].(string)
	args := map[string]any{"workspace": s.workspace.Slug}

	if r := call(t, s.client, token, "list_projects", args); !strings.Contains(r.Error, "requires signing in through its SSO") {
		t.Fatalf("without a sign-in: %v", r)
	}

	if err := actions.RecordSSOSignIn(s.client.Context(), s.workspace.ID, member.ID); err != nil {
		t.Fatal(err)
	}
	if r := call(t, s.client, token, "list_projects", args); r.Error != "" {
		t.Fatalf("after a sign-in: %s", r.Error)
	}

	dayAgo := date.Now(s.client.Context()).Add(-25 * time.Hour)
	if _, err := db.Table("user_workspace").WhereEq("user_id", member.ID).Update(s.client.Context(), db.Values{"sso_signed_in_at": dayAgo}); err != nil {
		t.Fatal(err)
	}
	if r := call(t, s.client, token, "list_projects", args); r.Error == "" {
		t.Fatal("a sign-in over a day old still let the agent in")
	}

	_, admin := connectAgent(t, s.client, &s.creator)
	if r := call(t, s.client, admin["access_token"].(string), "list_projects", args); r.Error != "" {
		t.Fatalf("the workspace's admin: %s", r.Error)
	}
}
