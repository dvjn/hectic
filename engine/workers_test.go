package engine_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"app/engine"
	"app/engine/luau"
)

// workersConfig has one computed field, n, that returns what the host answers
// for work_items.count.
func workersConfig(t *testing.T) (*engine.ProjectConfig, engine.Handler) {
	t.Helper()
	cfg := load(t, config(`  fields = { n = f.computed { label = "N", value = function() return work_items.count {} end } },`))
	return cfg, cfg.Project.Field("n").Value
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestWorkersReusesAVM(t *testing.T) {
	cfg, n := workersConfig(t)
	ws := cfg.NewWorkers(engine.WorkersOptions{Max: 4})
	defer ws.Close()
	for i := range 5 {
		res, err := ws.Call(context.Background(), func(string, []any) (any, error) { return float64(i), nil }, n)
		if err != nil || res[0] != float64(i) {
			t.Fatalf("call %d: %v %v", i, res, err)
		}
	}
	if s := ws.Stats(); s.Open != 1 || s.Idle != 1 {
		t.Fatalf("sequential calls share one VM: %+v", s)
	}
}

func TestWorkersRunsUpToMaxAtOnce(t *testing.T) {
	cfg, n := workersConfig(t)
	ws := cfg.NewWorkers(engine.WorkersOptions{Max: 3})
	defer ws.Close()
	var running, peak atomic.Int32
	host := func(string, []any) (any, error) {
		now := running.Add(1)
		for {
			p := peak.Load()
			if now <= p || peak.CompareAndSwap(p, now) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		running.Add(-1)
		return 1.0, nil
	}
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			if _, err := ws.Call(context.Background(), host, n); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if p := peak.Load(); p != 3 {
		t.Fatalf("peak concurrency %d, want 3", p)
	}
	if s := ws.Stats(); s.Open != 3 || s.Busy != 0 || s.Wait != 0 {
		t.Fatalf("stats %+v", s)
	}
}

func TestWorkersWaitEndsWithTheContext(t *testing.T) {
	cfg, n := workersConfig(t)
	ws := cfg.NewWorkers(engine.WorkersOptions{Max: 1})
	defer ws.Close()
	hold := make(chan struct{})
	started := make(chan struct{})
	go ws.Call(context.Background(), func(string, []any) (any, error) {
		close(started)
		<-hold
		return 1.0, nil
	}, n)
	<-started

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := ws.Call(ctx, nil, n); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
	if s := ws.Stats(); s.Wait != 0 {
		t.Fatalf("a timed-out call must stop waiting: %+v", s)
	}
	close(hold)
	eventually(t, "the VM to come back", func() bool { return ws.Stats().Idle == 1 })
	if res, err := ws.Call(context.Background(), func(string, []any) (any, error) { return 7.0, nil }, n); err != nil || res[0] != 7.0 {
		t.Fatalf("after the wait: %v %v", res, err)
	}
}

func TestWorkersHandsAFreedVMToTheNextWaiter(t *testing.T) {
	cfg, n := workersConfig(t)
	ws := cfg.NewWorkers(engine.WorkersOptions{Max: 1})
	defer ws.Close()
	hold := make(chan struct{})
	started := make(chan struct{})
	go ws.Call(context.Background(), func(string, []any) (any, error) {
		close(started)
		<-hold
		return 1.0, nil
	}, n)
	<-started
	done := make(chan error)
	go func() {
		_, err := ws.Call(context.Background(), func(string, []any) (any, error) { return 2.0, nil }, n)
		done <- err
	}()
	eventually(t, "the second call to wait", func() bool { return ws.Stats().Wait == 1 })
	close(hold)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if s := ws.Stats(); s.Open != 1 {
		t.Fatalf("stats %+v", s)
	}
}

func TestWorkersWarmsMin(t *testing.T) {
	cfg, _ := workersConfig(t)
	ws := cfg.NewWorkers(engine.WorkersOptions{Min: 2, Max: 4})
	defer ws.Close()
	eventually(t, "Min VMs", func() bool { s := ws.Stats(); return s.Open == 2 && s.Idle == 2 })
}

func TestWorkersClosesIdleVMsDownToMin(t *testing.T) {
	cfg, n := workersConfig(t)
	ws := cfg.NewWorkers(engine.WorkersOptions{Min: 1, Max: 3, IdleTimeout: 40 * time.Millisecond})
	defer ws.Close()
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			ws.Call(context.Background(), func(string, []any) (any, error) {
				time.Sleep(20 * time.Millisecond)
				return 1.0, nil
			}, n)
		})
	}
	wg.Wait()
	if s := ws.Stats(); s.Open != 3 {
		t.Fatalf("stats %+v", s)
	}
	eventually(t, "idle VMs to close", func() bool { return ws.Stats().Open == 1 })
}

func TestWorkersReplacesABrokenVM(t *testing.T) {
	cfg := load(t, guardConfig(`        while change and change.spin do end
        return true`))
	guard := cfg.Project.Workflow("default").Transitions[0].Guard
	ws := cfg.NewWorkers(engine.WorkersOptions{Max: 1})
	defer ws.Close()
	_, err := ws.Call(context.Background(), clock(), guard, nil, map[string]any{"spin": true})
	var re *engine.RunError
	if !errors.As(err, &re) || re.Kind != luau.TimeLimit {
		t.Fatalf("got %v", err)
	}
	if s := ws.Stats(); s.Open != 0 {
		t.Fatalf("a broken VM must be closed: %+v", s)
	}
	res, err := ws.Call(context.Background(), clock(), guard, nil, map[string]any{})
	if err != nil || fmt.Sprint(res) != "[true]" {
		t.Fatalf("after a broken VM: %v %v", res, err)
	}
}

func TestWorkersClose(t *testing.T) {
	cfg, n := workersConfig(t)
	ws := cfg.NewWorkers(engine.WorkersOptions{Max: 1})
	hold := make(chan struct{})
	started := make(chan struct{})
	busy := make(chan error)
	go func() {
		_, err := ws.Call(context.Background(), func(string, []any) (any, error) {
			close(started)
			<-hold
			return 1.0, nil
		}, n)
		busy <- err
	}()
	<-started
	waiting := make(chan error)
	go func() {
		_, err := ws.Call(context.Background(), nil, n)
		waiting <- err
	}()
	eventually(t, "a waiter", func() bool { return ws.Stats().Wait == 1 })

	ws.Close()
	if err := <-waiting; !errors.Is(err, engine.ErrWorkersClosed) {
		t.Fatalf("waiter: %v", err)
	}
	close(hold)
	if err := <-busy; err != nil {
		t.Fatalf("a busy call finishes: %v", err)
	}
	if s := ws.Stats(); s.Open != 0 {
		t.Fatalf("the busy VM closes when released: %+v", s)
	}
	if _, err := ws.Call(context.Background(), nil, n); !errors.Is(err, engine.ErrWorkersClosed) {
		t.Fatalf("after close: %v", err)
	}
	ws.Close()
}

func TestWorkersCallsDontSeeEachOther(t *testing.T) {
	cfg := load(t, config(`  fields = { n = f.computed { label = "N", value = function(x)
    seen = x
    local n = work_items.count {}
    return seen, n
  end } },`))
	ref := cfg.Project.Field("n").Value
	ws := cfg.NewWorkers(engine.WorkersOptions{Max: 2})
	defer ws.Close()
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Go(func() {
			res, err := ws.Call(context.Background(), func(string, []any) (any, error) {
				time.Sleep(time.Millisecond)
				return float64(i), nil
			}, ref, float64(i))
			if err != nil || res[0] != float64(i) || res[1] != float64(i) {
				t.Errorf("call %d: %v %v", i, res, err)
			}
		})
	}
	wg.Wait()
}

func BenchmarkWorkersCall(b *testing.B) {
	cfg, err := engine.Load(context.Background(), examples(b)["kanban"], clock())
	if err != nil {
		b.Fatal(err)
	}
	guard := cfg.Project.Workflow("default").Transition("approve").Guard
	host := func(name string, args []any) (any, error) { return 0.0, nil }
	for _, size := range []int{1, 6} {
		b.Run(fmt.Sprintf("max%d", size), func(b *testing.B) {
			ws := cfg.NewWorkers(engine.WorkersOptions{Min: size, Max: size})
			defer ws.Close()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					if _, err := ws.Call(context.Background(), host, guard, engine.WorkItem{ID: 1, Key: "X-1"}); err != nil {
						b.Fatal(err)
					}
				}
			})
		})
	}
}

// held starts a call on ws that stays busy until the returned func is
// called.
func held(t *testing.T, ws *engine.Workers, n engine.Handler) func() {
	t.Helper()
	hold := make(chan struct{})
	started := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		ws.Call(context.Background(), func(string, []any) (any, error) {
			close(started)
			<-hold
			return 1.0, nil
		}, n)
	}()
	<-started
	return func() { close(hold); <-done }
}

func callOnce(t *testing.T, ctx context.Context, ws *engine.Workers, n engine.Handler) error {
	t.Helper()
	_, err := ws.Call(ctx, func(string, []any) (any, error) { return 1.0, nil }, n)
	return err
}

func TestCapacityCapsVMsAcrossPools(t *testing.T) {
	cfg, n := workersConfig(t)
	capacity := engine.NewCapacity(2)
	a := cfg.NewWorkers(engine.WorkersOptions{Max: 4, Capacity: capacity})
	b := cfg.NewWorkers(engine.WorkersOptions{Max: 4, Capacity: capacity})
	defer a.Close()
	defer b.Close()
	free1, free2 := held(t, a, n), held(t, a, n)
	if capacity.Used() != 2 {
		t.Fatalf("used %d", capacity.Used())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if err := callOnce(t, ctx, b, n); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("with every VM busy, a call waits: %v", err)
	}
	if s := b.Stats(); s.Open != 0 {
		t.Fatalf("b must not have opened a VM: %+v", s)
	}
	free1()
	free2()
}

func TestCapacityEvictsTheLeastRecentlyUsedIdleVM(t *testing.T) {
	cfg, n := workersConfig(t)
	capacity := engine.NewCapacity(2)
	a := cfg.NewWorkers(engine.WorkersOptions{Max: 2, Capacity: capacity})
	b := cfg.NewWorkers(engine.WorkersOptions{Max: 2, Capacity: capacity})
	c := cfg.NewWorkers(engine.WorkersOptions{Max: 2, Capacity: capacity})
	defer a.Close()
	defer b.Close()
	defer c.Close()
	if err := callOnce(t, context.Background(), a, n); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond)
	if err := callOnce(t, context.Background(), b, n); err != nil {
		t.Fatal(err)
	}
	if err := callOnce(t, context.Background(), c, n); err != nil {
		t.Fatal(err)
	}
	if a.Stats().Open != 0 || b.Stats().Open != 1 || c.Stats().Open != 1 || capacity.Used() != 2 {
		t.Fatalf("a %+v, b %+v, c %+v, used %d", a.Stats(), b.Stats(), c.Stats(), capacity.Used())
	}
}

func TestCapacityWaiterTakesAVMThatGoesIdle(t *testing.T) {
	cfg, n := workersConfig(t)
	capacity := engine.NewCapacity(1)
	a := cfg.NewWorkers(engine.WorkersOptions{Max: 1, Capacity: capacity})
	b := cfg.NewWorkers(engine.WorkersOptions{Max: 1, Capacity: capacity})
	defer a.Close()
	defer b.Close()
	free := held(t, a, n)
	done := make(chan error)
	go func() { done <- callOnce(t, context.Background(), b, n) }()
	time.Sleep(20 * time.Millisecond)
	free()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the waiting call never ran")
	}
	if a.Stats().Open != 0 || b.Stats().Open != 1 || capacity.Used() != 1 {
		t.Fatalf("a %+v, b %+v, used %d", a.Stats(), b.Stats(), capacity.Used())
	}
}

func TestCapacityWarmupNeverEvicts(t *testing.T) {
	cfg, n := workersConfig(t)
	capacity := engine.NewCapacity(1)
	a := cfg.NewWorkers(engine.WorkersOptions{Max: 1, Capacity: capacity})
	defer a.Close()
	if err := callOnce(t, context.Background(), a, n); err != nil {
		t.Fatal(err)
	}
	b := cfg.NewWorkers(engine.WorkersOptions{Min: 1, Max: 1, Capacity: capacity})
	defer b.Close()
	time.Sleep(50 * time.Millisecond)
	if a.Stats().Open != 1 || b.Stats().Open != 0 {
		t.Fatalf("a %+v, b %+v", a.Stats(), b.Stats())
	}
}

func TestCapacityIsReturnedWhenPoolsClose(t *testing.T) {
	cfg, n := workersConfig(t)
	capacity := engine.NewCapacity(4)
	sets := []*engine.Workers{
		cfg.NewWorkers(engine.WorkersOptions{Min: 1, Max: 2, Capacity: capacity}),
		cfg.NewWorkers(engine.WorkersOptions{Max: 2, IdleTimeout: 20 * time.Millisecond, Capacity: capacity}),
	}
	eventually(t, "the first ws to worker up", func() bool { return sets[0].Stats().Idle == 1 })
	for _, p := range sets {
		if err := callOnce(t, context.Background(), p, n); err != nil {
			t.Fatal(err)
		}
	}
	// reap stops counting the VM before it closes it and gives its capacity back.
	eventually(t, "the idle VM's capacity to return", func() bool { return capacity.Used() == 1 })
	if open := sets[1].Stats().Open; open != 0 {
		t.Fatalf("%d open after the idle timeout", open)
	}
	for _, p := range sets {
		p.Close()
	}
	if capacity.Used() != 0 {
		t.Fatalf("used %d after closing", capacity.Used())
	}
}

func TestCapacityUnderLoad(t *testing.T) {
	cfg, n := workersConfig(t)
	capacity := engine.NewCapacity(3)
	var sets []*engine.Workers
	for range 5 {
		sets = append(sets, cfg.NewWorkers(engine.WorkersOptions{Max: 2, IdleTimeout: 5 * time.Millisecond, Capacity: capacity}))
	}
	var peak atomic.Int32
	var wg sync.WaitGroup
	for i := range 200 {
		wg.Go(func() {
			ws := sets[i%len(sets)]
			res, err := ws.Call(context.Background(), func(string, []any) (any, error) {
				if u := int32(capacity.Used()); u > peak.Load() {
					peak.Store(u)
				}
				time.Sleep(time.Millisecond)
				return float64(i), nil
			}, n)
			if err != nil || res[0] != float64(i) {
				t.Errorf("call %d: %v %v", i, res, err)
			}
		})
	}
	wg.Wait()
	if p := peak.Load(); p > 3 {
		t.Fatalf("capacity exceeded: %d VMs", p)
	}
	for _, p := range sets {
		p.Close()
	}
	if capacity.Used() != 0 {
		t.Fatalf("used %d after closing", capacity.Used())
	}
}
