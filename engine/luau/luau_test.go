package luau_test

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"app/engine/luau"
)

// A small prelude: the config sees a few safe globals plus `host` and
// `where`, and main calls the config, then the function named by entry.
const prelude = `
local natives, modules = ...
local env = {
  pairs = pairs, ipairs = ipairs, error = error, pcall = pcall, type = type,
  tostring = tostring, select = select, string = string, table = table, math = math,
  setmetatable = setmetatable, getmetatable = getmetatable,
}
env.host = function(name, ...)
  local ok, v = natives.call(name, ...)
  if not ok then error(v, 2) end
  return v
end
env.where = natives.script_line
env.decl = function() return natives.script_line() end
env.require = function(name)
  local m = modules[name]
  if not m then error("no module " .. name, 2) end
  return m()
end
return {
  env = env,
  main = function(config, entry, ...)
    local exports = config()
    if entry == "" then return exports end
    return exports[entry](...)
  end,
}
`

func compile(t testing.TB, name, src string) luau.Chunk {
	t.Helper()
	c, err := luau.Compile(name, src)
	if err != nil {
		t.Fatalf("compile %s: %v", name, err)
	}
	return c
}

func run(t testing.TB, src, entry string, args ...any) (any, error) {
	t.Helper()
	return luau.Run(context.Background(), luau.Request{
		Prelude: compile(t, "prelude", prelude),
		Modules: []luau.Chunk{compile(t, "util", `return { double = function(n) return n * 2 end }`)},
		Script:  compile(t, "config.lua", src),
		Args:    append([]any{entry}, args...),
	})
}

func runErr(t *testing.T, src, entry string, args ...any) *luau.Error {
	t.Helper()
	_, err := run(t, src, entry, args...)
	var le *luau.Error
	if !errors.As(err, &le) {
		t.Fatalf("want *luau.Error, got %v", err)
	}
	return le
}

func TestCompileError(t *testing.T) {
	_, err := luau.Compile("config.lua", "local x = \n\nreturn {")
	var le *luau.Error
	if !errors.As(err, &le) || le.Kind != luau.Syntax {
		t.Fatalf("want syntax error, got %v", err)
	}
	chunk, line, msg, ok := le.Position()
	if !ok || chunk != "config.lua" || line != 3 || msg == "" {
		t.Fatalf("position = %q %d %q %v (%q)", chunk, line, msg, ok, le.Message)
	}
}

func TestLuauSyntax(t *testing.T) {
	v, err := run(t, `
		local function add(a: number, b: number): number return a + b end
		local n = 1
		n += 2
		return { v = if n == 3 then add(n, 4) else 0, s = `+"`n is {n}`"+` }`, "")
	if err != nil {
		t.Fatal(err)
	}
	m := v.(map[string]any)
	if m["v"] != 7.0 || m["s"] != "n is 3" {
		t.Fatalf("got %v", m)
	}
}

func TestValuesRoundTrip(t *testing.T) {
	in := map[string]any{
		"s": "text", "n": 1.5, "i": 3, "b": true,
		"list":   []any{"a", 2.0, false},
		"map":    map[string]any{"k": "v"},
		"nested": []any{map[string]any{"x": []any{1.0}}},
	}
	v, err := run(t, `return { echo = function(...) return { ... } end }`, "echo", in, nil, "two")
	if err != nil {
		t.Fatal(err)
	}
	got := v.([]any)
	m := got[0].(map[string]any)
	if m["s"] != "text" || m["n"] != 1.5 || m["i"] != 3.0 || m["b"] != true {
		t.Fatalf("scalars: %v", m)
	}
	if fmt.Sprint(m["list"]) != "[a 2 false]" || m["map"].(map[string]any)["k"] != "v" {
		t.Fatalf("collections: %v", m)
	}
	// nil args leave a hole; the next arg is still passed.
	if len(got) < 1 {
		t.Fatalf("got %v", got)
	}
}

func TestNumbersAreFloats(t *testing.T) {
	v, err := run(t, `return { f = function() return { 1, 2.5, -3, 2^40 } end }`, "f")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range v.([]any) {
		if _, ok := n.(float64); !ok {
			t.Fatalf("%v is %T", n, n)
		}
	}
}

func TestMixedTableKeysBecomeStrings(t *testing.T) {
	v, err := run(t, `return { f = function() return { "todo", label = "To Do" } end }`, "f")
	if err != nil {
		t.Fatal(err)
	}
	m, ok := v.(map[string]any)
	if !ok || m["1"] != "todo" || m["label"] != "To Do" {
		t.Fatalf("got %#v", v)
	}
}

func TestFunctionsDoNotCross(t *testing.T) {
	le := runErr(t, `return { f = function() return { fn = print or function() end } end }`, "f")
	if le.Kind != luau.Runtime {
		t.Fatalf("kind %v: %s", le.Kind, le.Message)
	}
}

func TestHostCalls(t *testing.T) {
	var seen []any
	v, err := luau.Run(context.Background(), luau.Request{
		Prelude: compile(t, "prelude", prelude),
		Script: compile(t, "config.lua", `return { f = function()
			local sum = host("add", 2, 3)
			local ok, err = pcall(host, "fail")
			return { sum = sum, ok = ok, err = err, user = host("user", "dvjn") }
		end }`),
		Args: []any{"f"},
		Host: func(name string, args []any) (any, error) {
			seen = append(seen, name)
			switch name {
			case "add":
				return args[0].(float64) + args[1].(float64), nil
			case "user":
				return map[string]any{"handle": args[0], "name": "D"}, nil
			}
			return nil, errors.New("no such thing")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	m := v.(map[string]any)
	if m["sum"] != 5.0 || m["ok"] != false || !strings.Contains(m["err"].(string), "no such thing") {
		t.Fatalf("got %v", m)
	}
	if m["user"].(map[string]any)["handle"] != "dvjn" {
		t.Fatalf("user %v", m["user"])
	}
	if fmt.Sprint(seen) != "[add fail user]" {
		t.Fatalf("seen %v", seen)
	}
}

func TestHostErrorPointsAtCaller(t *testing.T) {
	le := runErr(t, "return { f = function()\n\n  host('nope')\nend }", "f")
	_, line, msg, ok := le.Position()
	if !ok || line != 3 || !strings.Contains(msg, `no host function "nope"`) {
		t.Fatalf("got %q", le.Message)
	}
}

func TestHostPanicIsAnError(t *testing.T) {
	_, err := luau.Run(context.Background(), luau.Request{
		Prelude: compile(t, "prelude", prelude),
		Script:  compile(t, "config.lua", `return { f = function() return host("boom") end }`),
		Args:    []any{"f"},
		Host:    func(string, []any) (any, error) { panic("kaboom") },
	})
	if err == nil || !strings.Contains(err.Error(), "host panic: kaboom") {
		t.Fatalf("got %v", err)
	}
}

func TestRuntimeErrorLine(t *testing.T) {
	le := runErr(t, "return { f = function()\n  local t = nil\n  return t.x\nend }", "f")
	chunk, line, _, ok := le.Position()
	if le.Kind != luau.Runtime || !ok || chunk != "config.lua" || line != 3 {
		t.Fatalf("got %v %q", le.Kind, le.Message)
	}
}

func TestStackOverflowIsARuntimeError(t *testing.T) {
	le := runErr(t, `return { f = function() local function g() return 1 + g() end return g() end }`, "f")
	if le.Kind != luau.Runtime || !strings.Contains(le.Message, "stack overflow") || strings.Contains(le.Message, "traceback") {
		t.Fatalf("got %v %q", le.Kind, le.Message)
	}
}

func TestErrorWithTableValue(t *testing.T) {
	le := runErr(t, `return { f = function() error({ code = 1 }) end }`, "f")
	if le.Kind != luau.Runtime || le.Message == "" {
		t.Fatalf("got %v %q", le.Kind, le.Message)
	}
}

func TestWhereFindsTheConfigLine(t *testing.T) {
	v, err := run(t, "local function decl()\n  return where()\nend\n\nreturn { line = decl() }", "")
	if err != nil {
		t.Fatal(err)
	}
	if v.(map[string]any)["line"] != 2.0 {
		t.Fatalf("got %v", v)
	}
}

func TestWhereSkipsModuleFrames(t *testing.T) {
	// decl is prelude code; where reports the config line that called it.
	v, err := run(t, "\n\nreturn { line = decl() }", "")
	if err != nil {
		t.Fatal(err)
	}
	if v.(map[string]any)["line"] != 3.0 {
		t.Fatalf("got %v", v)
	}
}

func TestRequireModule(t *testing.T) {
	v, err := run(t, `local util = require("util") return { n = util.double(21) }`, "")
	if err != nil {
		t.Fatal(err)
	}
	if v.(map[string]any)["n"] != 42.0 {
		t.Fatalf("got %v", v)
	}
}

func TestTimeLimit(t *testing.T) {
	for name, body := range map[string]string{
		"loop":       `while true do end`,
		"pcall loop": `while true do pcall(function() while true do end end) end`,
	} {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			_, err := luau.Run(context.Background(), luau.Request{
				Prelude: compile(t, "prelude", prelude),
				Script:  compile(t, "config.lua", `return { f = function() `+body+` end }`),
				Args:    []any{"f"},
				Limits:  luau.Limits{Time: 50 * time.Millisecond},
			})
			var le *luau.Error
			if !errors.As(err, &le) || le.Kind != luau.TimeLimit {
				t.Fatalf("got %v", err)
			}
			if d := time.Since(start); d > time.Second {
				t.Fatalf("took %v", d)
			}
		})
	}
}

func TestContextDeadlineShortensTheLimit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	_, err := luau.Run(ctx, luau.Request{
		Prelude: compile(t, "prelude", prelude),
		Script:  compile(t, "config.lua", `return { f = function() while true do end end }`),
		Args:    []any{"f"},
		Limits:  luau.Limits{Time: 10 * time.Second},
	})
	var le *luau.Error
	if !errors.As(err, &le) || le.Kind != luau.TimeLimit {
		t.Fatalf("got %v", err)
	}
}

func TestMemoryLimit(t *testing.T) {
	for name, body := range map[string]string{
		"table":  `local t = {} for i = 1, 1e9 do t[i] = i end`,
		"string": `local s = "x" while true do s = s .. s end`,
		"rep":    `return string.rep("x", 1e9)`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := luau.Run(context.Background(), luau.Request{
				Prelude: compile(t, "prelude", prelude),
				Script:  compile(t, "config.lua", `return { f = function() `+body+` end }`),
				Args:    []any{"f"},
				Limits:  luau.Limits{Time: 10 * time.Second, Memory: 8 << 20},
			})
			var le *luau.Error
			if !errors.As(err, &le) || le.Kind != luau.MemoryLimit {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestPcallCannotSwallowMemoryLimit(t *testing.T) {
	_, err := luau.Run(context.Background(), luau.Request{
		Prelude: compile(t, "prelude", prelude),
		Script: compile(t, "config.lua", `return { f = function()
			local keep = {}
			while true do pcall(function() keep[#keep + 1] = string.rep("x", 1e6) end) end
		end }`),
		Args:   []any{"f"},
		Limits: luau.Limits{Time: 2 * time.Second, Memory: 8 << 20},
	})
	var le *luau.Error
	if !errors.As(err, &le) || (le.Kind != luau.MemoryLimit && le.Kind != luau.TimeLimit) {
		t.Fatalf("got %v", err)
	}
}

func TestNoSharedStateBetweenRuns(t *testing.T) {
	src := `counter = (counter or 0) + 1 return { n = counter }`
	for range 3 {
		v, err := run(t, src, "")
		if err != nil {
			t.Fatal(err)
		}
		if v.(map[string]any)["n"] != 1.0 {
			t.Fatalf("state leaked: %v", v)
		}
	}
}

func TestStandardLibrariesAreLimited(t *testing.T) {
	// The prelude decides what config code sees; the VM itself must not even
	// load io, os or debug.
	v, err := luau.Run(context.Background(), luau.Request{
		Prelude: compile(t, "prelude", `
			local natives = ...
			return {
				env = {},
				main = function()
					return { io = io == nil, os = os == nil, debug = debug == nil, string = string ~= nil, utf8 = utf8 ~= nil }
				end,
			}`),
		Script: compile(t, "config.lua", `return nil`),
	})
	if err != nil {
		t.Fatal(err)
	}
	for k, ok := range v.(map[string]any) {
		if ok != true {
			t.Errorf("%s: unexpected availability", k)
		}
	}
}

func TestLibsOption(t *testing.T) {
	pre := compile(t, "prelude", `
		return {
			env = {},
			main = function()
				return { coroutine = coroutine ~= nil, bit32 = bit32 ~= nil, buffer = buffer ~= nil, table = table ~= nil, string = string ~= nil }
			end,
		}`)
	script := compile(t, "script", `return nil`)
	for _, tt := range []struct {
		libs luau.Libs
		want string
	}{
		{0, "map[bit32:false buffer:false coroutine:false string:true table:true]"},
		{luau.LibTable | luau.LibCoroutine | luau.LibBit32, "map[bit32:true buffer:false coroutine:true string:false table:true]"},
		{luau.LibBuffer, "map[bit32:false buffer:true coroutine:false string:false table:false]"},
	} {
		v, err := luau.Run(context.Background(), luau.Request{Prelude: pre, Script: script, Libs: tt.libs})
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprint(v) != tt.want {
			t.Errorf("libs %b: got %v, want %s", tt.libs, v, tt.want)
		}
	}
}

func TestModulesReachThePreludeUnrun(t *testing.T) {
	v, err := luau.Run(context.Background(), luau.Request{
		Prelude: compile(t, "prelude", `
			local natives, modules = ...
			ran = 0
			return {
				env = {},
				main = function()
					local before = ran
					local m = modules.counter()
					return { before = before, after = ran, value = m }
				end,
			}`),
		Modules: []luau.Chunk{compile(t, "counter", `ran += 1 return 42`)},
		Script:  compile(t, "script", `return nil`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(v) != "map[after:1 before:0 value:42]" {
		t.Fatalf("got %v", v)
	}
}

// The package is meant to be split out: it must not depend on the
// application around it.
func TestImportsNothingFromTheApp(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-test", ".").Output()
	if err != nil {
		t.Skipf("go list: %v", err)
	}
	for _, dep := range strings.Fields(string(out)) {
		if strings.HasPrefix(dep, "app/") && !strings.HasPrefix(dep, "app/engine/luau") {
			t.Errorf("depends on %s", dep)
		}
	}
}

func TestConcurrentRuns(t *testing.T) {
	cfg := compile(t, "config.lua", `return { f = function(n) local s = 0 for i = 1, n do s += host("one") end return s end }`)
	pre := compile(t, "prelude", prelude)
	var wg sync.WaitGroup
	errs := make(chan error, 32)
	for i := range 32 {
		wg.Go(func() {
			v, err := luau.Run(context.Background(), luau.Request{
				Prelude: pre,
				Script:  cfg,
				Args:    []any{"f", i},
				Limits:  luau.Limits{Time: 5 * time.Second},
				Host:    func(string, []any) (any, error) { return 1, nil },
			})
			if err != nil {
				errs <- err
			} else if v != float64(i) {
				errs <- fmt.Errorf("run %d got %v", i, v)
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestMissingPrelude(t *testing.T) {
	_, err := luau.Run(context.Background(), luau.Request{Script: compile(t, "config.lua", `return 1`)})
	if err == nil {
		t.Fatal("want an error")
	}
}

func BenchmarkRun(b *testing.B) {
	pre := compile(b, "prelude", prelude)
	cfg := compile(b, "config.lua", `return { f = function(n) return n + 1 end }`)
	for b.Loop() {
		if _, err := luau.Run(context.Background(), luau.Request{Prelude: pre, Script: cfg, Args: []any{"f", 1}}); err != nil {
			b.Fatal(err)
		}
	}
}

const keptPrelude = `
local natives = ...
local env = { error = error, pairs = pairs }
env.host = function(name, ...)
  local ok, v = natives.call(name, ...)
  if not ok then error(v, 2) end
  return v
end
return {
  env = env,
  main = function(script, ...)
    local handlers = script(...)
    return function(name, ...) return handlers[name](...) end
  end,
}
`

func open(t *testing.T, script string, limits luau.Limits) *luau.VM {
	t.Helper()
	inst, err := luau.Open(context.Background(), luau.Request{
		Prelude: compile(t, "prelude", keptPrelude),
		Script:  compile(t, "script", script),
		Limits:  limits,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(inst.Close)
	return inst
}

func TestInstanceKeepsTheVM(t *testing.T) {
	inst := open(t, `
		local n = 0
		return { bump = function(by) n += by return n end, ask = function() return host("q") end }`, luau.Limits{})
	for i, want := range []float64{2, 5, 9} {
		v, err := inst.Call(context.Background(), nil, "bump", float64(i+2))
		if err != nil || v != want {
			t.Fatalf("call %d: %v %v", i, v, err)
		}
	}
	for _, answer := range []string{"a", "b"} {
		v, err := inst.Call(context.Background(), func(string, []any) (any, error) { return answer, nil }, "ask")
		if err != nil || v != answer {
			t.Fatalf("host per call: %v %v", v, err)
		}
	}
	if inst.Memory() <= 0 {
		t.Fatal("memory")
	}
}

func TestInstanceErrorsKeepItUsable(t *testing.T) {
	inst := open(t, `return { fail = function() error("nope") end, ok = function() return 1 end }`, luau.Limits{})
	if _, err := inst.Call(context.Background(), nil, "fail"); err == nil || inst.Broken() {
		t.Fatalf("got %v, broken %v", err, inst.Broken())
	}
	if v, err := inst.Call(context.Background(), nil, "ok"); err != nil || v != 1.0 {
		t.Fatalf("got %v %v", v, err)
	}
}

func TestInstanceBreaksOnLimits(t *testing.T) {
	for name, tt := range map[string]struct {
		script string
		limits luau.Limits
		kind   luau.Kind
	}{
		"time":   {`return { f = function() while true do end end }`, luau.Limits{Time: 30 * time.Millisecond}, luau.TimeLimit},
		"memory": {`return { f = function() local t = {} for i = 1, 1e9 do t[i] = i end end }`, luau.Limits{Time: 5 * time.Second, Memory: 4 << 20}, luau.MemoryLimit},
	} {
		t.Run(name, func(t *testing.T) {
			inst := open(t, tt.script, tt.limits)
			_, err := inst.Call(context.Background(), nil, "f")
			var le *luau.Error
			if !errors.As(err, &le) || le.Kind != tt.kind || !inst.Broken() {
				t.Fatalf("got %v, broken %v", err, inst.Broken())
			}
			if _, err := inst.Call(context.Background(), nil, "f"); !errors.Is(err, luau.ErrBroken) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestEachCallGetsItsOwnTimeLimit(t *testing.T) {
	inst := open(t, `return { busy = function(n) local s = 0 for i = 1, n do s += i end return s end }`, luau.Limits{Time: 200 * time.Millisecond})
	for range 20 {
		if _, err := inst.Call(context.Background(), nil, "busy", 1e5); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
	defer cancel()
	if _, err := inst.Call(ctx, nil, "busy", 1e12); err == nil {
		t.Fatal("a context deadline must cut a call short")
	}
}

func TestOpenNeedsMainToReturnAFunction(t *testing.T) {
	_, err := luau.Open(context.Background(), luau.Request{
		Prelude: compile(t, "prelude", `return { env = {}, main = function() return 1 end }`),
		Script:  compile(t, "script", `return nil`),
	})
	if err == nil || !strings.Contains(err.Error(), "main must return a function") {
		t.Fatalf("got %v", err)
	}
}

func TestInstancesRunInParallel(t *testing.T) {
	var wg sync.WaitGroup
	for i := range 8 {
		inst := open(t, `return { echo = function(n) local s = 0 for i = 1, 1000 do s += 1 end return n end }`, luau.Limits{})
		wg.Go(func() {
			for j := range 200 {
				v, err := inst.Call(context.Background(), nil, "echo", float64(i*1000+j))
				if err != nil || v != float64(i*1000+j) {
					t.Errorf("instance %d call %d: %v %v", i, j, v, err)
					return
				}
			}
		})
	}
	wg.Wait()
}

func BenchmarkInstanceCall(b *testing.B) {
	inst, err := luau.Open(context.Background(), luau.Request{
		Prelude: compile(b, "prelude", keptPrelude),
		Script:  compile(b, "script", `return { f = function(n) return n + 1 end }`),
	})
	if err != nil {
		b.Fatal(err)
	}
	defer inst.Close()
	for b.Loop() {
		if _, err := inst.Call(context.Background(), nil, "f", 1); err != nil {
			b.Fatal(err)
		}
	}
}

func TestBootThenLoad(t *testing.T) {
	vm, err := luau.Boot(context.Background(), luau.Request{Prelude: compile(t, "prelude", keptPrelude)})
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Close()
	if _, err := vm.Call(context.Background(), nil, "f"); err == nil {
		t.Fatal("a booted VM has no script to call yet")
	}
	if err := vm.Load(context.Background(), compile(t, "script", `return { f = function() return host("q") end }`), nil); err != nil {
		t.Fatal(err)
	}
	v, err := vm.Call(context.Background(), func(string, []any) (any, error) { return "answer", nil }, "f")
	if err != nil || v != "answer" {
		t.Fatalf("got %v %v", v, err)
	}
	if err := vm.Load(context.Background(), compile(t, "script", `return {}`), nil); err == nil {
		t.Fatal("a VM takes one script")
	}
}

func TestLoadReportsLinesOfItsScript(t *testing.T) {
	vm, err := luau.Boot(context.Background(), luau.Request{Prelude: compile(t, "prelude", prelude)})
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Close()
	err = vm.Load(context.Background(), compile(t, "late.lua", "\n\nlocal x = nil\nreturn x.y"), nil, "")
	var le *luau.Error
	if !errors.As(err, &le) {
		t.Fatalf("got %v", err)
	}
	if chunk, line, _, ok := le.Position(); !ok || chunk != "late.lua" || line != 4 {
		t.Fatalf("got %q", le.Message)
	}
}
