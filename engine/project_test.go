package engine_test

import (
	"fmt"
	"reflect"
	"testing"

	"app/engine"
)

func TestTypesDecode(t *testing.T) {
	cfg := load(t, configWith(`types = {
    epic = { label = "Epic", icon = "mountain", children = { "story", "bug" } },
    story = { label = "Story", children = { "task" } },
    bug = { label = "Bug", children = "task", workflow = "triage" },
    task = { label = "Task" },
  },`, `workflows = {
    default = h.workflow { initial = "todo", statuses = { { "todo", label = "To Do" } }, transitions = {} },
    triage = h.workflow { initial = "new", statuses = { { "new", label = "New" } }, transitions = {} },
  },`, ""))
	p := cfg.Project
	var names []string
	for _, ty := range p.Types {
		names = append(names, ty.Name)
	}
	if fmt.Sprint(names) != "[bug epic story task]" {
		t.Fatalf("types are sorted by name: %v", names)
	}
	if e := p.Type("epic"); e.Icon.Name != "mountain" || fmt.Sprint(e.Children) != "[story bug]" || e.Workflow != "default" {
		t.Fatalf("epic %+v", e)
	}
	if b := p.Type("bug"); b.Icon.Name != "" || fmt.Sprint(b.Children) != "[task]" || b.Workflow != "triage" {
		t.Fatalf("bug %+v", b)
	}
	if p.WorkflowFor("bug").Name != "triage" || p.WorkflowFor("task").Name != "default" || p.WorkflowFor("nope") != nil {
		t.Fatal("WorkflowFor")
	}
}

func TestWorkflowDecodes(t *testing.T) {
	cfg := load(t, configWith(defaultTypes, `workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = {
        { "todo", label = "To Do" },
        { "doing", label = "Doing" },
        { "review", label = "Review" },
        { "done", label = "Done" },
        { "wontdo", label = "Won't Do" },
      },
      transitions = {
        { "start", label = "Start", from = "todo", to = "doing" },
        { from = "doing", to = { "todo", "review" } },
        { "approve", label = "Approve", from = "review", to = "done", guard = function() end },
        { "send_back", label = "Send Back", from = "review", to = "doing", ask = { "comment" }, requires = { "comment" } },
        { from = "review", to = "doing" },
        { from = "*", to = "wontdo", ask = { "reason", "comment" }, requires = { "reason" } },
      },
    },
  },`, `  fields = { reason = f.text { label = "Reason" } },`))
	w := cfg.Project.Workflow("default")
	if w.Initial != "todo" || len(w.Statuses) != 5 || w.Statuses[4] != (engine.Status{Name: "wontdo", Label: "Won't Do"}) {
		t.Fatalf("statuses %+v", w.Statuses)
	}
	approve := w.Transition("approve")
	if approve == nil || approve.Label != "Approve" || approve.Guard == "" {
		t.Fatalf("approve %+v", approve)
	}
	any := w.Transitions[5]
	if any.From != nil || fmt.Sprint(any.To) != "[wontdo]" || fmt.Sprint(any.Ask) != "[reason comment]" || fmt.Sprint(any.Requires) != "[reason]" {
		t.Fatalf("wildcard %+v", any)
	}

	tests := []struct {
		from, to, name string
		want           string // the transition's name, "-" for an unnamed match, "" for none
	}{
		{"todo", "doing", "", "start"},
		{"doing", "review", "", "-"},
		{"doing", "todo", "", "-"},
		{"review", "doing", "", "send_back"},          // the first that matches
		{"review", "doing", "send_back", "send_back"}, // asked for by name
		{"review", "done", "send_back", ""},           // the named one doesn't go there
		{"todo", "review", "", ""},                    // nothing allows it
		{"todo", "todo", "", ""},                      // not a move
		{"done", "wontdo", "", "-"},                   // "*"
		{"todo", "nowhere", "", ""},                   // not a status
	}
	for _, tt := range tests {
		got := w.Match(tt.from, tt.to, tt.name)
		name := ""
		if got != nil {
			name = got.Name
			if name == "" {
				name = "-"
			}
		}
		if name != tt.want {
			t.Errorf("Match(%s → %s, %q) = %q, want %q", tt.from, tt.to, tt.name, name, tt.want)
		}
	}
}

func TestFieldsDecode(t *testing.T) {
	cfg := load(t, configWith(`types = { story = { label = "Story" }, task = { label = "Task" } },`, defaultWorkflows, `
  fields = {
    notes = f.text { label = "Notes", multiline = true, required = true },
    points = f.number { label = "Points", min = 0, max = 13, integer = true, types = { "story" } },
    area = f.select { label = "Area", options = { { "api", label = "API" }, { "web", label = "Web" } } },
    due = f.date { label = "Due" },
    steps = f.list { label = "Steps", min = 1, max = 5 },
    owner = f.user { label = "Owner", multiple = true },
    epic = f.work_item { label = "Epic", to = "story" },
    age = f.computed { label = "Age", value = function() return 1 end },
  },`))
	p := cfg.Project
	check := func(name string, ok bool) {
		t.Helper()
		if !ok {
			t.Errorf("%s: %+v", name, p.Field(name))
		}
	}
	notes := p.Field("notes")
	check("notes", notes.Kind == engine.Text && notes.Multiline && notes.Required && notes.Types == nil && notes.Line > 0)
	points := p.Field("points")
	check("points", points.Kind == engine.Number && *points.Min == 0 && *points.Max == 13 && points.Integer && fmt.Sprint(points.Types) == "[story]")
	area := p.Field("area")
	check("area", area.Kind == engine.Select && reflect.DeepEqual(area.Options, []engine.Option{{Name: "api", Label: "API"}, {Name: "web", Label: "Web"}}))
	check("due", p.Field("due").Kind == engine.DateKind)
	steps := p.Field("steps")
	check("steps", steps.Kind == engine.List && *steps.Min == 1 && *steps.Max == 5)
	check("owner", p.Field("owner").Kind == engine.UserKind && p.Field("owner").Multiple)
	check("epic", p.Field("epic").Kind == engine.WorkItemKind && fmt.Sprint(p.Field("epic").To) == "[story]")
	check("age", p.Field("age").Kind == engine.Computed && p.Field("age").Value != "")
}

func TestFieldLines(t *testing.T) {
	src := config(`
  fields = {
    notes = f.text { label = "Notes" },

    points = f.number {
      label = "Points",
    },
  },`)
	p := load(t, src).Project
	if p.Field("notes").Line != lineOf(t, src, "notes = f.text") || p.Field("points").Line != lineOf(t, src, "points = f.number") {
		t.Fatalf("lines: notes %d, points %d", p.Field("notes").Line, p.Field("points").Line)
	}
}

func TestHooksJobsAndCommandsDecode(t *testing.T) {
	src := configWith(`types = { story = { label = "Story" }, task = { label = "Task" } },`, `workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = { { "todo", label = "To Do" }, { "doing", label = "Doing" }, { "done", label = "Done" } },
      transitions = { { "finish", label = "Finish", from = "doing", to = "done" }, { from = "*", to = "*" } },
    },
  },`, `
  fields = { area = f.text { label = "Area" } },
  automations = {
    h.before { name = "Hook", description = "Checks new work items", on = "work_item.create", run = function(item) end },
    h.after { name = "Hook", on = "work_item.transition", types = "story", from = { "todo" }, to = "done", transition = "finish", run = function(item, change) end },
    h.before { name = "Hook", on = "work_item.update", fields = { "area", "title" }, run = function() end },
    h.schedule { name = "Hook", description = "Weekly sweep", when = "weekly monday 09:30", run = function() end },
    h.command { name = "Split", description = "A task per line", types = { "story" }, input = f.text { label = "Lines", multiline = true }, run = function(item, input) end },
  },`)
	p := load(t, src).Project
	if len(p.Hooks) != 3 || len(p.Jobs) != 1 || len(p.Commands) != 1 {
		t.Fatalf("hooks %d jobs %d commands %d", len(p.Hooks), len(p.Jobs), len(p.Commands))
	}
	create := p.Hooks[0]
	if create.Phase != "before" || create.Event != "work_item.create" || create.Description != "Checks new work items" || p.Hooks[1].Description != "" || create.Fn == "" || create.Line != lineOf(t, src, `h.before { name = "Hook", description = "Checks new work items"`) {
		t.Fatalf("create %+v", create)
	}
	tr := p.Hooks[1].Filter
	if fmt.Sprint(tr.Types, tr.From, tr.To, tr.Transitions) != "[story] [todo] [done] [finish]" {
		t.Fatalf("transition filter %+v", tr)
	}
	if fmt.Sprint(p.Hooks[2].Filter.Fields) != "[area title]" {
		t.Fatalf("update filter %+v", p.Hooks[2].Filter)
	}
	if j := p.Jobs[0]; j.When.Spec != "weekly monday 09:30" || j.Description != "Weekly sweep" || j.When.Cron != "30 9 * * 1" || j.Fn == "" {
		t.Fatalf("job %+v", j)
	}
	c := p.Commands[0]
	if c.Name != "Split" || c.Description != "A task per line" || fmt.Sprint(c.Types) != "[story]" || c.Input == nil || c.Input.Kind != engine.Text || !c.Input.Multiline || c.Run == "" {
		t.Fatalf("command %+v", c)
	}
}

func TestFunctionsAreNumberedTheSameEveryLoad(t *testing.T) {
	src := config(`
  fields = { age = f.computed { label = "Age", value = function() return 1 end } },
  automations = {
    h.before { name = "Hook", on = "work_item.create", run = function() end },
    h.after { name = "Hook", on = "work_item.create", run = function() end },
    h.schedule { name = "Hook", when = "hourly", run = function() end },
  },`)
	a, b := load(t, src).Project, load(t, src).Project
	refs := func(p *engine.Project) []engine.Handler {
		return []engine.Handler{p.Field("age").Value, p.Hooks[0].Fn, p.Hooks[1].Fn, p.Jobs[0].Fn}
	}
	ra, rb := refs(a), refs(b)
	if !reflect.DeepEqual(ra, rb) {
		t.Fatalf("%v vs %v", ra, rb)
	}
	seen := map[engine.Handler]bool{}
	for _, r := range ra {
		if r == "" || seen[r] {
			t.Fatalf("refs must be distinct and set: %v", ra)
		}
		seen[r] = true
	}
}

func TestViewsDecode(t *testing.T) {
	src := configWith(`types = { story = { label = "Story" }, bug = { label = "Bug" } },`, defaultWorkflows, `
  fields = {
    area = f.select { label = "Area", options = { { "api", label = "API" }, { "web", label = "Web" } } },
    owner = f.user { label = "Owner" },
    points = f.number { label = "Points" },
    sprint = f.work_item { label = "Sprint", to = { "story" } },
    age = f.computed { label = "Age", value = function() return 1 end },
    starts_on = f.date { label = "Starts On" },
    due = f.date { label = "Due" },
  },
  views = {
    calendar = h.view { label = "Calendar", layout = "calendar", starts = "starts_on", ends = "due", show = { "owner" } },
    created = h.view { label = "Created", layout = "calendar", starts = "created_at" },
    board = h.view {
      label = "Board",
      layout = "board",
      query = { type = { "story", "bug" }, sprint = { status = "doing" } },
      columns = {
        { label = "To Do", where = { status = "todo" } },
        { label = "Doing", where = { status = { "doing" }, area = "api" } },
        { label = "Done", where = { status = { "done", "todo" } }, drop = { tags = { "shipped" }, fields = { points = 1 } } },
        { label = "Unowned", where = { owner = q.none } },
      },
      swimlanes = "owner",
      show = { "owner", "age", "tags" },
    },
    mine = h.view {
      label = "Mine",
      layout = "list",
      query = { owner = q.me(), points = q.gte(3), status = q.ne("done") },
      sort = { "-age", "key" },
    },
    backlog = h.view { label = "Backlog", layout = "backlog", query = { sprint = q.none } },
  },
  filters = {
    unowned = h.filter { label = "Unowned", where = { owner = q.none } },
    mine = h.filter { label = "Mine", where = { owner = q.me(), status = q.ne("done") } },
  },
  home = "board",`)
	p := load(t, src).Project
	if p.Home != "board" || len(p.Views) != 5 {
		t.Fatalf("home %q views %d", p.Home, len(p.Views))
	}
	board := p.View("board")
	if board.Layout != engine.BoardLayout || board.Swimlanes.By != "owner" || len(board.Columns.Columns) != 4 {
		t.Fatalf("board %+v", board)
	}
	if fmt.Sprintf("%+v", board.Query) != "[{Key:sprint Op:where Values:[] Sub:[{Key:status Op:in Values:[doing] Sub:[]}]} {Key:type Op:in Values:[story bug] Sub:[]}]" {
		t.Fatalf("board query %+v", board.Query)
	}
	cols := board.Columns.Columns
	if fmt.Sprint(cols[0].Statuses) != "[todo]" || cols[0].Drop != nil {
		t.Fatalf("a status in where is where a drop moves the card; it sets nothing: %+v", cols[0])
	}
	if fmt.Sprint(cols[1].Statuses) != "[doing]" || cols[1].Drop == nil || cols[1].Drop.Fields["area"] != "api" {
		t.Fatalf("a single field value implies the drop: %+v", cols[1])
	}
	if d := cols[2].Drop; fmt.Sprint(cols[2].Statuses) != "[done todo]" || fmt.Sprint(d.Attrs["tags"]) != "[shipped]" || d.Fields["points"] != 1.0 {
		t.Fatalf("explicit drop %+v", cols[2])
	}
	if cols[3].Statuses != nil || cols[3].Drop != nil {
		t.Fatalf("q.none implies no drop: %+v", cols[3])
	}
	mine := p.View("mine")
	if fmt.Sprintf("%v", mine.Query) != "[{owner in [{}] []} {points gte [3] []} {status ne [done] []}]" {
		t.Fatalf("mine query %v", mine.Query)
	}
	if _, ok := mine.Query[0].Values[0].(engine.Me); !ok {
		t.Fatalf("q.me() decodes to Me: %#v", mine.Query[0].Values[0])
	}
	if fmt.Sprint(mine.Sort) != "[-age key]" {
		t.Fatalf("sort %v", mine.Sort)
	}
	if _, ok := p.View("backlog").Query[0].Values[0].(engine.None); !ok {
		t.Fatalf("q.none decodes to None: %#v", p.View("backlog").Query)
	}
	if c := p.View("calendar"); c.Layout != engine.CalendarLayout || c.Starts != "starts_on" || c.Ends != "due" {
		t.Fatalf("calendar %+v", c)
	}
	if c := p.View("created"); c.Starts != "created_at" || c.Ends != "" {
		t.Fatalf("calendar by a timestamp %+v", c)
	}
	if len(p.Filters) != 2 || p.Filters[0].Name != "mine" || p.Filters[1].Name != "unowned" {
		t.Fatalf("filters, by name: %+v", p.Filters)
	}
	if f := p.Filter("mine"); f.Label != "Mine" || fmt.Sprintf("%v", f.Where) != "[{owner in [{}] []} {status ne [done] []}]" {
		t.Fatalf("mine %+v", f)
	}
}

func TestAProjectThatDeclaresNoViewsHasABoardAndAList(t *testing.T) {
	p := load(t, config(`  home = "list",`)).Project
	if len(p.Views) != 2 || p.View("board").Layout != engine.BoardLayout || p.View("list").Layout != engine.ListLayout || p.Home != "list" {
		t.Fatalf("views %+v, home %q", p.Views, p.Home)
	}
}

func TestPresets(t *testing.T) {
	src := configWith(`types = { story = { label = "Story" } },`, defaultWorkflows, `
  fields = {
    assignee = f.assignee { assign_on = { "doing" } },
    due = f.due { overdue_tag = "overdue", done = { "done" } },
    estimate = f.estimate { scale = { 1, 2, 3, 5, 8 }, types = { "story" }, label = "Size" },
    reviewer = f.assignee { label = "Reviewer", multiple = true },
  },
  automations = {
    h.after { name = "Hook", on = "work_item.create", run = function() end },
  },`)
	p := load(t, src).Project
	if a := p.Field("assignee"); a.Kind != engine.UserKind || a.Label != "Assignee" {
		t.Fatalf("assignee %+v", a)
	}
	if r := p.Field("reviewer"); r.Kind != engine.UserKind || r.Label != "Reviewer" || !r.Multiple {
		t.Fatalf("reviewer %+v", r)
	}
	if d := p.Field("due"); d.Kind != engine.DateKind || d.Label != "Due" {
		t.Fatalf("due %+v", d)
	}
	if e := p.Field("estimate"); e.Kind != engine.Number || e.Label != "Size" || *e.Min != 0 || fmt.Sprint(e.Types) != "[story]" {
		t.Fatalf("estimate %+v", e)
	}

	// Field automations run before the project's own, fields in name order.
	var got []string
	for _, h := range p.Hooks {
		got = append(got, fmt.Sprintf("%s %s %v %v", h.Phase, h.Event, h.Filter.To, h.Filter.Fields))
	}
	want := []string{
		"before work_item.transition [doing] []", // assignee
		"before work_item.create [] []",          // estimate
		"before work_item.update [] [estimate]",  // estimate
		"after work_item.create [] []",           // the project's own
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("hooks\n got %v\nwant %v", got, want)
	}
	if len(p.Jobs) != 1 || p.Jobs[0].When.Cron != "0 0 * * *" {
		t.Fatalf("due's job %+v", p.Jobs)
	}
	// Hooks a field brings carry the field's line.
	if p.Hooks[0].Line != lineOf(t, src, "assignee = f.assignee") || p.Jobs[0].Line != lineOf(t, src, "due = f.due") {
		t.Fatalf("lines: hook %d, job %d", p.Hooks[0].Line, p.Jobs[0].Line)
	}
}

func TestPresetWithoutOptionsAddsNoAutomations(t *testing.T) {
	p := load(t, config(`  fields = { assignee = f.assignee {}, due = f.due(), estimate = f.estimate {} },`)).Project
	if len(p.Hooks) != 0 || len(p.Jobs) != 0 {
		t.Fatalf("hooks %v jobs %v", p.Hooks, p.Jobs)
	}
}

func TestPresetOptionsAreChecked(t *testing.T) {
	expectProblems(t, config(`  fields = { assignee = f.assignee { colour = "red" } },`),
		want{"assignee = f.assignee", "fields.assignee.colour", "unknown key"})
}

func TestUserWrittenPreset(t *testing.T) {
	src := config(`
  fields = {
    reviewer = (function(opts)
      return f.user {
        label = "Reviewer",
        automations = function(name)
          return {
            h.before { name = "Hook", on = "work_item.transition", to = opts.on, run = function(item)
              if not item.fields[name] then
                return false, "Pick a reviewer first"
              end
            end },
          }
        end,
      }
    end) { on = "doing" },
  },`)
	p := load(t, src).Project
	if len(p.Hooks) != 1 || fmt.Sprint(p.Hooks[0].Filter.To) != "[doing]" {
		t.Fatalf("hooks %+v", p.Hooks)
	}
	// Declared in config code, the hook keeps its own line.
	if p.Hooks[0].Line != lineOf(t, src, `h.before { name = "Hook", on = "work_item.transition"`) {
		t.Fatalf("hook line %d", p.Hooks[0].Line)
	}
}

func TestFieldAutomationsMustReturnAList(t *testing.T) {
	expectProblems(t, config(`  fields = { notes = f.text { label = "Notes", automations = function() return 1 end } },`),
		want{msg: "fields.notes: automations must return a list"})
}

func TestQueriesTakeHandlesAndKeys(t *testing.T) {
	p := load(t, config(`
  fields = { owner = f.user { label = "Owner" }, epic = f.work_item { label = "Epic" } },
  views = {
    theirs = h.view { label = "Theirs", layout = "list", query = { owner = { "dvjn", "nobody" }, parent = "APP-12", epic = "APP-1" } },
  },`)).Project
	if got := fmt.Sprint(p.View("theirs").Query); got != "[{epic in [APP-1] []} {owner in [dvjn nobody] []} {parent in [APP-12] []}]" {
		t.Fatalf("query %v", got)
	}
}

func TestWorkItemFieldsTakeNestedQueries(t *testing.T) {
	expectProblems(t, config(`
  fields = { epic = f.work_item { label = "Epic" } },
  views = { v = h.view { label = "V", layout = "list", query = { epic = { status = "closed" } } } },`),
		want{"v = h.view", "views.v.query.epic.status", `no status named "closed"`})
}

func TestFieldStatuses(t *testing.T) {
	cfg := load(t, config(`  fields = { reason = f.text { label = "Reason", statuses = { "done" } } },`))
	reason := cfg.Project.Field("reason")
	if fmt.Sprint(reason.Statuses) != "[done]" || !reason.Applies("task", "done") || reason.Applies("task", "todo") {
		t.Fatalf("reason %+v", reason)
	}

	expectProblems(t, config(`  fields = { reason = f.text { label = "Reason", statuses = { "closed" } } },`),
		want{"reason = f.text", "fields.reason.statuses", `no status named "closed"`})
	expectProblems(t, config(`  fields = { reason = f.text { label = "Reason", required = true, statuses = { "done" } } },`),
		want{"reason = f.text", "fields.reason.statuses", "can't be combined with required"})
}

func TestTransitionsAskOnlyForFieldsThatApplyWhereTheyLead(t *testing.T) {
	expectProblems(t, configWith(defaultTypes, `workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = { { "todo", label = "To Do" }, { "done", label = "Done" } },
      transitions = { { from = "done", to = "todo", ask = { "reason" } } },
    },
  },`, `  fields = { reason = f.text { label = "Reason", statuses = { "done" } } },`),
		want{"default = h.workflow", "workflows.default.transitions[1].ask", `"reason" doesn't apply in "todo"`})
}

func TestInverseFields(t *testing.T) {
	p := load(t, config(`  types = { story = { label = "Story" }, bug = { label = "Bug" }, sprint = { label = "Sprint" } },
  fields = {
    blocks = f.work_item { label = "Blocks", multiple = true, inverse = "blocked_by" },
    blocked_by = f.work_item { label = "Blocked By", multiple = true },
    related = f.work_item { label = "Related", multiple = true, inverse = "related", types = { "bug" } },
    sprint = f.work_item { label = "Sprint", types = { "story", "bug" }, to = { "sprint" }, inverse = "planned" },
    planned = f.work_item { label = "Planned", multiple = true },
  },`)).Project
	for name, want := range map[string]string{
		"blocks":     "blocked_by [] []",
		"blocked_by": "blocks [] []",
		"related":    "related [bug] [bug]",
		"sprint":     "planned [story bug] [sprint]",
		"planned":    "sprint [sprint] [story bug]",
	} {
		f := p.Field(name)
		if got := fmt.Sprint(f.Inverse, " ", f.Types, " ", f.To); got != want {
			t.Errorf("%s = %s, want %s", name, got, want)
		}
	}
}
