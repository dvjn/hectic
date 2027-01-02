// Package engine loads a project's Lua configuration and runs the functions
// in it.
//
// The Lua side lives in lua/: prelude.luau builds the sandbox every run
// starts in, and the other files are the modules a config requires. A load
// or a ProjectConfig.Call runs in a fresh VM (see package luau); a Workers keeps VMs
// warm. The app reaches all of it through an Engine, its service.
package engine

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"go.laravel.com/date"

	"app/engine/luau"
)

//go:embed lua/*.luau
var luaFiles embed.FS

const ConfigName = "config.lua"

type lua struct {
	prelude luau.Chunk
	modules []luau.Chunk
}

var compiled = sync.OnceValues(func() (lua, error) {
	entries, err := luaFiles.ReadDir("lua")
	if err != nil {
		return lua{}, err
	}
	var l lua
	for _, e := range entries {
		src, err := luaFiles.ReadFile(path.Join("lua", e.Name()))
		if err != nil {
			return lua{}, err
		}
		c, err := luau.Compile(strings.TrimSuffix(e.Name(), ".luau"), string(src))
		if err != nil {
			return lua{}, fmt.Errorf("engine: compiling %s: %w", e.Name(), err)
		}
		if c.Name == "prelude" {
			l.prelude = c
		} else {
			l.modules = append(l.modules, c)
		}
	}
	return l, nil
})

func (l lua) request(script luau.Chunk, limits luau.Limits, host Backend, args ...any) luau.Request {
	var hostFunc luau.HostFunc
	if host != nil {
		hostFunc = host.wire()
	}
	return luau.Request{
		Prelude: l.prelude,
		Modules: l.modules,
		Script:  script,
		Args:    args,
		Limits:  limits,
		Host:    hostFunc,
	}
}

// Backend answers what Lua asks of the outside world: "now" and "today" while
// loading, and the data calls (work_items.find and so on) inside functions.
type Backend func(name string, args []any) (any, error)

// wire adapts a Backend to the luau package: arguments arrive as Go values
// (Date, Op, None and so on) and results go back in the form Lua decodes.
func (h Backend) wire() luau.HostFunc {
	return func(name string, args []any) (any, error) {
		for i := range args {
			v, err := fromWire(args[i])
			if err != nil {
				return nil, err
			}
			args[i] = v
		}
		res, err := h(name, args)
		if err != nil {
			return nil, err
		}
		return toWire(res), nil
	}
}

// Clock answers q.now() and q.today() from the application's clock, so
// tests can move it; it refuses every other host call. Hosts that serve
// data calls answer "now" and "today" through it.
func Clock(ctx context.Context) Backend {
	return func(name string, _ []any) (any, error) {
		switch name {
		case "now":
			return float64(date.Now(ctx).UnixNano()) / 1e9, nil
		case "today":
			return date.Today(ctx).String(), nil
		}
		return nil, fmt.Errorf("%s is not available here", name)
	}
}

type Limits struct {
	Load   time.Duration
	Call   time.Duration
	Memory int
}

func DefaultLimits() Limits {
	return Limits{Load: time.Second, Call: time.Second, Memory: 64 << 20}
}

func (l Limits) load() luau.Limits { return luau.Limits{Time: l.Load, Memory: l.Memory} }
func (l Limits) call() luau.Limits { return luau.Limits{Time: l.Call, Memory: l.Memory} }

type ProjectConfig struct {
	Project *Project
	chunk   luau.Chunk
	limits  Limits
}

// Load compiles and runs a config with DefaultLimits, then checks the
// project it returns. Problems with the config are an *Error listing each
// with its line. The app loads through Engine.Load instead.
func Load(ctx context.Context, src string, host Backend) (*ProjectConfig, error) {
	return load(ctx, src, host, DefaultLimits(), false)
}

func load(ctx context.Context, src string, host Backend, limits Limits, stored bool) (*ProjectConfig, error) {
	l, err := compiled()
	if err != nil {
		return nil, err
	}
	chunk, err := luau.Compile(ConfigName, src)
	if err != nil {
		return nil, configError(err)
	}
	if host == nil {
		host = Clock(ctx)
	}
	res, err := luau.Run(ctx, l.request(chunk, limits.load(), host, "load"))
	if err != nil {
		return nil, configError(err)
	}
	wire, err := fromWire(res)
	if err != nil {
		return nil, err
	}
	project, problems := decodeProject(wire, stored)
	if len(problems) > 0 {
		return nil, &Error{Problems: problems}
	}
	return &ProjectConfig{Project: project, chunk: chunk, limits: limits}, nil
}

// Call runs one of the config's functions with the given arguments in a
// fresh VM and returns everything it returned.
func (c *ProjectConfig) Call(ctx context.Context, host Backend, fn Handler, args ...any) ([]any, error) {
	if fn == "" {
		return nil, errors.New("engine: no function")
	}
	l, err := compiled()
	if err != nil {
		return nil, err
	}
	if host == nil {
		host = Clock(ctx)
	}
	wireArgs := append([]any{"call"}, callArgs(fn, args)...)
	res, err := luau.Run(ctx, l.request(c.chunk, c.limits.call(), c.checked(host), wireArgs...))
	if err != nil {
		return nil, runError(err)
	}
	out, err := fromWire(res)
	if err != nil {
		return nil, err
	}
	list, _ := out.([]any)
	return list, nil
}

// checked checks the queries functions pass to the data calls before the
// host sees them: the host gets a Query, and a bad query is an error at the
// line that made it.
func (c *ProjectConfig) checked(host Backend) Backend {
	return func(name string, args []any) (any, error) {
		var check func(any) (Query, error)
		switch name {
		case "work_items.find", "work_items.count":
			check = c.Project.WorkItemQuery
		}
		at := 0
		if check != nil && len(args) > at {
			q, err := check(args[at])
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			args[at] = q
		}
		if name == "work_items.find" && len(args) > 1 && args[1] != nil {
			o, err := c.Project.WorkItemFindOptions(args[1])
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			args[1] = o
		}
		return host(name, args)
	}
}

// callArgs is the function's path and its arguments as Lua decodes them. A
// nil argument is sent as a marker: a list with a hole would lose the rest.
func callArgs(fn Handler, args []any) []any {
	out := []any{string(fn)}
	for _, a := range args {
		if a == nil {
			out = append(out, map[string]any{"$nil": true})
			continue
		}
		out = append(out, toWire(a))
	}
	return out
}

// Worker is a project's config booted once in its own VM, so its handlers
// run without booting the config each time. It is not safe for concurrent use.
type Worker struct {
	cfg  *ProjectConfig
	inst *luau.VM
}

func (c *ProjectConfig) NewWorker(ctx context.Context) (*Worker, error) {
	l, err := compiled()
	if err != nil {
		return nil, err
	}
	inst, err := luau.Open(ctx, l.request(c.chunk, c.limits.load(), nil, "serve"))
	if err != nil {
		return nil, runError(err)
	}
	return &Worker{cfg: c, inst: inst}, nil
}

// workerFrom gives a standby VM this config.
func (c *ProjectConfig) workerFrom(ctx context.Context, vm *luau.VM) (*Worker, error) {
	if err := vm.Load(ctx, c.chunk, nil, "serve"); err != nil {
		vm.Close()
		return nil, runError(err)
	}
	return &Worker{cfg: c, inst: vm}, nil
}

// standbyVM boots a VM with the prelude and modules but no config.
func standbyVM(ctx context.Context, limits Limits) (*luau.VM, error) {
	l, err := compiled()
	if err != nil {
		return nil, err
	}
	return luau.Boot(ctx, l.request(luau.Chunk{}, limits.load(), nil))
}

func (w *Worker) Call(ctx context.Context, host Backend, fn Handler, args ...any) ([]any, error) {
	if host == nil {
		host = Clock(ctx)
	}
	wireArgs := callArgs(fn, args)
	ctx, cancel := context.WithTimeout(ctx, w.cfg.limits.Call)
	defer cancel()
	res, err := w.inst.Call(ctx, w.cfg.checked(host).wire(), wireArgs...)
	if err != nil {
		return nil, runError(err)
	}
	out, err := fromWire(res)
	if err != nil {
		return nil, err
	}
	list, _ := out.([]any)
	return list, nil
}

func (w *Worker) Broken() bool { return w.inst.Broken() }

func (w *Worker) Memory() int { return w.inst.Memory() }

func (w *Worker) Close() { w.inst.Close() }

// Problem is one thing wrong with a config. Line is 0 when unknown; Path is
// where in the project the problem is, such as "types.bug.workflow".
type Problem struct {
	Line    int
	Path    string
	Message string
}

func (p Problem) String() string {
	var b strings.Builder
	b.WriteString(ConfigName)
	if p.Line > 0 {
		fmt.Fprintf(&b, ":%d", p.Line)
	}
	b.WriteString(": ")
	if p.Path != "" {
		b.WriteString(p.Path)
		b.WriteString(": ")
	}
	b.WriteString(p.Message)
	return b.String()
}

type Error struct {
	Problems []Problem
}

func (e *Error) Error() string {
	lines := make([]string, len(e.Problems))
	for i, p := range e.Problems {
		lines[i] = p.String()
	}
	return strings.Join(lines, "\n")
}

// configError turns a failed compile or load into an *Error. Limits stay
// *luau.Error wrapped in it.
func configError(err error) error {
	var le *luau.Error
	if !errors.As(err, &le) {
		return err
	}
	p := Problem{Message: le.Message}
	if chunk, line, msg, ok := le.Position(); ok && chunk == ConfigName {
		p.Line, p.Message = line, msg
	} else if msg, ok := strings.CutPrefix(le.Message, ConfigName+": "); ok {
		p.Message = msg
	}
	if le.Kind == luau.TimeLimit || le.Kind == luau.MemoryLimit {
		p.Message = "loading the config: " + le.Kind.String()
	}
	return &Error{Problems: []Problem{p}}
}

// RunError is a function call that failed: an error raised in Lua, or a
// limit hit. Line is the config line when the error came from config code.
type RunError struct {
	Kind    luau.Kind
	Line    int
	Message string
}

func (e *RunError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("%s:%d: %s", ConfigName, e.Line, e.Message)
	}
	return e.Message
}

func runError(err error) error {
	var le *luau.Error
	if !errors.As(err, &le) {
		return err
	}
	re := &RunError{Kind: le.Kind, Message: le.Message}
	if chunk, line, msg, ok := le.Position(); ok && chunk == ConfigName {
		re.Line, re.Message = line, msg
	}
	return re
}

func sortProblems(ps []Problem) {
	slices.SortStableFunc(ps, func(a, b Problem) int {
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return strings.Compare(a.Path, b.Path)
	})
}
