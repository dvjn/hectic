package engine_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"app/engine"
)

func TestEngineKeepsOnePoolPerProject(t *testing.T) {
	e := engine.New(engine.Settings{MaxWorkers: 4, Workers: engine.WorkersOptions{Max: 2}})
	defer e.Close()
	cfg, err := e.Load(context.Background(), config(`  fields = { n = f.computed { label = "N", value = function() return 1 end } },`), clock())
	if err != nil {
		t.Fatal(err)
	}
	a, b := e.Workers("APP", cfg), e.Workers("APP", cfg)
	if a != b {
		t.Fatal("the same config must get the same ws")
	}
	other := e.Workers("OPS", cfg)
	if other == a {
		t.Fatal("each project gets its own ws")
	}
	for _, p := range []*engine.Workers{a, other} {
		if _, err := p.Call(context.Background(), clock(), cfg.Project.Field("n").Value); err != nil {
			t.Fatal(err)
		}
	}
	if e.Capacity().Used() != 2 {
		t.Fatalf("used %d", e.Capacity().Used())
	}
}

func TestEngineReplacesAPoolWhenTheConfigChanges(t *testing.T) {
	e := engine.New(engine.Settings{MaxWorkers: 4})
	defer e.Close()
	src := config(`  fields = { n = f.computed { label = "N", value = function() return 1 end } },`)
	v1, _ := e.Load(context.Background(), src, clock())
	old := e.Workers("APP", v1)
	if _, err := old.Call(context.Background(), clock(), v1.Project.Field("n").Value); err != nil {
		t.Fatal(err)
	}

	v2, _ := e.Load(context.Background(), src, clock())
	fresh := e.Workers("APP", v2)
	if fresh == old {
		t.Fatal("a new config must get a new ws")
	}
	if _, err := old.Call(context.Background(), clock(), v1.Project.Field("n").Value); err != engine.ErrWorkersClosed {
		t.Fatalf("the old ws must close: %v", err)
	}
	if e.Capacity().Used() != 0 {
		t.Fatalf("the old ws's VMs must return to the capacity: %d", e.Capacity().Used())
	}
}

func TestEngineForgetAndClose(t *testing.T) {
	e := engine.New(engine.Settings{MaxWorkers: 4})
	cfg, _ := e.Load(context.Background(), config(`  fields = { n = f.computed { label = "N", value = function() return 1 end } },`), clock())
	for _, key := range []string{"A", "B", "C"} {
		if _, err := e.Workers(key, cfg).Call(context.Background(), clock(), cfg.Project.Field("n").Value); err != nil {
			t.Fatal(err)
		}
	}
	e.Forget("A")
	if e.Capacity().Used() != 2 {
		t.Fatalf("used %d after Forget", e.Capacity().Used())
	}
	e.Close()
	if e.Capacity().Used() != 0 {
		t.Fatalf("used %d after Close", e.Capacity().Used())
	}
}

func TestEngineLimitsApplyToItsConfigs(t *testing.T) {
	e := engine.New(engine.Settings{MaxWorkers: 1, Limits: engine.Limits{Load: time.Second, Call: 20 * time.Millisecond, Memory: 32 << 20}})
	defer e.Close()
	cfg, err := e.Load(context.Background(), config(`  fields = { spin = f.computed { label = "S", value = function() while true do end end } },`), clock())
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := cfg.Call(context.Background(), clock(), cfg.Project.Field("spin").Value); err == nil {
		t.Fatal("want a time limit")
	}
	if d := time.Since(start); d > 200*time.Millisecond {
		t.Fatalf("the engine's 20ms limit wasn't used: took %v", d)
	}
}

func TestStandbyWorkersAreKeptReady(t *testing.T) {
	e := engine.New(engine.Settings{MaxWorkers: 4, Standby: 2})
	defer e.Close()
	eventually(t, "two standby workers", func() bool { return e.Capacity().Standby() == 2 })
	if e.Capacity().Used() != 2 {
		t.Fatalf("standby workers hold capacity: used %d", e.Capacity().Used())
	}

	cfg, n := workersConfig(t)
	if _, err := e.Workers("APP", cfg).Call(context.Background(), answers(1), n); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the standby to be refilled", func() bool { return e.Capacity().Standby() == 2 })
	if e.Capacity().Used() != 3 {
		t.Fatalf("used %d, want 2 standby and 1 worker", e.Capacity().Used())
	}
}

func TestStandbyWorkersGoFirstWhenCapacityRunsOut(t *testing.T) {
	e := engine.New(engine.Settings{MaxWorkers: 2, Standby: 2})
	defer e.Close()
	eventually(t, "two standby workers", func() bool { return e.Capacity().Standby() == 2 })
	cfg, n := workersConfig(t)
	for _, key := range []string{"A", "B", "C"} {
		if _, err := e.Workers(key, cfg).Call(context.Background(), answers(1), n); err != nil {
			t.Fatalf("%s: %v", key, err)
		}
	}
	if e.Capacity().Used() > 2 {
		t.Fatalf("capacity exceeded: %d", e.Capacity().Used())
	}
	if e.Capacity().Standby() != 0 {
		t.Fatalf("project workers come before standby ones: %d standby", e.Capacity().Standby())
	}
}

func TestStandbyWorkersReportConfigErrorsWithLines(t *testing.T) {
	e := engine.New(engine.Settings{MaxWorkers: 2, Standby: 1})
	defer e.Close()
	eventually(t, "a standby worker", func() bool { return e.Capacity().Standby() == 1 })
	src := guardConfig(`        error("nope")`)
	cfg, err := e.Load(context.Background(), src, clock())
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.Workers("APP", cfg).Call(context.Background(), clock(), cfg.Project.Workflow("default").Transitions[0].Guard)
	var re *engine.RunError
	if !errors.As(err, &re) || re.Line != lineOf(t, src, `error("nope")`) {
		t.Fatalf("got %v", err)
	}
}

func TestClosingTheEngineReturnsAllCapacity(t *testing.T) {
	e := engine.New(engine.Settings{MaxWorkers: 4, Standby: 2})
	eventually(t, "standby workers", func() bool { return e.Capacity().Standby() == 2 })
	cfg, n := workersConfig(t)
	if _, err := e.Workers("APP", cfg).Call(context.Background(), answers(1), n); err != nil {
		t.Fatal(err)
	}
	e.Close()
	eventually(t, "capacity to return", func() bool { return e.Capacity().Used() == 0 })
}

// BenchmarkColdStart is a project's first call: with standby workers the
// project only loads its config.
func BenchmarkColdStart(b *testing.B) {
	src := examples(b)["kanban"]
	for _, standby := range []int{0, 4} {
		b.Run(fmt.Sprintf("standby%d", standby), func(b *testing.B) {
			e := engine.New(engine.Settings{MaxWorkers: 16, Standby: standby})
			defer e.Close()
			cfg, err := e.Load(context.Background(), src, clock())
			if err != nil {
				b.Fatal(err)
			}
			guard := cfg.Project.Workflow("default").Transition("approve").Guard
			host := func(string, []any) (any, error) { return 0.0, nil }
			for b.Loop() {
				b.StopTimer()
				e.Forget("SHOP")
				for e.Capacity().Standby() < standby {
					time.Sleep(50 * time.Microsecond)
				}
				b.StartTimer()
				if _, err := e.Workers("SHOP", cfg).Call(context.Background(), host, guard, engine.WorkItem{ID: 1, Key: "X-1"}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func answers(v float64) engine.Backend {
	return func(string, []any) (any, error) { return v, nil }
}

func TestEngineKeepsAConfigPerVersion(t *testing.T) {
	e := engine.New(engine.Settings{MaxWorkers: 2})
	defer e.Close()
	reads := 0
	source := func(context.Context) (string, error) {
		reads++
		return config(""), nil
	}

	v1, err := e.Config(context.Background(), "APP", 1, source)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := e.Config(context.Background(), "APP", 1, source)
	if again != v1 || reads != 1 {
		t.Fatalf("version 1 must load once: %d reads", reads)
	}

	v2, _ := e.Config(context.Background(), "APP", 2, source)
	if v2 == v1 || reads != 2 {
		t.Fatal("a new version must load again")
	}
	if stale, _ := e.Config(context.Background(), "APP", 1, source); stale == v2 {
		t.Fatal("an older version must not replace the newer one")
	}
	if latest, _ := e.Config(context.Background(), "APP", 2, source); latest != v2 {
		t.Fatal("the newer version must stay")
	}

	e.Forget("APP")
	if fresh, _ := e.Config(context.Background(), "APP", 2, source); fresh == v2 {
		t.Fatal("a forgotten project must load again")
	}
}

func TestAStoredConfigLoadsWithoutWhatASaveRefuses(t *testing.T) {
	e := engine.New(engine.Settings{MaxWorkers: 1})
	defer e.Close()
	src := config(`  views = {
    list = h.view { label = "List", layout = "list", sort = { "tags", "-title" } },
    board = h.view { label = "Board", layout = "board", columns = { { label = "A", where = { status = "todo" }, drop = { tags = 1, parent = "APP-1" } } } },
  },`)
	if _, err := e.Load(context.Background(), src, clock()); err == nil {
		t.Fatal("a save must refuse a sort by tags")
	}

	cfg, err := e.Config(context.Background(), "APP", 1, func(context.Context) (string, error) { return src, nil })
	if err != nil {
		t.Fatal(err)
	}
	if sort := cfg.Project.View("list").Sort; fmt.Sprint(sort) != "[-title]" {
		t.Fatalf("sort %v", sort)
	}
	if drop := cfg.Project.View("board").Columns.Columns[0].Drop; fmt.Sprint(drop.Attrs) != "map[parent:APP-1]" {
		t.Fatalf("drop %+v", drop)
	}
}

func TestEngineConfigReportsProblems(t *testing.T) {
	e := engine.New(engine.Settings{MaxWorkers: 2})
	defer e.Close()
	_, err := e.Config(context.Background(), "APP", 1, func(context.Context) (string, error) { return "return 1", nil })
	var problems *engine.Error
	if !errors.As(err, &problems) {
		t.Fatalf("got %v", err)
	}
}
