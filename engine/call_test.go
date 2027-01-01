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
      transitions = { { from = "todo", to = "done", guard = function(item, change)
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
		"false and message":  {`return false, "3 open child work items"`, "[false 3 open child work items]"},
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
	res, err := callGuard(t, `return item.key, item.fields.points, change.to, change.comment`, nil,
		engine.WorkItem{ID: 1, Key: "APP-1", Fields: map[string]any{"points": 3}},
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
        local d, at, span = item, change.at, change.span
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
		"work_items.count":  2,
		"work_items.find":   []engine.WorkItem{{ID: 2, Key: "APP-2", Fields: map[string]any{"due": date.Date{Year: 2026, Month: 12, Day: 1}}}},
		"work_items.create": engine.WorkItem{ID: 3, Key: "APP-3"},
		"users.get":         engine.User{ID: 7, Handle: "dvjn", Name: "D"},
	}}
	res, err := callGuard(t, `
        local open = work_items.count { parent = "APP-1", status = { "todo" } }
        local overdue = work_items.find { due = q.lt(q.today()), owner = q.none }
        local created = work_items.create { type = "task", title = "Split" }
        local first = work_items.find({ type = "task" }, { sort = { "-due" }, limit = 1 })
        local me = users.get("dvjn")
        return open, overdue[1].key, tostring(overdue[1].fields.due), created.key, #first, me.name`, fake.host())
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(res) != "[2 APP-2 2026-12-01 APP-3 1 D]" {
		t.Fatalf("got %v", res)
	}
	var names []string
	for _, c := range fake.calls {
		names = append(names, c.name)
	}
	if fmt.Sprint(names) != "[work_items.count work_items.find work_items.create work_items.find users.get]" {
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
	if opts := fake.calls[3].args[1].(engine.FindOptions); fmt.Sprint(opts) != "{[-due] 1}" {
		t.Fatalf("find options %+v", opts)
	}
	if fake.calls[4].args[0] != "dvjn" {
		t.Fatalf("users.get args %v", fake.calls[4].args)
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
		{`work_items.find { colour = "red" }`, "work_items.find: colour: unknown key"},
		{`work_items.count { status = "closed" }`, `work_items.count: status: no status named "closed"`},
		{`work_items.find { status = q.lt("done") }`, "work_items.find: status: q.lt compares numbers, dates and times"},
		{`work_items.find { owner = q.me() }`, "work_items.find: owner: q.me() works only in view queries"},
		{`work_items.find { due = "tomorrow" }`, "work_items.find: due: must be a date, got a string"},
		{`work_items.find { type = "task", status = {} }`, "work_items.find: status: an empty list matches nothing"},
		{`work_items.find({}, { sort = { "colour" } })`, `work_items.find: sort: no attribute or stored field named "colour"`},
		{`work_items.find({}, { limit = 0 })`, "work_items.find: limit must be a whole number from 1"},
		{`work_items.find(3)`, "work_items.find: must be a query table, got a number"},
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
	src := guardConfig(`        local f = item.fields.points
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
      value = function(item)
        local total = work_items.count { parent = item }
        if total == 0 then
          return nil
        end
        return work_items.count { parent = item, status = "done" } / total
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
		res, err := cfg.Call(context.Background(), host, cfg.Project.Field("progress").Value, engine.WorkItem{ID: 1, Key: "APP-1"})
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
	// work item passed in is a copy, so it returns nothing; the edit is the
	// engine's to read back once work item objects exist.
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

func TestExampleGuardsRun(t *testing.T) {
	src := mustRead(t, "../examples/kanban.lua")
	cfg := load(t, src)
	approve := cfg.Project.Workflow("default").Transition("approve")
	for _, tt := range []struct {
		open float64
		want string
	}{{0, "[]"}, {2, "[false 2 open child work items]"}} {
		host := func(name string, args []any) (any, error) {
			if name != "work_items.count" {
				return nil, fmt.Errorf("unexpected %s", name)
			}
			return tt.open, nil
		}
		res, err := cfg.Call(context.Background(), host, approve.Guard, engine.WorkItem{ID: 1, Key: "SHOP-1"})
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
  fields = {
    a = f.computed { label = "A", value = function() return "field a" end },
    b = f.computed { label = "B", value = function() return "field b" end },
    due = f.date { label = "Due", automations = function() return { h.after { name = "Hook", on = "work_item.create", run = function() return "from due" end } } end },
  },
  automations = {
    h.before { name = "Hook", on = "work_item.create", run = function() return "hook" end },
    h.schedule { name = "Hook", when = "hourly", run = function() return "job" end },
    h.command { name = "Go", run = function() return "command" end },
  },
  views = { v = h.view { label = "V", layout = "list", query = { due = q.lt(q.today()) } } },`))
	p := cfg.Project
	w := p.Workflow("default")
	refs := map[string]engine.Handler{
		"guard 1":  w.Transitions[0].Guard,
		"guard 2":  w.Transitions[1].Guard,
		"field a":  p.Field("a").Value,
		"field b":  p.Field("b").Value,
		"from due": p.Hooks[0].Fn,
		"hook":     p.Hooks[1].Fn,
		"job":      p.Jobs[0].Fn,
		"command":  p.Commands[0].Run,
	}
	paths := map[string]engine.Handler{
		"guard 1":  "workflows.default.transitions[1].guard",
		"field a":  "fields.a.value",
		"from due": "automations[1].run",
		"command":  "automations[4].run",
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
	res, err := callGuard(t, `return item == nil, change.to`, nil, nil, map[string]any{"to": "done"})
	if err != nil || fmt.Sprint(res) != "[true done]" {
		t.Fatalf("got %v %v", res, err)
	}
}

func TestWorkItemsLoadWhatTheyWereNotSent(t *testing.T) {
	fake := &fakeHost{replies: map[string]any{
		"work_items.get":  engine.WorkItem{ID: 9, Key: "APP-9", Title: "Story", Type: "story", Status: "doing"},
		"work_items.find": []engine.WorkItem{{ID: 10, Key: "APP-10", Title: "Child"}},
	}}
	res, err := callGuard(t, `
        local parent = item.parent
        local key = parent.key
        local title, status = parent.title, parent.status
        local kids = item:children { status = "todo" }
        return key, title, status, parent == item.parent, item == parent, kids[1].title, tostring(item), item.description`, fake.host(),
		engine.WorkItem{ID: 5, Key: "APP-5", Title: "Sub", Parent: &engine.WorkItemRef{ID: 9, Key: "APP-9"}})
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(res) != "[APP-9 Story doing true false Child APP-5 <nil>]" {
		t.Fatalf("got %v", res)
	}
	if len(fake.calls) != 2 || fake.calls[0].name != "work_items.get" || fmt.Sprint(fake.calls[0].args) != "[9]" {
		t.Fatalf("the parent must load once, on its first unsent attribute: %v", fake.calls)
	}
	if fmt.Sprint(fake.calls[1].args[0]) != "[{parent in [{5 APP-5}] []} {status in [todo] []}]" {
		t.Fatalf("children query %v", fake.calls[1].args[0])
	}
}

func TestWorkItemsAndUsersAreValues(t *testing.T) {
	fake := &fakeHost{replies: map[string]any{"users.get": engine.User{ID: 7, Handle: "dvjn", Name: "D"}}}
	res, err := callGuard(t, `
        local me = users.get("dvjn")
        local renamed = pcall(function() item.title = "x" end)
        local edited = pcall(function() item.fields.points = 1 end)
        local tagged = pcall(function() table.insert(item.tags, "x") end)
        return me == item.fields.owner, me.name, tostring(me), renamed, edited, tagged`, fake.host(),
		engine.WorkItem{ID: 1, Key: "APP-1", Tags: []string{"a"}, Fields: map[string]any{"owner": engine.User{ID: 7}, "points": 3}})
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(res) != "[true D dvjn false false false]" {
		t.Fatalf("got %v", res)
	}
}

func TestProposedWorkItemsComeBackEdited(t *testing.T) {
	item := engine.WorkItem{ID: 7, Key: "APP-7", Title: "Cart", Type: "task", Status: "todo", Tags: []string{"web"},
		Fields: map[string]any{"due": date.Of(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))}, Proposed: true}
	change := engine.Change{From: "todo", To: "done", Actor: &engine.User{ID: 1, Handle: "dvjn", Name: "Divya"}, Source: map[string]any{"kind": "user"}}
	res, err := callGuard(t, `
        item.title = item.title .. " page"
        table.insert(item.tags, change.actor.handle)
        item.fields.due = nil
        item.fields.owner = change.actor
        return true`, nil, item, change)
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

func TestOnlyProposedWorkItemsAndNotChangesCanBeAssigned(t *testing.T) {
	item := engine.WorkItem{ID: 7, Key: "APP-7", Title: "Cart", Type: "task", Status: "todo"}
	change := engine.Change{Source: map[string]any{"kind": "user"}}
	for body, want := range map[string]string{
		`item.title = "x"`:         "work items can only be assigned to in a before hook",
		`change.comment = "x"`:     "readonly",
		`change.source.kind = "x"`: "readonly",
	} {
		_, err := callGuard(t, body, nil, item, change)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", body, err, want)
		}
	}
	item.Proposed = true
	if _, err := callGuard(t, `item.status = "done"`, nil, item, change); err == nil || !strings.Contains(err.Error(), "status can't be assigned") {
		t.Errorf("status: %v", err)
	}
}

func TestWorkItemsReadTheirLinks(t *testing.T) {
	fake := &fakeHost{replies: map[string]any{"work_item.links": []engine.WorkItem{{ID: 9, Key: "APP-9", Title: "Blocker", Status: "todo"}}}}
	item := engine.WorkItem{ID: 5, Key: "APP-5", Title: "Story"}
	res, err := callGuard(t, `
        local all = item:links("related")
        local blockers = item:links("blocks", { inverse = true })
        return #all, blockers[1].key, blockers[1].status`, fake.host(), item)
	if err != nil || fmt.Sprint(res) != "[1 APP-9 todo]" {
		t.Fatalf("got %v %v", res, err)
	}
	if len(fake.calls) != 2 || fmt.Sprint(fake.calls[0].args) != "[5 related false]" || fmt.Sprint(fake.calls[1].args) != "[5 blocks true]" {
		t.Fatalf("calls = %v", fake.calls)
	}
	for body, want := range map[string]string{
		`return item.links("blocks")`:                     "with a colon",
		`return item:links()`:                             "takes the name of a link",
		`return item:links("blocks", "inverse")`:          "takes its options as a table",
		`return item:links("blocks", { reverse = true })`: `no option "reverse"`,
	} {
		if _, err := callGuard(t, body, fake.host(), item); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", body, err, want)
		}
	}
}
