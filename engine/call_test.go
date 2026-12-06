package engine_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"

	"app/engine"
	"app/engine/luau"
)

func guardConfig(guard string) string {
	return configWith(defaultTypes, `workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = { { "todo", label = "To Do" }, { "done", label = "Done" } },
      transitions = { { from = "todo", to = "done", guard = function(task, change)
`+guard+`
      end } },
    },
  },`, `  fields = { due = f.date { label = "Due" }, owner = f.user { label = "Owner" } },`)
}

func callGuard(t *testing.T, body string, host engine.Backend, args ...any) ([]any, error) {
	t.Helper()
	cfg := load(t, guardConfig(body))
	if host == nil {
		host = clock()
	}
	return cfg.Call(context.Background(), host, cfg.Project.Workflow("default").Transitions[0].Guard, args...)
}

func TestGuardResults(t *testing.T) {
	tests := map[string]struct {
		body string
		want string
	}{
		"nothing":            {`return`, "[]"},
		"true":               {`return true`, "[true]"},
		"false and message":  {`return false, "3 open child tasks"`, "[false 3 open child tasks]"},
		"condition directly": {`return 1 == 2, "never"`, "[false never]"},
		"nil then message":   {`return nil, "x"`, "[<nil> x]"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			res, err := callGuard(t, tt.body, nil)
			if err != nil {
				t.Fatal(err)
			}
			if fmt.Sprint(res) != tt.want {
				t.Fatalf("got %v, want %s", res, tt.want)
			}
		})
	}
}

func TestArgumentsReachTheFunction(t *testing.T) {
	res, err := callGuard(t, `return task.key, task.fields.points, change.to, change.comment`, nil,
		engine.Task{ID: 1, Key: "APP-1", Fields: map[string]any{"points": 3}},
		map[string]any{"from": "todo", "to": "done"})
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(res) != "[APP-1 3 done <nil>]" {
		t.Fatalf("got %v", res)
	}
}

func TestValuesCrossBothWays(t *testing.T) {
	day := date.Date{Year: 2026, Month: time.February, Day: 28}
	at := time.Date(2026, 12, 3, 9, 15, 30, 500_000_000, time.UTC)
	res, err := callGuard(t, `
        local d, at, span = task, change.at, change.span
        return d, d + time.days(1), at, at + time.hours(1), span, span * 2`, nil,
		day, map[string]any{"at": at, "span": 90 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	want := []any{
		day, date.Date{Year: 2026, Month: time.March, Day: 1},
		at, at.Add(time.Hour),
		90 * time.Minute, 180 * time.Minute,
	}
	if len(res) != len(want) {
		t.Fatalf("got %v", res)
	}
	for i := range want {
		if fmt.Sprint(res[i]) != fmt.Sprint(want[i]) {
			t.Errorf("result %d: got %v (%T), want %v", i+1, res[i], res[i], want[i])
		}
	}
}

func TestDataCallsReachTheHost(t *testing.T) {
	fake := &fakeHost{replies: map[string]any{
		"tasks.count":   2,
		"tasks.find":    []engine.Task{{ID: 2, Key: "APP-2", Fields: map[string]any{"due": date.Date{Year: 2026, Month: 12, Day: 1}}}},
		"tasks.create":  engine.Task{ID: 3, Key: "APP-3"},
		"cycles.find":   []any{},
		"cycles.count":  0,
		"cycles.create": map[string]any{"name": "Sprint 4"},
		"users.get":     engine.User{ID: 7, Handle: "dvjn", Name: "D"},
	}}
	res, err := callGuard(t, `
        local open = tasks.count { parent = "APP-1", status = { "todo" } }
        local overdue = tasks.find { due = q.lt(q.today()), owner = q.none }
        local created = tasks.create { type = "task", title = "Split" }
        local running = cycles.find { state = "running" }
        local n = cycles.count {}
        local sprint = cycles.create { kind = "sprint", starts_on = q.today() }
        local me = users.get("dvjn")
        return open, overdue[1].key, tostring(overdue[1].fields.due), created.key, #running, n, sprint.name, me.name`, fake.host())
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(res) != "[2 APP-2 2026-12-01 APP-3 0 0 Sprint 4 D]" {
		t.Fatalf("got %v", res)
	}
	var names []string
	for _, c := range fake.calls {
		names = append(names, c.name)
	}
	if fmt.Sprint(names) != "[tasks.count tasks.find tasks.create cycles.find cycles.count cycles.create users.get]" {
		t.Fatalf("calls %v", names)
	}
	// The host gets checked queries holding Go values, not the wire form.
	find := fake.calls[1].args[0].(engine.Query)
	if len(find) != 2 || find[0].Key != "due" || find[0].Op != "lt" || find[0].Values[0] != (date.Date{Year: 2026, Month: 12, Day: 3}) {
		t.Fatalf("due condition %+v", find)
	}
	if _, ok := find[1].Values[0].(engine.None); !ok || find[1].Key != "owner" {
		t.Fatalf("owner condition %+v", find[1])
	}
	if fmt.Sprint(fake.calls[0].args[0]) != "[{parent in [APP-1] []} {status in [todo] []}]" {
		t.Fatalf("count query %v", fake.calls[0].args[0])
	}
	if fmt.Sprint(fake.calls[3].args[0]) != "[{state in [running] []}]" {
		t.Fatalf("cycles query %v", fake.calls[3].args[0])
	}
	if fake.calls[6].args[0] != "dvjn" {
		t.Fatalf("users.get args %v", fake.calls[6].args)
	}
}

func TestHostErrorsAreLuaErrorsAtTheCaller(t *testing.T) {
	fake := &fakeHost{replies: map[string]any{"users.get": errors.New("no user nobody")}}
	src := guardConfig(`        local who = users.get("nobody")`)
	cfg := load(t, src)
	_, err := cfg.Call(context.Background(), fake.host(), cfg.Project.Workflow("default").Transitions[0].Guard)
	var re *engine.RunError
	if !errors.As(err, &re) || re.Line != lineOf(t, src, "local who = users.get") || !strings.Contains(re.Message, "no user nobody") {
		t.Fatalf("got %#v", err)
	}
}

func TestQueriesAreCheckedBeforeTheHost(t *testing.T) {
	tests := []struct{ code, msg string }{
		{`tasks.find { colour = "red" }`, "tasks.find: colour: unknown key"},
		{`tasks.count { status = "closed" }`, `tasks.count: status: no status named "closed"`},
		{`tasks.find { status = q.lt("done") }`, "tasks.find: status: q.lt compares numbers, dates and times"},
		{`tasks.find { owner = q.me() }`, "tasks.find: owner: q.me() works only in view queries"},
		{`tasks.find { due = "tomorrow" }`, "tasks.find: due: must be a date, got a string"},
		{`tasks.find { type = "task", status = {} }`, "tasks.find: status: an empty list matches nothing"},
		{`cycles.find { state = "soon" }`, `cycles.find: state: must be "upcoming", "running" or "past"`},
		{`cycles.count { colour = "red" }`, "cycles.count: colour: unknown key"},
		{`tasks.find(3)`, "tasks.find: must be a query table, got a number"},
	}
	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			fake := &fakeHost{}
			src := guardConfig("        local x = " + tt.code)
			cfg := load(t, src)
			_, err := cfg.Call(context.Background(), fake.host(), cfg.Project.Workflow("default").Transitions[0].Guard)
			var re *engine.RunError
			if !errors.As(err, &re) || re.Line != lineOf(t, src, "local x = ") || !strings.Contains(re.Message, tt.msg) {
				t.Fatalf("got %v, want %q", err, tt.msg)
			}
			if len(fake.calls) != 0 {
				t.Fatalf("the host saw a bad query: %v", fake.calls)
			}
		})
	}
}

func TestHostErrorsCanBeCaught(t *testing.T) {
	fake := &fakeHost{replies: map[string]any{"users.get": errors.New("no user nobody")}}
	res, err := callGuard(t, `
        local ok, err = pcall(users.get, "nobody")
        return ok, err`, fake.host())
	if err != nil {
		t.Fatal(err)
	}
	if res[0] != false || !strings.Contains(res[1].(string), "no user nobody") {
		t.Fatalf("got %v", res)
	}
}

func TestRuntimeErrorsCarryTheConfigLine(t *testing.T) {
	src := guardConfig(`        local f = task.fields.points
        return f.value`)
	cfg := load(t, src)
	_, err := cfg.Call(context.Background(), clock(), cfg.Project.Workflow("default").Transitions[0].Guard, map[string]any{"fields": map[string]any{}})
	var re *engine.RunError
	if !errors.As(err, &re) || re.Kind != luau.Runtime || re.Line != lineOf(t, src, "return f.value") {
		t.Fatalf("got %#v", err)
	}
	if re.Error() != fmt.Sprintf("config.lua:%d: %s", re.Line, re.Message) {
		t.Fatalf("Error() = %q", re.Error())
	}
}

func TestErrorsRaisedByTheConfig(t *testing.T) {
	_, err := callGuard(t, `error("checks failed")`, nil)
	var re *engine.RunError
	if !errors.As(err, &re) || re.Message != "checks failed" {
		t.Fatalf("got %#v", err)
	}
}

func TestCallTimeLimit(t *testing.T) {
	_, err := callGuard(t, `while true do end`, nil)
	var re *engine.RunError
	if !errors.As(err, &re) || re.Kind != luau.TimeLimit {
		t.Fatalf("got %#v", err)
	}
}

func TestCallMemoryLimit(t *testing.T) {
	e := engine.New(engine.Settings{MaxWorkers: 1, Limits: engine.Limits{Load: time.Second, Call: 10 * time.Second, Memory: 16 << 20}})
	cfg, err := e.Load(context.Background(), guardConfig(`local t = {} for i = 1, 1e9 do t[i] = string.rep("x", 100) .. i end`), clock())
	if err != nil {
		t.Fatal(err)
	}
	_, err = cfg.Call(context.Background(), clock(), cfg.Project.Workflow("default").Transitions[0].Guard)
	var re *engine.RunError
	if !errors.As(err, &re) || re.Kind != luau.MemoryLimit {
		t.Fatalf("got %#v", err)
	}
}

func TestCallUnknownFunction(t *testing.T) {
	cfg := load(t, config(""))
	if _, err := cfg.Call(context.Background(), clock(), ""); err == nil {
		t.Fatal("an empty handler must fail")
	}
	if _, err := cfg.Call(context.Background(), clock(), "automations[99].fn"); err == nil || !strings.Contains(err.Error(), "no function at automations[99].fn") {
		t.Fatalf("got %v", err)
	}
}

func TestFunctionsCannotReturnFunctions(t *testing.T) {
	_, err := callGuard(t, `return function() end`, nil)
	if err == nil || !strings.Contains(err.Error(), "cannot hold a function here") {
		t.Fatalf("got %v", err)
	}
}

func TestComputedFieldThroughTheHost(t *testing.T) {
	src := config(`
  fields = {
    progress = f.computed {
      label = "Progress",
      value = function(task)
        local total = tasks.count { parent = task }
        if total == 0 then
          return nil
        end
        return tasks.count { parent = task, status = "done" } / total
      end,
    },
  },`)
	cfg := load(t, src)
	for _, tt := range []struct {
		total, done float64
		want        string
	}{{0, 0, "[<nil>]"}, {4, 1, "[0.25]"}, {2, 2, "[1]"}} {
		host := func(name string, args []any) (any, error) {
			if len(args[0].(engine.Query)) == 2 {
				return tt.done, nil
			}
			return tt.total, nil
		}
		res, err := cfg.Call(context.Background(), host, cfg.Project.Field("progress").Value, engine.Task{ID: 1, Key: "APP-1"})
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprint(res) != tt.want {
			t.Errorf("total %v done %v: got %v, want %s", tt.total, tt.done, res, tt.want)
		}
	}
}

func TestPresetHooksRun(t *testing.T) {
	cfg := load(t, configWith(`types = { story = { label = "Story" } },`, defaultWorkflows, `
  fields = {
    assignee = f.assignee { assign_on = { "doing" } },
    estimate = f.estimate { scale = { 1, 2, 3, 5, 8 } },
  },`))
	p := cfg.Project
	ctx := context.Background()

	// assignee: the hook fills in an empty assignee with the actor. The
	// task passed in is a copy, so it returns nothing; the edit is the
	// engine's to read back once task objects exist.
	res, err := cfg.Call(ctx, clock(), p.Hooks[0].Fn,
		map[string]any{"fields": map[string]any{}}, map[string]any{"actor": map[string]any{"handle": "dvjn"}})
	if err != nil || len(res) != 0 {
		t.Fatalf("assignee hook: %v %v", res, err)
	}

	// estimate: values off the scale are rejected.
	for _, tt := range []struct {
		value any
		want  string
	}{{5, "[]"}, {4, "[false Estimate must be one of 1, 2, 3, 5, 8]"}, {nil, "[]"}} {
		res, err := cfg.Call(ctx, clock(), p.Hooks[1].Fn, map[string]any{"fields": map[string]any{"estimate": tt.value}})
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprint(res) != tt.want {
			t.Errorf("estimate %v: got %v, want %s", tt.value, res, tt.want)
		}
	}
}

func TestCycleNameFunction(t *testing.T) {
	cfg := load(t, config(`
  cycles = { sprint = h.cycle_kind { label = "Sprint", name = function(n) return ("Sprint %d"):format(n) end } },`))
	res, err := cfg.Call(context.Background(), clock(), cfg.Project.CycleKind("sprint").NameFn, 3)
	if err != nil || fmt.Sprint(res) != "[Sprint 3]" {
		t.Fatalf("got %v %v", res, err)
	}
}

func TestExampleGuardsRun(t *testing.T) {
	src := mustRead(t, "../examples/kanban.lua")
	cfg := load(t, src)
	approve := cfg.Project.Workflow("default").Transition("approve")
	for _, tt := range []struct {
		open float64
		want string
	}{{0, "[]"}, {2, "[false 2 open child tasks]"}} {
		host := func(name string, args []any) (any, error) {
			if name != "tasks.count" {
				return nil, fmt.Errorf("unexpected %s", name)
			}
			return tt.open, nil
		}
		res, err := cfg.Call(context.Background(), host, approve.Guard, engine.Task{ID: 1, Key: "SHOP-1"})
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprint(res) != tt.want {
			t.Errorf("open %v: got %v, want %s", tt.open, res, tt.want)
		}
	}
}

// Loading names functions by path while turning the project into data; a
// call finds them again without building anything. Both must agree.
func TestEveryHandlerCallsItsOwnFunction(t *testing.T) {
	cfg := load(t, configWith(defaultTypes, `workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = { { "todo", label = "To Do" }, { "done", label = "Done" } },
      transitions = {
        { from = "todo", to = "done", guard = function() return "guard 1" end },
        { from = "done", to = "todo", guard = function() return "guard 2" end },
      },
    },
  },`, `
  cycles = { sprint = h.cycle_kind { label = "Sprint", name = function() return "cycle name" end } },
  fields = {
    a = f.computed { label = "A", value = function() return "field a" end },
    b = f.computed { label = "B", value = function() return "field b" end },
    due = f.date { label = "Due", automations = function() return { h.after("task.create", function() return "from due" end) } end },
  },
  automations = {
    h.before("task.create", function() return "hook" end),
    h.schedule("hourly", function() return "job" end),
    h.command { name = "Go", run = function() return "command" end },
  },
  views = { v = h.view { label = "V", layout = "list", query = { due = q.lt(q.today()) } } },`))
	p := cfg.Project
	w := p.Workflow("default")
	refs := map[string]engine.Handler{
		"guard 1":    w.Transitions[0].Guard,
		"guard 2":    w.Transitions[1].Guard,
		"cycle name": p.CycleKind("sprint").NameFn,
		"field a":    p.Field("a").Value,
		"field b":    p.Field("b").Value,
		"from due":   p.Hooks[0].Fn,
		"hook":       p.Hooks[1].Fn,
		"job":        p.Jobs[0].Fn,
		"command":    p.Commands[0].Run,
	}
	paths := map[string]engine.Handler{
		"guard 1":    "workflows.default.transitions[1].guard",
		"cycle name": "cycles.sprint.name",
		"field a":    "fields.a.value",
		"from due":   "automations[1].fn",
		"command":    "automations[4].run",
	}
	for name, path := range paths {
		if refs[name] != path {
			t.Errorf("%s: path %q, want %q", name, refs[name], path)
		}
	}
	for want, ref := range refs {
		res, err := cfg.Call(context.Background(), clock(), ref)
		if err != nil {
			t.Fatal(err)
		}
		if len(res) != 1 || res[0] != want {
			t.Errorf("ref %s: got %v, want %q", ref, res, want)
		}
	}
}

func TestNilArgumentsKeepTheirPlace(t *testing.T) {
	res, err := callGuard(t, `return task == nil, change.to`, nil, nil, map[string]any{"to": "done"})
	if err != nil || fmt.Sprint(res) != "[true done]" {
		t.Fatalf("got %v %v", res, err)
	}
}

func TestTasksLoadWhatTheyWereNotSent(t *testing.T) {
	fake := &fakeHost{replies: map[string]any{
		"tasks.get":  engine.Task{ID: 9, Key: "APP-9", Title: "Story", Type: "story", Status: "doing"},
		"tasks.find": []engine.Task{{ID: 10, Key: "APP-10", Title: "Child"}},
	}}
	res, err := callGuard(t, `
        local parent = task.parent
        local key = parent.key
        local title, status = parent.title, parent.status
        local kids = task:children { status = "todo" }
        return key, title, status, parent == task.parent, task == parent, kids[1].title, tostring(task), task.description`, fake.host(),
		engine.Task{ID: 5, Key: "APP-5", Title: "Sub", Parent: &engine.TaskRef{ID: 9, Key: "APP-9"}})
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(res) != "[APP-9 Story doing true false Child APP-5 <nil>]" {
		t.Fatalf("got %v", res)
	}
	if len(fake.calls) != 2 || fake.calls[0].name != "tasks.get" || fmt.Sprint(fake.calls[0].args) != "[9]" {
		t.Fatalf("the parent must load once, on its first unsent attribute: %v", fake.calls)
	}
	if fmt.Sprint(fake.calls[1].args[0]) != "[{parent in [{5 APP-5}] []} {status in [todo] []}]" {
		t.Fatalf("children query %v", fake.calls[1].args[0])
	}
}

func TestTasksAndUsersAreValues(t *testing.T) {
	fake := &fakeHost{replies: map[string]any{"users.get": engine.User{ID: 7, Handle: "dvjn", Name: "D"}}}
	res, err := callGuard(t, `
        local me = users.get("dvjn")
        local renamed = pcall(function() task.title = "x" end)
        local edited = pcall(function() task.fields.points = 1 end)
        local tagged = pcall(function() table.insert(task.tags, "x") end)
        return me == task.fields.owner, me.name, tostring(me), renamed, edited, tagged`, fake.host(),
		engine.Task{ID: 1, Key: "APP-1", Tags: []string{"a"}, Fields: map[string]any{"owner": engine.User{ID: 7}, "points": 3}})
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(res) != "[true D dvjn false false false]" {
		t.Fatalf("got %v", res)
	}
}

func TestProposedTasksComeBackEdited(t *testing.T) {
	task := engine.Task{ID: 7, Key: "APP-7", Title: "Cart", Type: "task", Status: "todo", Tags: []string{"web"},
		Fields: map[string]any{"due": date.Of(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))}, Proposed: true}
	change := engine.Change{From: "todo", To: "done", Actor: &engine.User{ID: 1, Handle: "dvjn", Name: "Divya"}, Source: map[string]any{"kind": "user"}}
	res, err := callGuard(t, `
        task.title = task.title .. " page"
        table.insert(task.tags, change.actor.handle)
        task.fields.due = nil
        task.fields.owner = change.actor
        return true`, nil, task, change)
	if err != nil {
		t.Fatal(err)
	}
	rest, edits, err := engine.SplitEdits(res)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(rest) != "[true]" || edits.Title != "Cart page" || fmt.Sprint(edits.Tags) != "[web dvjn]" {
		t.Fatalf("results %v, edits %+v", rest, edits)
	}
	if _, kept := edits.Fields["due"]; kept {
		t.Fatalf("due is still set: %v", edits.Fields)
	}
	if u, _ := edits.Fields["owner"].(engine.User); u.ID != 1 {
		t.Fatalf("owner %v", edits.Fields["owner"])
	}
}

func TestOnlyProposedTasksAndNotChangesCanBeAssigned(t *testing.T) {
	task := engine.Task{ID: 7, Key: "APP-7", Title: "Cart", Type: "task", Status: "todo"}
	change := engine.Change{Source: map[string]any{"kind": "user"}}
	for body, want := range map[string]string{
		`task.title = "x"`:         "tasks can only be assigned to in a before hook",
		`change.comment = "x"`:     "readonly",
		`change.source.kind = "x"`: "readonly",
	} {
		_, err := callGuard(t, body, nil, task, change)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", body, err, want)
		}
	}
	task.Proposed = true
	if _, err := callGuard(t, `task.status = "done"`, nil, task, change); err == nil || !strings.Contains(err.Error(), "status can't be assigned") {
		t.Errorf("status: %v", err)
	}
}
