package engine_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"app/engine"
	"app/engine/luau"
)

func TestWorkerCallsMatchFreshCalls(t *testing.T) {
	src := mustRead(t, "../examples/kanban.lua")
	cfg := load(t, src)
	worker, err := cfg.NewWorker(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer worker.Close()
	host := func(name string, args []any) (any, error) {
		if name == "work_items.count" {
			return 2.0, nil
		}
		return clock()(name, args)
	}
	guard := cfg.Project.Workflow("default").Transition("approve").Guard
	for range 3 {
		fresh, err := cfg.Call(context.Background(), host, guard, engine.WorkItem{ID: 1, Key: "SHOP-1"})
		if err != nil {
			t.Fatal(err)
		}
		kept, err := worker.Call(context.Background(), host, guard, engine.WorkItem{ID: 1, Key: "SHOP-1"})
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprint(fresh) != fmt.Sprint(kept) || fmt.Sprint(kept) != "[false 2 open child work items]" {
			t.Fatalf("fresh %v, worker %v", fresh, kept)
		}
	}
}

func TestWorkerUsesEachCallsHost(t *testing.T) {
	cfg := load(t, config(`  fields = { n = f.computed { label = "N", value = function() return work_items.count {} end } },`))
	worker, err := cfg.NewWorker(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer worker.Close()
	for i := range 3 {
		host := func(string, []any) (any, error) { return float64(i), nil }
		res, err := worker.Call(context.Background(), host, cfg.Project.Field("n").Value)
		if err != nil || res[0] != float64(i) {
			t.Fatalf("call %d: %v %v", i, res, err)
		}
	}
}

// What a kept VM shares between calls: tables the config keeps in locals.
// Functions can't set globals, but a local table stays as the last call
// left it. Configs mustn't rely on that either way.
func TestWorkerKeepsLocalState(t *testing.T) {
	cfg := load(t, header+`
local seen = {}
return h.project {
  key = "APP", name = "App",
  `+defaultTypes+`
  `+defaultWorkflows+`
  fields = { n = f.computed { label = "N", value = function() table.insert(seen, 1) return #seen end } },
}
`)
	ref := cfg.Project.Field("n").Value
	worker, err := cfg.NewWorker(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer worker.Close()
	var got []any
	for range 3 {
		res, err := worker.Call(context.Background(), clock(), ref)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, res[0])
	}
	if fmt.Sprint(got) != "[1 2 3]" {
		t.Fatalf("got %v", got)
	}
}

func TestWorkerErrorsLeaveItUsable(t *testing.T) {
	src := guardConfig(`        if change.boom then error("boom") end
        return true`)
	cfg := load(t, src)
	guard := cfg.Project.Workflow("default").Transitions[0].Guard
	worker, err := cfg.NewWorker(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer worker.Close()
	_, err = worker.Call(context.Background(), clock(), guard, nil, map[string]any{"boom": true})
	var re *engine.RunError
	if !errors.As(err, &re) || re.Line != lineOf(t, src, `error("boom")`) || worker.Broken() {
		t.Fatalf("got %v, broken %v", err, worker.Broken())
	}
	res, err := worker.Call(context.Background(), clock(), guard, nil, map[string]any{})
	if err != nil || fmt.Sprint(res) != "[true]" {
		t.Fatalf("after an error: %v %v", res, err)
	}
}

func TestWorkerBreaksOnALimit(t *testing.T) {
	cfg := load(t, guardConfig(`        while change.spin do end
        return true`))
	guard := cfg.Project.Workflow("default").Transitions[0].Guard
	worker, err := cfg.NewWorker(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer worker.Close()
	_, err = worker.Call(context.Background(), clock(), guard, nil, map[string]any{"spin": true})
	var re *engine.RunError
	if !errors.As(err, &re) || re.Kind != luau.TimeLimit || !worker.Broken() {
		t.Fatalf("got %v, broken %v", err, worker.Broken())
	}
	if _, err := worker.Call(context.Background(), clock(), guard, nil, map[string]any{}); !errors.Is(err, luau.ErrBroken) {
		t.Fatalf("a broken VM must refuse calls: %v", err)
	}
}

func TestWorkerCloseTwice(t *testing.T) {
	cfg := load(t, config(""))
	worker, err := cfg.NewWorker(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if worker.Memory() <= 0 {
		t.Fatalf("memory %d", worker.Memory())
	}
	worker.Close()
	worker.Close()
	if _, err := worker.Call(context.Background(), clock(), "automations[1].fn"); !errors.Is(err, luau.ErrBroken) {
		t.Fatalf("got %v", err)
	}
}

func TestWorkerChecksQueries(t *testing.T) {
	cfg := load(t, guardConfig(`        return work_items.count { colour = "red" }`))
	worker, err := cfg.NewWorker(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer worker.Close()
	_, err = worker.Call(context.Background(), (&fakeHost{}).host(), cfg.Project.Workflow("default").Transitions[0].Guard)
	if err == nil || !strings.Contains(err.Error(), "work_items.count: colour: unknown key") {
		t.Fatalf("got %v", err)
	}
}
