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

func TestModulesLoadByName(t *testing.T) {
	res := mustProbe(t, `
		local names = { "hectic", "hectic.fields", "hectic.query", "hectic.time", "hectic.tasks", "hectic.cycles", "hectic.users" }
		local out = {}
		for _, name in names do
			table.insert(out, type(require(name)))
		end
		return table.concat(out, ",")`, nil)
	if res[0] != "table,table,table,table,table,table,table" {
		t.Fatalf("got %v", res)
	}
}

func TestRequireGivesTheSameModule(t *testing.T) {
	res := mustProbe(t, `return require("hectic.time") == require("hectic.time")`, nil)
	if res[0] != true {
		t.Fatalf("got %v", res)
	}
}

func TestModuleContents(t *testing.T) {
	tests := map[string][]string{
		"hectic":        {"project", "workflow", "cycle_kind", "view", "command", "before", "after", "schedule"},
		"hectic.fields": {"text", "number", "select", "date", "list", "user", "task", "cycle", "computed", "assignee", "due", "estimate"},
		"hectic.query":  {"ne", "lt", "lte", "gt", "gte", "none", "me", "now", "today"},
		"hectic.time":   {"hours", "days", "weeks"},
		"hectic.tasks":  {"find", "count", "create"},
		"hectic.cycles": {"find", "count", "create"},
		"hectic.users":  {"get"},
	}
	for module, names := range tests {
		t.Run(module, func(t *testing.T) {
			res := mustProbe(t, fmt.Sprintf(`
				local m = require(%q)
				local keys = {}
				for k in pairs(m) do table.insert(keys, k) end
				table.sort(keys)
				return table.concat(keys, ",")`, module), nil)
			got := strings.Split(res[0].(string), ",")
			for _, n := range names {
				if !contains(got, n) {
					t.Errorf("%s lacks %s (has %v)", module, n, got)
				}
			}
			if len(got) != len(names) {
				t.Errorf("%s has %v, want exactly %v", module, got, names)
			}
		})
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestRequireUnknownModule(t *testing.T) {
	for _, name := range []string{`"os"`, `"hectic.http"`, `"hectic/time"`, `nil`} {
		src := header + "\nlocal m = require(" + name + ")\nreturn h.project {}\n"
		expectProblems(t, src, want{marker: "local m = require", msg: "not found: the available modules are hectic"})
	}
}

func TestModulesAreFrozen(t *testing.T) {
	src := header + "\nh.project = function() end\nreturn h.project {}\n"
	expectProblems(t, src, want{marker: "h.project = function", msg: "readonly"})
}

func TestStandardLibrariesAreFrozen(t *testing.T) {
	src := header + "\nstring.upper = function() return \"\" end\nreturn h.project {}\n"
	expectProblems(t, src, want{marker: "string.upper =", msg: "readonly"})
}

func TestSandboxHidesTheOutsideWorld(t *testing.T) {
	res := mustProbe(t, `
		local visible = {}
		local env = { os = os, io = io, debug = debug, loadstring = loadstring, dofile = dofile,
			getfenv = getfenv, setfenv = setfenv, collectgarbage = collectgarbage, newproxy = newproxy,
			print = print, _G = _G, gcinfo = gcinfo, coroutine = coroutine, buffer = buffer, bit32 = bit32 }
		for name in pairs(env) do table.insert(visible, name) end
		table.sort(visible)
		return table.concat(visible, ",")`, nil)
	if res[0] != "" {
		t.Fatalf("visible from inside the sandbox: %v", res[0])
	}
}

func TestSandboxHasNoRandom(t *testing.T) {
	res := mustProbe(t, `return math.random == nil, math.randomseed == nil`, nil)
	if fmt.Sprint(res) != "[true true]" {
		t.Fatalf("math.random is visible: %v", res)
	}
}

func TestSandboxKeepsTheLanguage(t *testing.T) {
	res := mustProbe(t, `
		local words = {}
		for w in ("a b c"):gmatch("%a") do table.insert(words, w:upper()) end
		local ok, err = pcall(error, "boom")
		return table.concat(words), math.floor(2.7), utf8.len("héllo"), select("#", 1, 2),
			tostring(12), tonumber("3"), ok, type(err), #table.pack(1, 2, 3)`, nil)
	want := []any{"ABC", 2.0, 5.0, 2.0, "12", 3.0, false, "string", 3.0}
	if fmt.Sprint(res) != fmt.Sprint(want) {
		t.Fatalf("got %v, want %v", res, want)
	}
}

func TestGlobalsLastOneCall(t *testing.T) {
	cfg := load(t, config(`
  fields = {
    count = f.computed {
      label = "Count",
      value = function()
        calls = (calls or 0) + 1
        return calls
      end,
    },
  },`))
	ref := cfg.Project.Field("count").Value
	worker, err := cfg.NewWorker(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer worker.Close()
	for range 3 {
		fresh, err := cfg.Call(context.Background(), clock(), ref)
		if err != nil {
			t.Fatal(err)
		}
		kept, err := worker.Call(context.Background(), clock(), ref)
		if err != nil {
			t.Fatal(err)
		}
		if fresh[0] != 1.0 || kept[0] != 1.0 {
			t.Fatalf("a global outlived its call: fresh %v, worker %v", fresh, kept)
		}
	}
}

func TestGlobalsSetWhileLoadingStay(t *testing.T) {
	cfg := load(t, header+`
LIMIT = 3
return h.project {
  key = "APP", name = "App",
  `+defaultTypes+`
  `+defaultWorkflows+`
  fields = { n = f.computed { label = "N", value = function()
    LIMIT = LIMIT + 1
    string = nil
    return LIMIT, type(string)
  end } },
}
`)
	worker, err := cfg.NewWorker(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer worker.Close()
	for range 2 {
		res, err := worker.Call(context.Background(), clock(), cfg.Project.Field("n").Value)
		if err != nil || fmt.Sprint(res) != "[4 table]" {
			t.Fatalf("got %v %v", res, err)
		}
	}
}

func TestTheConfigCanSetGlobalsWhileLoading(t *testing.T) {
	load(t, header+"\nWIP = 3\nreturn h.project { key = \"APP\", name = tostring(WIP), "+defaultTypes+" "+defaultWorkflows+" }\n")
}

func TestDataModulesAreRuntimeOnly(t *testing.T) {
	for _, call := range []string{
		`tasks.find { status = "todo" }`,
		`tasks.count {}`,
		`tasks.create { type = "task", title = "x" }`,
		`cycles.find {}`,
		`cycles.count {}`,
		`cycles.create { kind = "sprint" }`,
		`users.get("dvjn")`,
	} {
		t.Run(call, func(t *testing.T) {
			src := header + "\nlocal x = " + call + "\nreturn h.project {}\n"
			name := call[:strings.IndexAny(call, " (")]
			expectProblems(t, src, want{marker: "local x = ", msg: name + " is only available inside hooks, guards, computed fields, commands and scheduled jobs"})
		})
	}
}

func TestDataModulesInsideAViewDeclaration(t *testing.T) {
	src := config(`
  views = {
    stale = h.view { label = "Stale", layout = "list", query = { key = tasks.find({})[1] } },
  },`)
	expectProblems(t, src, want{marker: "stale = h.view", msg: "tasks.find is only available inside hooks"})
}

func TestDeclarationsAreLoadOnly(t *testing.T) {
	for _, call := range []string{
		`h.view { label = "V", layout = "list" }`,
		`h.before("task.create", function() end)`,
		`h.schedule("hourly", function() end)`,
		`f.text { label = "x" }`,
		`f.assignee {}`,
	} {
		t.Run(call, func(t *testing.T) {
			res, err := probe(t, "\n\n        return "+call, nil)
			var re *engine.RunError
			if !errors.As(err, &re) || !strings.Contains(re.Message, "is only available while the config loads") {
				t.Fatalf("got %v %v", res, err)
			}
		})
	}
}

func TestTimeAndQueryWorkWhileLoading(t *testing.T) {
	cfg := load(t, config(`
  fields = { due = f.date { label = "Due" } },
  views = {
    overdue = h.view { label = "Overdue", layout = "list", query = { due = q.lt(q.today() + time.days(1)) } },
  },`))
	v := cfg.Project.View("overdue")
	want := engine.Relative{Base: "today", Offset: 24 * time.Hour}
	if len(v.Query) != 1 || v.Query[0].Op != "lt" || v.Query[0].Values[0] != want {
		t.Fatalf("query %+v", v.Query)
	}
}

func TestRelativeValuesInViews(t *testing.T) {
	cfg := load(t, config(`
  fields = { due = f.date { label = "Due" } },
  views = {
    stale = h.view { label = "Stale", layout = "list", query = { updated_at = q.lt(q.now() - time.days(14)) } },
    soon = h.view { label = "Soon", layout = "list", query = { due = { q.today(), q.today() + time.days(1), time.days(2) + q.today() } } },
    recent = h.view { label = "Recent", layout = "list", query = { created_at = q.gte(q.now() - time.hours(36) + time.hours(12)) } },
  },`))
	p := cfg.Project
	if got := p.View("stale").Query[0].Values[0]; got != (engine.Relative{Base: "now", Offset: -14 * 24 * time.Hour}) {
		t.Fatalf("stale %v", got)
	}
	if got := fmt.Sprint(p.View("soon").Query[0].Values); got != "[q.today() q.today() + 24h0m0s q.today() + 48h0m0s]" {
		t.Fatalf("soon %v", got)
	}
	if got := p.View("recent").Query[0].Values[0]; got != (engine.Relative{Base: "now", Offset: -24 * time.Hour}) {
		t.Fatalf("recent %v", got)
	}
}

func TestRelativeValuesResolve(t *testing.T) {
	now := time.Date(2026, 12, 3, 14, 30, 0, 0, time.UTC)
	tests := []struct {
		r    engine.Relative
		want any
	}{
		{engine.Relative{Base: "now"}, now},
		{engine.Relative{Base: "now", Offset: -14 * 24 * time.Hour}, now.AddDate(0, 0, -14)},
		{engine.Relative{Base: "today"}, date.Date{Year: 2026, Month: 12, Day: 3}},
		{engine.Relative{Base: "today", Offset: 29 * 24 * time.Hour}, date.Date{Year: 2027, Month: 1, Day: 1}},
		{engine.Relative{Base: "today", Offset: 23 * time.Hour}, date.Date{Year: 2026, Month: 12, Day: 3}},
		{engine.Relative{Base: "today", Offset: -36 * time.Hour}, date.Date{Year: 2026, Month: 12, Day: 2}},
	}
	for _, tt := range tests {
		if got := tt.r.At(now); got != tt.want {
			t.Errorf("%v at %v = %v, want %v", tt.r, now, got, tt.want)
		}
	}
}

func TestRelativeValuesOnlyShift(t *testing.T) {
	tests := map[string]struct{ code, msg string }{
		"weekday":       {`local x = q.today():weekday()`, "q.today() made while the config loads stands for when a query runs"},
		"compare":       {`local x = q.today() < q.today()`, "can only be shifted with durations"},
		"add a number":  {`local x = q.now() + 1`, "q.now() made while the config loads"},
		"subtract them": {`local x = q.now() - q.now()`, "can only be shifted with durations"},
		"multiply":      {`local x = q.now() * 2`, "can only be shifted with durations"},
		"shifted name":  {`local x = (q.today() - time.days(3)):weekday()`, "q.today() - 3d made while the config loads"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			src := header + "\n" + tt.code + "\nreturn h.project {}\n"
			expectProblems(t, src, want{marker: tt.code, msg: tt.msg})
		})
	}
}

func TestRelativeValuesOutsideQueries(t *testing.T) {
	expectProblems(t, config(`  views = { v = h.view { label = q.today(), layout = "list" } },`),
		want{"v = h.view", "views.v.label", "must be a string, got q.today()"})
	expectProblems(t, config(`  fields = { due = f.date { label = "Due" } },
  views = { v = h.view { label = "V", layout = "list", query = { due = q.now() } } },`),
		want{"v = h.view", "views.v.query.due", "must be a date, got q.now()"})
}

func TestClockIsConcreteWhileRunning(t *testing.T) {
	res := mustProbe(t, `return q.now(), q.today(), (q.today() + time.days(1)):weekday(), q.now() > q.now() - time.hours(1)`, nil)
	if fmt.Sprint(res) != fmt.Sprint([]any{fixedNow, date.Date{Year: 2026, Month: 12, Day: 3}, "friday", true}) {
		t.Fatalf("got %v", res)
	}
}

func TestDeclarationsCheckTheirArguments(t *testing.T) {
	tests := map[string]struct{ code, msg string }{
		"h.workflow string":   {`h.workflow "default"`, "h.workflow takes a table"},
		"h.view nothing":      {`h.view()`, "h.view takes a table"},
		"h.before no event":   {`h.before(function() end)`, "h.before takes an event name first"},
		"h.after bad filter":  {`h.after("task.create", "done", function() end)`, "h.after takes a filter table or nothing"},
		"h.after no function": {`h.after("task.create", {})`, "h.after takes a function last"},
		"h.schedule no when":  {`h.schedule(function() end)`, "h.schedule takes when it runs first"},
		"h.schedule no fn":    {`h.schedule("hourly")`, "h.schedule takes a function last"},
		"f.text string":       {`f.text "Notes"`, "f.text takes a table"},
		"f.assignee string":   {`f.assignee "me"`, "f.assignee takes a table"},
		"q.lt nothing":        {`q.lt()`, "q.lt takes a value to compare with"},
		"time.days string":    {`time.days("3")`, "time.days takes a number, got string"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			src := header + "\nlocal x = " + tt.code + "\nreturn h.project {}\n"
			expectProblems(t, src, want{marker: "local x = ", msg: tt.msg})
		})
	}
}

func TestLoadTimeLimit(t *testing.T) {
	src := header + "\nwhile true do end\n"
	problems := loadProblems(t, src)
	if len(problems) != 1 || !strings.Contains(problems[0].Message, "time limit exceeded") {
		t.Fatalf("got %v", problems)
	}
}

func TestLoadMemoryLimit(t *testing.T) {
	src := header + "\nlocal t = {}\nfor i = 1, 1e9 do t[i] = string.rep(\"x\", 100) .. i end\n"
	problems := loadProblems(t, src)
	if len(problems) != 1 || !strings.Contains(problems[0].Message, "memory limit exceeded") {
		t.Fatalf("got %v", problems)
	}
}

func TestLoadHonoursTheContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := engine.Load(ctx, config(""), clock())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}

func TestLuauErrorKindsSurvive(t *testing.T) {
	res, err := probe(t, "while true do end", nil)
	var re *engine.RunError
	if !errors.As(err, &re) || re.Kind != luau.TimeLimit {
		t.Fatalf("got %v %v", res, err)
	}
}
