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
	if e := p.Type("epic"); e.Icon != "mountain" || fmt.Sprint(e.Children) != "[story bug]" || e.Workflow != "default" {
		t.Fatalf("epic %+v", e)
	}
	if b := p.Type("bug"); b.Icon != "circle" || fmt.Sprint(b.Children) != "[task]" || b.Workflow != "triage" {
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
  cycles = { sprint = h.cycle_kind { label = "Sprint" } },
  fields = {
    notes = f.text { label = "Notes", multiline = true, required = true },
    points = f.number { label = "Points", min = 0, max = 13, integer = true, types = { "story" } },
    area = f.select { label = "Area", options = { { "api", label = "API" }, { "web", label = "Web" } } },
    due = f.date { label = "Due" },
    steps = f.list { label = "Steps", min = 1, max = 5 },
    owner = f.user { label = "Owner", multiple = true },
    epic = f.task { label = "Epic", to = "story" },
    sprint = f.cycle { label = "Sprint", kind = "sprint" },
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
	check("area", area.Kind == engine.Select && reflect.DeepEqual(area.Options, []engine.Option{{"api", "API"}, {"web", "Web"}}))
	check("due", p.Field("due").Kind == engine.DateKind)
	steps := p.Field("steps")
	check("steps", steps.Kind == engine.List && *steps.Min == 1 && *steps.Max == 5)
	check("owner", p.Field("owner").Kind == engine.UserKind && p.Field("owner").Multiple)
	check("epic", p.Field("epic").Kind == engine.TaskKind && fmt.Sprint(p.Field("epic").To) == "[story]")
	check("sprint", p.Field("sprint").Kind == engine.Cycle && p.Field("sprint").CycleKind == "sprint")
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

func TestCycleKindsDecode(t *testing.T) {
	cfg := load(t, config(`
  cycles = {
    sprint = h.cycle_kind {
      label = "Sprint",
      name = function(n) return ("Sprint %d"):format(n) end,
      fields = { goal = f.text { label = "Goal", multiline = true }, follows = f.cycle { label = "Follows", kind = "sprint" } },
    },
    cooldown = h.cycle_kind { label = "Cool-Down" },
  },`))
	p := cfg.Project
	if len(p.CycleKinds) != 2 || p.CycleKinds[0].Name != "cooldown" {
		t.Fatalf("kinds %+v", p.CycleKinds)
	}
	s := p.CycleKind("sprint")
	if s.NameFn == "" || len(s.Fields) != 2 || s.Field("goal") == nil || !s.Field("goal").Multiline || s.Field("follows").CycleKind != "sprint" {
		t.Fatalf("sprint %+v", s)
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
  cycles = { sprint = h.cycle_kind { label = "Sprint", fields = { goal = f.text { label = "Goal" } } } },
  fields = { area = f.text { label = "Area" } },
  automations = {
    h.before("task.create", function(task) end),
    h.after("task.transition", { types = "story", from = { "todo" }, to = "done", transition = "finish" }, function(task, change) end),
    h.before("task.update", { fields = { "area", "title" } }, function() end),
    h.after("cycle.update", { kind = "sprint", fields = { "goal", "ends_on" } }, function() end),
    h.after("cycle.end", { kind = "sprint" }, function() end),
    h.schedule("weekly monday 09:30", function() end),
    h.command { name = "Split", types = { "story" }, input = f.text { label = "Lines", multiline = true }, run = function(task, input) end },
  },`)
	p := load(t, src).Project
	if len(p.Hooks) != 5 || len(p.Jobs) != 1 || len(p.Commands) != 1 {
		t.Fatalf("hooks %d jobs %d commands %d", len(p.Hooks), len(p.Jobs), len(p.Commands))
	}
	create := p.Hooks[0]
	if create.Phase != "before" || create.Event != "task.create" || create.Fn == "" || create.Line != lineOf(t, src, `h.before("task.create"`) {
		t.Fatalf("create %+v", create)
	}
	tr := p.Hooks[1].Filter
	if fmt.Sprint(tr.Types, tr.From, tr.To, tr.Transitions) != "[story] [todo] [done] [finish]" {
		t.Fatalf("transition filter %+v", tr)
	}
	if fmt.Sprint(p.Hooks[2].Filter.Fields) != "[area title]" {
		t.Fatalf("update filter %+v", p.Hooks[2].Filter)
	}
	if fmt.Sprint(p.Hooks[3].Filter.Kinds, p.Hooks[3].Filter.Fields) != "[sprint] [goal ends_on]" {
		t.Fatalf("cycle filter %+v", p.Hooks[3].Filter)
	}
	if j := p.Jobs[0]; j.When.Spec != "weekly monday 09:30" || j.When.Cron != "30 9 * * 1" || j.Fn == "" {
		t.Fatalf("job %+v", j)
	}
	c := p.Commands[0]
	if c.Name != "Split" || fmt.Sprint(c.Types) != "[story]" || c.Input == nil || c.Input.Kind != engine.Text || !c.Input.Multiline || c.Run == "" {
		t.Fatalf("command %+v", c)
	}
}

func TestFunctionsAreNumberedTheSameEveryLoad(t *testing.T) {
	src := config(`
  fields = { age = f.computed { label = "Age", value = function() return 1 end } },
  automations = {
    h.before("task.create", function() end),
    h.after("task.create", function() end),
    h.schedule("hourly", function() end),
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
  cycles = { sprint = h.cycle_kind { label = "Sprint" } },
  fields = {
    area = f.select { label = "Area", options = { { "api", label = "API" }, { "web", label = "Web" } } },
    owner = f.user { label = "Owner" },
    points = f.number { label = "Points" },
    sprint = f.cycle { label = "Sprint", kind = "sprint" },
    age = f.computed { label = "Age", value = function() return 1 end },
  },
  views = {
    board = h.view {
      label = "Board",
      layout = "board",
      query = { type = { "story", "bug" }, sprint = { state = "running" } },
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
  home = "board",`)
	p := load(t, src).Project
	if p.Home != "board" || len(p.Views) != 3 {
		t.Fatalf("home %q views %d", p.Home, len(p.Views))
	}
	board := p.View("board")
	if board.Layout != engine.BoardLayout || board.Swimlanes.By != "owner" || len(board.Columns.Columns) != 4 {
		t.Fatalf("board %+v", board)
	}
	if fmt.Sprintf("%+v", board.Query) != "[{Key:sprint Op:where Values:[] Sub:[{Key:state Op:in Values:[running] Sub:[]}]} {Key:type Op:in Values:[story bug] Sub:[]}]" {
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
    h.after("task.create", function() end),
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
		"before task.transition [doing] []", // assignee
		"before task.create [] []",          // estimate
		"before task.update [] [estimate]",  // estimate
		"after task.create [] []",           // the project's own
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
            h.before("task.transition", { to = opts.on }, function(task)
              if not task.fields[name] then
                return false, "Pick a reviewer first"
              end
            end),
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
	if p.Hooks[0].Line != lineOf(t, src, `h.before("task.transition"`) {
		t.Fatalf("hook line %d", p.Hooks[0].Line)
	}
}

func TestFieldAutomationsMustReturnAList(t *testing.T) {
	expectProblems(t, config(`  fields = { notes = f.text { label = "Notes", automations = function() return 1 end } },`),
		want{msg: "fields.notes: automations must return a list"})
}

func TestCycleFieldAutomations(t *testing.T) {
	p := load(t, config(`
  cycles = {
    sprint = h.cycle_kind {
      label = "Sprint",
      fields = { goal = f.text { label = "Goal", automations = function(name)
        return { h.before("cycle.update", { fields = { name } }, function() end) }
      end } },
    },
  },`)).Project
	if len(p.Hooks) != 1 || fmt.Sprint(p.Hooks[0].Filter.Fields) != "[goal]" {
		t.Fatalf("hooks %+v", p.Hooks)
	}
}

func TestQueriesTakeHandlesAndKeys(t *testing.T) {
	p := load(t, config(`
  fields = { owner = f.user { label = "Owner" }, epic = f.task { label = "Epic" } },
  views = {
    theirs = h.view { label = "Theirs", layout = "list", query = { owner = { "dvjn", "nobody" }, parent = "APP-12", epic = "APP-1" } },
  },`)).Project
	if got := fmt.Sprint(p.View("theirs").Query); got != "[{epic in [APP-1] []} {owner in [dvjn nobody] []} {parent in [APP-12] []}]" {
		t.Fatalf("query %v", got)
	}
}

func TestCyclesAreNotGivenByName(t *testing.T) {
	expectProblems(t, config(`
  cycles = { sprint = h.cycle_kind { label = "Sprint" } },
  fields = { sprint = f.cycle { label = "Sprint", kind = "sprint" } },
  views = { v = h.view { label = "V", layout = "list", query = { sprint = 3 } } },`),
		want{"v = h.view", "views.v.query.sprint", "must be a cycle, got a number"})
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
