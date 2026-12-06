package engine_test

import (
	"strings"
	"testing"
)

const projectLine = "return h.project {"

func TestConfigMustReturnAProject(t *testing.T) {
	for name, src := range map[string]string{
		"nothing":     header,
		"a number":    header + "return 1",
		"plain table": header + `return { key = "APP" }`,
		"a workflow":  header + `return h.workflow { initial = "todo" }`,
	} {
		t.Run(name, func(t *testing.T) {
			expectProblems(t, src, want{path: "", msg: "the config must return h.project{...}"})
		})
	}
}

func TestSyntaxErrorHasItsLine(t *testing.T) {
	src := header + "\nreturn h.project {\n  key = \"APP\"\n  name = \"App\",\n}\n"
	problems := loadProblems(t, src)
	if len(problems) != 1 || problems[0].Line != lineOf(t, src, `name = "App"`) {
		t.Fatalf("got %v", problems)
	}
}

func TestRuntimeErrorWhileLoadingHasItsLine(t *testing.T) {
	src := header + "\nlocal names = nil\nlocal first = names[1]\nreturn h.project {}\n"
	expectProblems(t, src, want{marker: "names[1]", msg: "attempt to index nil"})
}

func TestErrorRaisedByConfigCode(t *testing.T) {
	src := header + "\nerror(\"not yet\")\n"
	expectProblems(t, src, want{marker: `error("not yet")`, msg: "not yet"})
}

func TestProjectProblems(t *testing.T) {
	tests := map[string]struct {
		src   string
		wants []want
	}{
		"key": {
			src:   strings.Replace(config(""), `key = "APP"`, `key = "app"`, 1),
			wants: []want{{projectLine, "key", "must be 2 to 10 uppercase letters"}},
		},
		"key too long": {
			src:   strings.Replace(config(""), `key = "APP"`, `key = "ABCDEFGHIJK"`, 1),
			wants: []want{{projectLine, "key", "must be 2 to 10 uppercase letters"}},
		},
		"name missing": {
			src:   strings.Replace(config(""), `name = "App",`, ``, 1),
			wants: []want{{projectLine, "name", "is required"}},
		},
		"unknown key": {
			src:   config(`  colour = "red",`),
			wants: []want{{projectLine, "colour", "unknown key"}},
		},
		"types missing": {
			src:   configWith("", defaultWorkflows, ""),
			wants: []want{{projectLine, "types", "is required"}},
		},
		"types empty": {
			src:   configWith("types = {},", defaultWorkflows, ""),
			wants: []want{{projectLine, "types", "at least one type"}},
		},
		"types a list": {
			src:   configWith(`types = { "task" },`, defaultWorkflows, ""),
			wants: []want{{projectLine, "types", "must be a table of types by name"}},
		},
		"workflows missing": {
			src:   configWith(defaultTypes, "", ""),
			wants: []want{{projectLine, "workflows", "is required"}},
		},
		"home": {
			src:   config(`  home = "board",`),
			wants: []want{{projectLine, "home", `no view named "board"`}},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) { expectProblems(t, tt.src, tt.wants...) })
	}
}

func TestTypeProblems(t *testing.T) {
	tests := map[string]struct {
		types string
		wants []want
	}{
		"label": {
			`types = { task = { icon = "check" } },`,
			[]want{{projectLine, "types.task.label", "is required"}},
		},
		"unknown key": {
			`types = { task = { label = "Task", colour = "red" } },`,
			[]want{{projectLine, "types.task.colour", "unknown key"}},
		},
		"name": {
			`types = { Task = { label = "Task" } },`,
			[]want{{projectLine, "types.Task", "lowercase snake_case"}},
		},
		"not a table": {
			`types = { task = "Task" },`,
			[]want{{projectLine, "types.task", "must be a table"}},
		},
		"children": {
			`types = { story = { label = "Story", children = { "task", "subtask" } }, task = { label = "Task" } },`,
			[]want{{projectLine, "types.story.children", `no type named "subtask"`}},
		},
		"children not names": {
			`types = { story = { label = "Story", children = { 1 } }, task = { label = "Task" } },`,
			[]want{{projectLine, "types.story.children[1]", "must be a name"}},
		},
		"workflow": {
			`types = { task = { label = "Task", workflow = "triage" } },`,
			[]want{{projectLine, "types.task.workflow", `no workflow named "triage"`}},
		},
		"hierarchy loop": {
			`types = { a = { label = "A", children = { "b" } }, b = { label = "B", children = { "c" } }, c = { label = "C", children = { "a" } } },`,
			[]want{{projectLine, "types", "the hierarchy loops: a → b → c → a"}},
		},
		"own child": {
			`types = { a = { label = "A", children = { "a" } } },`,
			[]want{{projectLine, "types", "the hierarchy loops: a → a"}},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			expectProblems(t, configWith(tt.types, defaultWorkflows, ""), tt.wants...)
		})
	}
}

func TestWorkflowProblems(t *testing.T) {
	wf := func(body string) string {
		return `workflows = {
    default = h.workflow {
` + body + `
    },
  },`
	}
	const statuses = `statuses = { { "todo", label = "To Do" }, { "done", label = "Done" } },`
	const workflowLine = "default = h.workflow {"
	tests := map[string]struct {
		workflows string
		fields    string
		wants     []want
	}{
		"no default": {
			workflows: `workflows = { main = h.workflow { initial = "todo", ` + statuses + ` transitions = {} } },`,
			wants:     []want{{projectLine, "workflows", "must include a workflow named default"}},
		},
		"plain table": {
			workflows: `workflows = { default = { initial = "todo" } },`,
			wants:     []want{{projectLine, "workflows.default", "must be h.workflow{...}, got a table"}},
		},
		"field instead": {
			workflows: `workflows = { default = f.text { label = "x" } },`,
			wants:     []want{{"default = f.text", "workflows.default", "must be h.workflow{...}, got f.text{...}"}},
		},
		"initial missing": {
			workflows: wf(statuses + ` transitions = {}`),
			wants:     []want{{workflowLine, "workflows.default.initial", "is required"}},
		},
		"initial unknown": {
			workflows: wf(`initial = "new", ` + statuses + ` transitions = {}`),
			wants:     []want{{workflowLine, "workflows.default.initial", `no status named "new"`}},
		},
		"statuses missing": {
			workflows: wf(`initial = "todo", transitions = {}`),
			wants:     []want{{workflowLine, "workflows.default.statuses", "is required"}},
		},
		"statuses empty": {
			workflows: wf(`initial = "todo", statuses = {}, transitions = {}`),
			wants:     []want{{workflowLine, "workflows.default.statuses", "at least one status"}},
		},
		"status label": {
			workflows: wf(`initial = "todo", statuses = { { "todo" } }, transitions = {}`),
			wants:     []want{{workflowLine, "workflows.default.statuses[1].label", "is required"}},
		},
		"status name missing": {
			workflows: wf(`initial = "todo", statuses = { { label = "To Do" } }, transitions = {}`),
			wants:     []want{{workflowLine, "workflows.default.statuses[1]", "must start with the status name"}},
		},
		"status name case": {
			workflows: wf(`initial = "todo", statuses = { { "ToDo", label = "To Do" } }, transitions = {}`),
			wants:     []want{{workflowLine, "workflows.default.statuses[1]", "lowercase snake_case"}},
		},
		"status twice": {
			workflows: wf(`initial = "todo", statuses = { { "todo", label = "A" }, { "todo", label = "B" } }, transitions = {}`),
			wants:     []want{{workflowLine, "workflows.default.statuses[2]", `status "todo" is declared twice`}},
		},
		"status extra item": {
			workflows: wf(`initial = "todo", statuses = { { "todo", "doing", label = "A" } }, transitions = {}`),
			wants:     []want{{workflowLine, "workflows.default.statuses[1]", "unexpected item 2"}},
		},
		"transitions missing": {
			workflows: wf(`initial = "todo", ` + statuses),
			wants:     []want{{workflowLine, "workflows.default.transitions", "is required"}},
		},
		"transition status": {
			workflows: wf(`initial = "todo", ` + statuses + ` transitions = { { from = "todo", to = "doing" } }`),
			wants:     []want{{workflowLine, "workflows.default.transitions[1].to", `no status named "doing"`}},
		},
		"transition from missing": {
			workflows: wf(`initial = "todo", ` + statuses + ` transitions = { { to = "done" } }`),
			wants:     []want{{workflowLine, "workflows.default.transitions[1].from", "is required"}},
		},
		"star in a list": {
			workflows: wf(`initial = "todo", ` + statuses + ` transitions = { { from = { "*", "todo" }, to = "done" } }`),
			wants:     []want{{workflowLine, "workflows.default.transitions[1].from", `"*" must be on its own`}},
		},
		"named without label": {
			workflows: wf(`initial = "todo", ` + statuses + ` transitions = { { "finish", from = "todo", to = "done" } }`),
			wants:     []want{{workflowLine, "workflows.default.transitions[1].label", "is required"}},
		},
		"label without name": {
			workflows: wf(`initial = "todo", ` + statuses + ` transitions = { { label = "Finish", from = "todo", to = "done" } }`),
			wants:     []want{{workflowLine, "workflows.default.transitions[1].label", "only named transitions take a label"}},
		},
		"name twice": {
			workflows: wf(`initial = "todo", ` + statuses + ` transitions = { { "go", label = "Go", from = "todo", to = "done" }, { "go", label = "Go", from = "done", to = "todo" } }`),
			wants:     []want{{workflowLine, "workflows.default.transitions[2]", `transition "go" is declared twice`}},
		},
		"ask unknown": {
			workflows: wf(`initial = "todo", ` + statuses + ` transitions = { { from = "*", to = "done", ask = { "reason" } } }`),
			wants:     []want{{workflowLine, "workflows.default.transitions[1].ask", `no field named "reason"`}},
		},
		"requires computed": {
			workflows: wf(`initial = "todo", ` + statuses + ` transitions = { { from = "*", to = "done", requires = { "age" } } }`),
			fields:    `fields = { age = f.computed { label = "Age", value = function() return 1 end } },`,
			wants:     []want{{workflowLine, "workflows.default.transitions[1].requires", `"age" is computed`}},
		},
		"guard not a function": {
			workflows: wf(`initial = "todo", ` + statuses + ` transitions = { { from = "*", to = "done", guard = "no" } }`),
			wants:     []want{{workflowLine, "workflows.default.transitions[1].guard", "must be a function, got a string"}},
		},
		"transition unknown key": {
			workflows: wf(`initial = "todo", ` + statuses + ` transitions = { { from = "*", to = "done", when = "always" } }`),
			wants:     []want{{workflowLine, "workflows.default.transitions[1].when", "unknown key"}},
		},
		"workflow unknown key": {
			workflows: wf(`initial = "todo", ` + statuses + ` transitions = {}, colour = "red"`),
			wants:     []want{{workflowLine, "workflows.default.colour", "unknown key"}},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			expectProblems(t, configWith(defaultTypes, tt.workflows, tt.fields), tt.wants...)
		})
	}
}

func TestFieldProblems(t *testing.T) {
	tests := map[string]struct {
		fields string
		wants  []want
	}{
		"not a field": {
			`area = { label = "Area" },`,
			[]want{{projectLine, "fields.area", "must be a field such as f.text{...}"}},
		},
		"attribute name": {
			`status = f.text { label = "Status" },`,
			[]want{{"status = f.text", "fields.status", `"status" is a task attribute`}},
		},
		"name case": {
			`myField = f.text { label = "Mine" },`,
			[]want{{"myField = f.text", "fields.myField", "lowercase snake_case"}},
		},
		"label": {
			`notes = f.text { multiline = true },`,
			[]want{{"notes = f.text", "fields.notes.label", "is required"}},
		},
		"label wrong type": {
			`notes = f.text { label = 3 },`,
			[]want{{"notes = f.text", "fields.notes.label", "must be a string, got a number"}},
		},
		"unknown key for kind": {
			`notes = f.text { label = "Notes", multiple = true },`,
			[]want{{"notes = f.text", "fields.notes.multiple", "unknown key"}},
		},
		"types": {
			`notes = f.text { label = "Notes", types = { "bug" } },`,
			[]want{{"notes = f.text", "fields.notes.types", `no type named "bug"`}},
		},
		"required not bool": {
			`notes = f.text { label = "Notes", required = "yes" },`,
			[]want{{"notes = f.text", "fields.notes.required", "must be true or false"}},
		},
		"number range": {
			`points = f.number { label = "Points", min = 5, max = 1 },`,
			[]want{{"points = f.number", "fields.points.min", "is greater than max"}},
		},
		"number min type": {
			`points = f.number { label = "Points", min = "0" },`,
			[]want{{"points = f.number", "fields.points.min", "must be a number"}},
		},
		"list counts": {
			`steps = f.list { label = "Steps", min = -1, max = 2.5 },`,
			[]want{
				{"steps = f.list", "fields.steps.min", "whole number of items"},
				{"steps = f.list", "fields.steps.max", "whole number of items"},
			},
		},
		"select options missing": {
			`area = f.select { label = "Area" },`,
			[]want{{"area = f.select", "fields.area.options", "is required"}},
		},
		"select options empty": {
			`area = f.select { label = "Area", options = {} },`,
			[]want{{"area = f.select", "fields.area.options", "at least one option"}},
		},
		"select option twice": {
			`area = f.select { label = "Area", options = { { "api", label = "API" }, { "api", label = "Again" } } },`,
			[]want{{"area = f.select", "fields.area.options[2]", `option "api" is declared twice`}},
		},
		"select option key": {
			`area = f.select { label = "Area", options = { { "API", label = "API" } } },`,
			[]want{{"area = f.select", "fields.area.options[1]", "lowercase snake_case"}},
		},
		"select option label": {
			`area = f.select { label = "Area", options = { { "api" } } },`,
			[]want{{"area = f.select", "fields.area.options[1].label", "is required"}},
		},
		"task to": {
			`blocks = f.task { label = "Blocks", to = { "epic" } },`,
			[]want{{"blocks = f.task", "fields.blocks.to", `no type named "epic"`}},
		},
		"cycle kind missing": {
			`sprint = f.cycle { label = "Sprint" },`,
			[]want{{"sprint = f.cycle", "fields.sprint.kind", "is required"}},
		},
		"cycle kind unknown": {
			`sprint = f.cycle { label = "Sprint", kind = "sprint" },`,
			[]want{{"sprint = f.cycle", "fields.sprint.kind", `no kind of cycle named "sprint"`}},
		},
		"computed value": {
			`age = f.computed { label = "Age" },`,
			[]want{{"age = f.computed", "fields.age.value", "is required"}},
		},
		"computed required": {
			`age = f.computed { label = "Age", value = function() end, required = true },`,
			[]want{{"age = f.computed", "fields.age.required", "unknown key"}},
		},
		"automations not a function": {
			`notes = f.text { label = "Notes", automations = {} },`,
			[]want{{"notes = f.text", "fields.notes.automations", "must be a function"}},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			expectProblems(t, config("  fields = {\n    "+tt.fields+"\n  },"), tt.wants...)
		})
	}
}

func TestCycleKindProblems(t *testing.T) {
	tests := map[string]struct {
		cycles string
		wants  []want
	}{
		"plain table": {
			`sprint = { label = "Sprint" },`,
			[]want{{projectLine, "cycles.sprint", "must be h.cycle_kind{...}"}},
		},
		"label": {
			`sprint = h.cycle_kind {},`,
			[]want{{"sprint = h.cycle_kind", "cycles.sprint.label", "is required"}},
		},
		"name not a function": {
			`sprint = h.cycle_kind { label = "Sprint", name = "Sprint" },`,
			[]want{{"sprint = h.cycle_kind", "cycles.sprint.name", "must be a function"}},
		},
		"attribute as field": {
			`sprint = h.cycle_kind { label = "Sprint", fields = { state = f.text { label = "State" } } },`,
			[]want{{"sprint = h.cycle_kind", "cycles.sprint.fields.state", "is a cycle attribute"}},
		},
		"computed field": {
			`sprint = h.cycle_kind { label = "Sprint", fields = { size = f.computed { label = "Size", value = function() end } } },`,
			[]want{{"sprint = h.cycle_kind", "cycles.sprint.fields.size", "computed fields are only for tasks"}},
		},
		"types on a cycle field": {
			`sprint = h.cycle_kind { label = "Sprint", fields = { goal = f.text { label = "Goal", types = { "task" } } } },`,
			[]want{{"sprint = h.cycle_kind", "cycles.sprint.fields.goal.types", "unknown key"}},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			expectProblems(t, config("  cycles = {\n    "+tt.cycles+"\n  },"), tt.wants...)
		})
	}
}

func TestAutomationProblems(t *testing.T) {
	tests := map[string]struct {
		automations string
		wants       []want
	}{
		"plain table": {
			`{ event = "task.create" },`,
			[]want{{projectLine, "automations[1]", "must be h.before, h.after, h.schedule or h.command"}},
		},
		"unknown event": {
			`h.before("task.moved", function() end),`,
			[]want{{`h.before("task.moved"`, "automations[1]", `unknown event "task.moved"`}},
		},
		"before on time": {
			`h.before("cycle.end", function() end),`,
			[]want{{`h.before("cycle.end"`, "automations[1]", "cycle.end has no before hooks"}},
		},
		"filter key for another event": {
			`h.after("task.create", { to = "done" }, function() end),`,
			[]want{{`h.after("task.create"`, "automations[1].filter.to", "doesn't apply to task.create"}},
		},
		"filter type": {
			`h.after("task.create", { types = { "bug" } }, function() end),`,
			[]want{{`h.after("task.create"`, "automations[1].filter.types", `no type named "bug"`}},
		},
		"filter status": {
			`h.after("task.transition", { from = "todo", to = "closed" }, function() end),`,
			[]want{{`h.after("task.transition"`, "automations[1].filter.to", `no status named "closed"`}},
		},
		"filter transition": {
			`h.after("task.transition", { transition = "approve" }, function() end),`,
			[]want{{`h.after("task.transition"`, "automations[1].filter.transition", `no transition named "approve"`}},
		},
		"filter fields": {
			`h.before("task.update", { fields = { "status", "title" } }, function() end),`,
			[]want{{`h.before("task.update"`, "automations[1].filter.fields", `no field or attribute named "status"`}},
		},
		"filter kind": {
			`h.after("cycle.start", { kind = "sprint" }, function() end),`,
			[]want{{`h.after("cycle.start"`, "automations[1].filter.kind", `no kind of cycle named "sprint"`}},
		},
		"schedule": {
			`h.schedule("every day", function() end),`,
			[]want{{`h.schedule("every day"`, "automations[1]", `"every day" is not a schedule`}},
		},
		"schedule weekday": {
			`h.schedule("weekly someday 09:00", function() end),`,
			[]want{{`h.schedule("weekly`, "automations[1]", `"someday" is not a weekday`}},
		},
		"schedule time": {
			`h.schedule("daily 25:00", function() end),`,
			[]want{{`h.schedule("daily`, "automations[1]", `"25:00" is not a time of day`}},
		},
		"cron range": {
			`h.schedule("0 24 * * *", function() end),`,
			[]want{{`h.schedule("0 24`, "automations[1]", "hour"}},
		},
		"command name": {
			`h.command { run = function() end },`,
			[]want{{`h.command {`, "automations[1].name", "is required"}},
		},
		"command run": {
			`h.command { name = "Go" },`,
			[]want{{`h.command {`, "automations[1].run", "is required"}},
		},
		"command twice": {
			`h.command { name = "Go", run = function() end }, h.command { name = "Go", run = function() end },`,
			[]want{{`h.command {`, "automations[2].name", `another command is named "Go"`}},
		},
		"command input": {
			`h.command { name = "Go", input = "text", run = function() end },`,
			[]want{{`h.command {`, "automations[1].input", "must be a field"}},
		},
		"command types": {
			`h.command { name = "Go", types = { "bug" }, run = function() end },`,
			[]want{{`h.command {`, "automations[1].types", `no type named "bug"`}},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			expectProblems(t, config("  automations = {\n    "+tt.automations+"\n  },"), tt.wants...)
		})
	}
}

func TestAutomationsMustBeAList(t *testing.T) {
	expectProblems(t, config(`  automations = h.schedule("hourly", function() end),`),
		want{projectLine, "automations", "must be a list"})
}

func TestViewProblems(t *testing.T) {
	const fields = `  fields = {
    area = f.select { label = "Area", options = { { "api", label = "API" } } },
    notes = f.text { label = "Notes" },
    owner = f.user { label = "Owner" },
    age = f.computed { label = "Age", value = function() return 1 end },
  },
`
	tests := map[string]struct {
		view  string
		wants []want
	}{
		"plain table": {
			`v = { label = "V", layout = "list" },`,
			[]want{{projectLine, "views.v", "must be h.view{...}"}},
		},
		"layout": {
			`v = h.view { label = "V", layout = "grid" },`,
			[]want{{"v = h.view", "views.v.layout", `must be "list", "board" or "backlog"`}},
		},
		"layout missing": {
			`v = h.view { label = "V" },`,
			[]want{{"v = h.view", "views.v.layout", "is required"}},
		},
		"board needs columns": {
			`v = h.view { label = "V", layout = "board" },`,
			[]want{{"v = h.view", "views.v.columns", "is required for a board"}},
		},
		"columns on a list": {
			`v = h.view { label = "V", layout = "list", columns = "status" },`,
			[]want{{"v = h.view", "views.v.columns", "only boards have columns"}},
		},
		"swimlanes on a backlog": {
			`v = h.view { label = "V", layout = "backlog", swimlanes = "status" },`,
			[]want{{"v = h.view", "views.v.swimlanes", "only boards have swimlanes"}},
		},
		"sort on a board": {
			`v = h.view { label = "V", layout = "board", columns = "status", sort = { "title" } },`,
			[]want{{"v = h.view", "views.v.sort", "only list views are sorted"}},
		},
		"show unknown": {
			`v = h.view { label = "V", layout = "list", show = { "estimate" } },`,
			[]want{{"v = h.view", "views.v.show", `no attribute or field named "estimate"`}},
		},
		"sort unknown": {
			`v = h.view { label = "V", layout = "list", sort = { "-due" } },`,
			[]want{{"v = h.view", "views.v.sort", `no attribute or field named "due"`}},
		},
		"columns by text": {
			`v = h.view { label = "V", layout = "board", columns = "notes" },`,
			[]want{{"v = h.view", "views.v.columns", "can't group by notes, a text field"}},
		},
		"columns by unknown": {
			`v = h.view { label = "V", layout = "board", columns = "lane" },`,
			[]want{{"v = h.view", "views.v.columns", `no attribute or field named "lane"`}},
		},
		"column where": {
			`v = h.view { label = "V", layout = "board", columns = { { label = "A" } } },`,
			[]want{{"v = h.view", "views.v.columns[1].where", "is required"}},
		},
		"column label": {
			`v = h.view { label = "V", layout = "board", columns = { { where = { status = "todo" } } } },`,
			[]want{{"v = h.view", "views.v.columns[1].label", "is required"}},
		},
		"drop status": {
			`v = h.view { label = "V", layout = "board", columns = { { label = "A", where = { status = "todo" }, drop = { status = "gone" } } } },`,
			[]want{{"v = h.view", "views.v.columns[1].drop.status", "comes from the column's where"}},
		},
		"drop field": {
			`v = h.view { label = "V", layout = "board", columns = { { label = "A", where = { status = "todo" }, drop = { fields = { age = 1, lane = 2 } } } } },`,
			[]want{
				{"v = h.view", "views.v.columns[1].drop.fields.age", "computed fields can't be set"},
				{"v = h.view", "views.v.columns[1].drop.fields.lane", `no field named "lane"`},
			},
		},
		"query unknown key": {
			`v = h.view { label = "V", layout = "list", query = { colour = "red" } },`,
			[]want{{"v = h.view", "views.v.query.colour", "unknown key"}},
		},
		"query computed": {
			`v = h.view { label = "V", layout = "list", query = { age = 3 } },`,
			[]want{{"v = h.view", "views.v.query.age", "computed fields can't be queried"}},
		},
		"query status": {
			`v = h.view { label = "V", layout = "list", query = { status = { "todo", "closed" } } },`,
			[]want{{"v = h.view", "views.v.query.status[2]", `no status named "closed"`}},
		},
		"query type": {
			`v = h.view { label = "V", layout = "list", query = { type = "bug" } },`,
			[]want{{"v = h.view", "views.v.query.type", `no type named "bug"`}},
		},
		"query option": {
			`v = h.view { label = "V", layout = "list", query = { area = "web" } },`,
			[]want{{"v = h.view", "views.v.query.area", `area has no option "web"`}},
		},
		"query compares a status": {
			`v = h.view { label = "V", layout = "list", query = { status = q.lt("done") } },`,
			[]want{{"v = h.view", "views.v.query.status", "q.lt compares numbers, dates and times"}},
		},
		"query compares the wrong kind": {
			`v = h.view { label = "V", layout = "list", query = { created_at = q.lt(q.today()) } },`,
			[]want{{"v = h.view", "views.v.query.created_at", "must be a time, got q.today()"}},
		},
		"query empty list": {
			`v = h.view { label = "V", layout = "list", query = { status = {} } },`,
			[]want{{"v = h.view", "views.v.query.status", "an empty list matches nothing"}},
		},
		"q.me on a status": {
			`v = h.view { label = "V", layout = "list", query = { status = q.me() } },`,
			[]want{{"v = h.view", "views.v.query.status", "q.me() stands for a user"}},
		},
		"label": {
			`v = h.view { layout = "list" },`,
			[]want{{"v = h.view", "views.v.label", "is required"}},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			expectProblems(t, config(fields+"  views = {\n    "+tt.view+"\n  },"), tt.wants...)
		})
	}
}

func TestValueProblems(t *testing.T) {
	tests := map[string]struct {
		body  string
		wants []want
	}{
		"function as data": {
			`  views = { v = h.view { label = function() return "V" end, layout = "list" } },`,
			[]want{{"v = h.view", "views.v.label", "must be a string, got a function"}},
		},
		"table contains itself": {
			"  views = (function()\n    local show = {}\n    show[1] = show\n    return { v = h.view { label = \"V\", layout = \"list\", show = show } }\n  end)(),",
			[]want{{"v = h.view", "", "views.v.show[1]: contains itself"}},
		},
		"reserved key": {
			`  views = { v = h.view { label = "V", layout = "list", ["$kind"] = "x" } },`,
			[]want{{"v = h.view", "", "views.v: has a reserved key $kind"}},
		},
		"not a finite number": {
			`  fields = { points = f.number { label = "Points", max = 0/0 } },`,
			[]want{{"points = f.number", "", "fields.points.max: is not a finite number"}},
		},
		"boolean key": {
			`  fields = { points = f.number { label = "Points", [true] = 1 } },`,
			[]want{{"points = f.number", "", "fields.points: has a boolean key"}},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) { expectProblems(t, config(tt.body), tt.wants...) })
	}
}

func TestEveryProblemIsReportedInLineOrder(t *testing.T) {
	src := config(`
  fields = {
    notes = f.text { multiple = true },
    points = f.number { label = "Points", min = 3, max = 1 },
  },
  views = {
    v = h.view { label = "V", layout = "grid" },
  },
  colour = "red",`)
	problems := loadProblems(t, src)
	if len(problems) < 5 {
		t.Fatalf("want every problem, got %v", problems)
	}
	for i := 1; i < len(problems); i++ {
		if problems[i].Line < problems[i-1].Line {
			t.Fatalf("not in line order: %v", problems)
		}
	}
}
