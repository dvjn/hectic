package engine_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"

	"app/engine"
)

// header is the import block every test config starts with.
const header = `local h = require("hectic")
local f = require("hectic.fields")
local q = require("hectic.query")
local time = require("hectic.time")
local tasks = require("hectic.tasks")
local cycles = require("hectic.cycles")
local users = require("hectic.users")
`

const defaultTypes = `types = { task = { label = "Task" } },`

const defaultWorkflows = `workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = { { "todo", label = "To Do" }, { "doing", label = "Doing" }, { "done", label = "Done" } },
      transitions = { { from = "*", to = "*" } },
    },
  },`

// config builds a project with the default types and workflow plus body.
func config(body string) string {
	return configWith(defaultTypes, defaultWorkflows, body)
}

func configWith(types, workflows, body string) string {
	return header + `
return h.project {
  key = "APP",
  name = "App",
  ` + types + `
  ` + workflows + `
` + body + `
}
`
}

// fixedNow is the clock every test config loads and runs with.
var fixedNow = time.Date(2026, 12, 3, 14, 30, 0, 0, time.UTC)

// clock answers q.now() and q.today() with fixedNow; engine.Clock needs an
// application context, which these tests don't build.
func clock() engine.Backend {
	return func(name string, _ []any) (any, error) {
		switch name {
		case "now":
			return float64(fixedNow.UnixNano()) / 1e9, nil
		case "today":
			return date.Of(fixedNow).String(), nil
		}
		return nil, fmt.Errorf("%s is not available here", name)
	}
}

func load(t *testing.T, src string) *engine.ProjectConfig {
	t.Helper()
	cfg, err := engine.Load(context.Background(), src, clock())
	if err != nil {
		t.Fatalf("load:\n%v\n\nconfig:\n%s", err, numbered(src))
	}
	return cfg
}

func loadProblems(t *testing.T, src string) []engine.Problem {
	t.Helper()
	_, err := engine.Load(context.Background(), src, clock())
	var ce *engine.Error
	if !errors.As(err, &ce) {
		t.Fatalf("want *engine.Error, got %v\n\nconfig:\n%s", err, numbered(src))
	}
	return ce.Problems
}

// lineOf is the 1-based line of the first line containing marker.
func lineOf(t *testing.T, src, marker string) int {
	t.Helper()
	for i, l := range strings.Split(src, "\n") {
		if strings.Contains(l, marker) {
			return i + 1
		}
	}
	t.Fatalf("marker %q not in config", marker)
	return 0
}

func numbered(src string) string {
	var b strings.Builder
	for i, l := range strings.Split(src, "\n") {
		fmt.Fprintf(&b, "%3d  %s\n", i+1, l)
	}
	return b.String()
}

// want is a problem a config should have: at the line of marker (any line
// when marker is empty), at path, with a message containing msg.
type want struct {
	marker string
	path   string
	msg    string
}

func expectProblems(t *testing.T, src string, wants ...want) {
	t.Helper()
	problems := loadProblems(t, src)
	for _, w := range wants {
		line := 0
		if w.marker != "" {
			line = lineOf(t, src, w.marker)
		}
		found := false
		for _, p := range problems {
			if p.Path == w.path && strings.Contains(p.Message, w.msg) && (w.marker == "" || p.Line == line) {
				found = true
				break
			}
		}
		if !found {
			var got []string
			for _, p := range problems {
				got = append(got, p.String())
			}
			t.Errorf("missing problem %q at line %d, path %q\ngot:\n  %s\n\nconfig:\n%s", w.msg, line, w.path, strings.Join(got, "\n  "), numbered(src))
		}
	}
}

// probe loads a config whose computed field "probe" runs body, calls it and
// returns what it returned.
func probe(t *testing.T, body string, host engine.Backend) ([]any, error) {
	t.Helper()
	cfg := load(t, config(`
  fields = {
    probe = f.computed {
      label = "Probe",
      value = function(...)
`+body+`
      end,
    },
  },`))
	if host == nil {
		host = clock()
	}
	return cfg.Call(context.Background(), host, cfg.Project.Field("probe").Value)
}

func mustProbe(t *testing.T, body string, host engine.Backend) []any {
	t.Helper()
	res, err := probe(t, body, host)
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	return res
}

// fakeHost answers the clock and records data calls, replying from replies.
type fakeHost struct {
	calls   []hostCall
	replies map[string]any
}

type hostCall struct {
	name string
	args []any
}

func (f *fakeHost) host() engine.Backend {
	c := clock()
	return func(name string, args []any) (any, error) {
		if name == "now" || name == "today" {
			return c(name, args)
		}
		f.calls = append(f.calls, hostCall{name, args})
		if r, ok := f.replies[name]; ok {
			if err, ok := r.(error); ok {
				return nil, err
			}
			return r, nil
		}
		return nil, fmt.Errorf("unexpected host call %s", name)
	}
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
