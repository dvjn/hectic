package engine

import (
	"context"
	"errors"
	"sync"
	"time"

	"app/engine/luau"
)

type WorkersOptions struct {
	// Min workers are kept open, started in the background from free capacity.
	Min int
	// Max workers are open at once. A call that finds them all busy waits
	// for one until its context is done. Zero means Min, or 1.
	Max int
	// IdleTimeout closes workers beyond Min that have been idle this long.
	// Zero keeps them until the workers close or capacity needs them.
	IdleTimeout time.Duration
	Capacity    *Capacity
}

var ErrWorkersClosed = errors.New("engine: workers are closed")

// Workers run one project's handlers: each worker boots the config once
// and serves one call at a time. Keep one Workers per loaded config, and
// close it when the config changes.
type Workers struct {
	cfg      *ProjectConfig
	opts     WorkersOptions
	capacity *Capacity

	mu      sync.Mutex
	idle    []idleWorker // most recently used last
	open    int          // idle, busy and starting
	waiters []chan *Worker
	closed  bool
	stop    chan struct{}
}

type idleWorker struct {
	w     *Worker
	since time.Time
}

type WorkersStats struct {
	Open int
	Idle int
	Busy int
	Wait int
}

func (c *ProjectConfig) NewWorkers(opts WorkersOptions) *Workers {
	if opts.Max <= 0 {
		opts.Max = max(opts.Min, 1)
	}
	opts.Min = min(max(opts.Min, 0), opts.Max)
	ws := &Workers{cfg: c, opts: opts, capacity: opts.Capacity, stop: make(chan struct{})}
	if ws.capacity != nil {
		ws.capacity.join(ws)
	}
	go ws.maintain()
	return ws
}

func (ws *Workers) Call(ctx context.Context, host Backend, fn Handler, args ...any) ([]any, error) {
	w, err := ws.acquire(ctx)
	if err != nil {
		return nil, err
	}
	res, err := w.Call(ctx, host, fn, args...)
	ws.release(w)
	return res, err
}

func (ws *Workers) acquire(ctx context.Context) (*Worker, error) {
	ws.mu.Lock()
	if ws.closed {
		ws.mu.Unlock()
		return nil, ErrWorkersClosed
	}
	if n := len(ws.idle); n > 0 {
		w := ws.idle[n-1].w
		ws.idle = ws.idle[:n-1]
		ws.mu.Unlock()
		return w, nil
	}
	if ws.open < ws.opts.Max {
		ws.open++
		ws.mu.Unlock()
		return ws.start(ctx, true)
	}
	wait := make(chan *Worker, 1)
	ws.waiters = append(ws.waiters, wait)
	ws.mu.Unlock()

	select {
	case w := <-wait:
		if w == nil {
			return nil, ErrWorkersClosed
		}
		return w, nil
	case <-ctx.Done():
		ws.mu.Lock()
		for i, c := range ws.waiters {
			if c == wait {
				ws.waiters = append(ws.waiters[:i], ws.waiters[i+1:]...)
				break
			}
		}
		ws.mu.Unlock()
		// A worker may have been handed over just as the context ended.
		select {
		case w := <-wait:
			if w != nil {
				ws.release(w)
			}
		default:
		}
		return nil, ctx.Err()
	}
}

// start opens a worker for a slot already counted in ws.open: from a
// standby VM when there is one, else by taking capacity and booting. evict
// lets it close other projects' idle workers to make room.
func (ws *Workers) start(ctx context.Context, evict bool) (*Worker, error) {
	if ws.capacity != nil {
		if vm := ws.capacity.takeStandby(); vm != nil {
			w, err := ws.cfg.workerFrom(context.WithoutCancel(ctx), vm)
			if err != nil {
				ws.uncount()
				ws.giveBack()
			}
			return w, err
		}
		if err := ws.capacity.take(ctx, evict); err != nil {
			ws.uncount()
			return nil, err
		}
	}
	w, err := ws.cfg.NewWorker(context.WithoutCancel(ctx))
	if err != nil {
		ws.uncount()
		ws.giveBack()
		return nil, err
	}
	return w, nil
}

func (ws *Workers) uncount() {
	ws.mu.Lock()
	ws.open--
	ws.mu.Unlock()
}

func (ws *Workers) giveBack() {
	if ws.capacity != nil {
		ws.capacity.give()
	}
}

// closeWorker closes a worker that is no longer counted in ws.open.
func (ws *Workers) closeWorker(w *Worker) {
	w.Close()
	ws.giveBack()
}

// release hands a worker to the next waiter, or back to the idle list. A
// worker that hit a limit is closed instead, and a waiter gets a new one.
func (ws *Workers) release(w *Worker) {
	ws.mu.Lock()
	if w.Broken() || ws.closed {
		ws.open--
		c := ws.takeWaiterForNew()
		ws.mu.Unlock()
		ws.closeWorker(w)
		if c != nil {
			go ws.startFor(c)
		}
		return
	}
	if len(ws.waiters) > 0 {
		c := ws.waiters[0]
		ws.waiters = ws.waiters[1:]
		ws.mu.Unlock()
		c <- w
		return
	}
	ws.idle = append(ws.idle, idleWorker{w: w, since: time.Now()})
	ws.mu.Unlock()
	if ws.capacity != nil {
		ws.capacity.notify()
	}
}

// takeWaiterForNew claims the first waiter and a slot to start a worker for
// it, when there is room. Called with the lock held.
func (ws *Workers) takeWaiterForNew() chan *Worker {
	if ws.closed || len(ws.waiters) == 0 || ws.open >= ws.opts.Max {
		return nil
	}
	c := ws.waiters[0]
	ws.waiters = ws.waiters[1:]
	ws.open++
	return c
}

func (ws *Workers) startFor(c chan *Worker) {
	w, err := ws.start(context.Background(), true)
	if err != nil {
		c <- nil
		return
	}
	c <- w
}

func (ws *Workers) oldestIdle() (time.Time, bool) {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	if len(ws.idle) == 0 {
		return time.Time{}, false
	}
	return ws.idle[0].since, true
}

func (ws *Workers) evictOldest() bool {
	ws.mu.Lock()
	if len(ws.idle) == 0 {
		ws.mu.Unlock()
		return false
	}
	w := ws.idle[0].w
	ws.idle = ws.idle[1:]
	ws.open--
	ws.mu.Unlock()
	ws.closeWorker(w)
	return true
}

func (ws *Workers) maintain() {
	tick := time.NewTicker(ws.tickEvery())
	defer tick.Stop()
	for {
		ws.fill()
		ws.reap(time.Now())
		select {
		case <-ws.stop:
			return
		case <-tick.C:
		}
	}
}

func (ws *Workers) tickEvery() time.Duration {
	if ws.opts.IdleTimeout > 0 {
		return max(ws.opts.IdleTimeout/4, 10*time.Millisecond)
	}
	return time.Minute
}

// fill starts workers up to Min from free capacity, never evicting for it.
func (ws *Workers) fill() {
	for {
		ws.mu.Lock()
		if ws.closed || ws.open >= ws.opts.Min {
			ws.mu.Unlock()
			return
		}
		ws.open++
		ws.mu.Unlock()
		if ws.capacity != nil && !ws.capacity.tryTake() {
			ws.uncount()
			return
		}
		w, err := ws.cfg.NewWorker(context.Background())
		if err != nil {
			ws.uncount()
			ws.giveBack()
			return
		}
		ws.release(w)
	}
}

func (ws *Workers) reap(now time.Time) {
	if ws.opts.IdleTimeout <= 0 {
		return
	}
	ws.mu.Lock()
	var stale []*Worker
	// The oldest idle workers are first; keep Min open.
	for len(ws.idle) > 0 && ws.open > ws.opts.Min && now.Sub(ws.idle[0].since) >= ws.opts.IdleTimeout {
		stale = append(stale, ws.idle[0].w)
		ws.idle = ws.idle[1:]
		ws.open--
	}
	ws.mu.Unlock()
	for _, w := range stale {
		ws.closeWorker(w)
	}
}

func (ws *Workers) Stats() WorkersStats {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	return WorkersStats{Open: ws.open, Idle: len(ws.idle), Busy: ws.open - len(ws.idle), Wait: len(ws.waiters)}
}

// Close closes idle workers now and busy ones as their calls finish.
// Waiting and later calls fail with ErrWorkersClosed.
func (ws *Workers) Close() {
	ws.mu.Lock()
	if ws.closed {
		ws.mu.Unlock()
		return
	}
	ws.closed = true
	close(ws.stop)
	idle := ws.idle
	ws.idle = nil
	ws.open -= len(idle)
	waiters := ws.waiters
	ws.waiters = nil
	ws.mu.Unlock()
	if ws.capacity != nil {
		ws.capacity.leave(ws)
	}
	for _, i := range idle {
		ws.closeWorker(i.w)
	}
	for _, c := range waiters {
		c <- nil
	}
}

// Capacity caps how many workers are open across the projects that share
// it, so memory stays predictable however many projects are active. Starting
// a worker when capacity is spent closes the least recently used idle worker
// of any project, or waits for one.
//
// Capacity can also keep standby workers: VMs booted without a config, so a
// project that needs a worker only loads its config. They hold capacity too,
// and are the first to go when it runs out.
type Capacity struct {
	max int

	mu       sync.Mutex
	used     int
	projects map[*Workers]struct{}
	waiters  []chan struct{}
	// takers are projects making room for a worker: a slot freed meanwhile is theirs.
	takers int

	standbyTarget int
	standby       []*luau.VM
	boot          func(context.Context) (*luau.VM, error)
	refilling     bool
	closed        bool
}

func NewCapacity(max int) *Capacity {
	return &Capacity{max: max, projects: map[*Workers]struct{}{}}
}

func (c *Capacity) Max() int { return c.max }

func (c *Capacity) Used() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.used
}

func (c *Capacity) Standby() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.standby)
}

// keepStandby keeps up to n VMs booted with boot, from free capacity.
func (c *Capacity) keepStandby(n int, boot func(context.Context) (*luau.VM, error)) {
	c.mu.Lock()
	c.standbyTarget, c.boot = n, boot
	c.mu.Unlock()
	c.refill()
}

// refill boots standby VMs in the background until there are enough, or
// until capacity runs out. It never evicts for them.
func (c *Capacity) refill() {
	c.mu.Lock()
	if c.refilling || c.closed || c.boot == nil {
		c.mu.Unlock()
		return
	}
	c.refilling = true
	c.mu.Unlock()
	go func() {
		for {
			c.mu.Lock()
			if c.closed || len(c.standby) >= c.standbyTarget || c.used >= c.max || c.takers > 0 {
				c.refilling = false
				c.mu.Unlock()
				return
			}
			c.used++
			c.mu.Unlock()
			vm, err := c.boot(context.Background())
			c.mu.Lock()
			if err != nil || c.closed {
				c.used--
				c.refilling = false
				c.wakeOne()
				c.mu.Unlock()
				if vm != nil {
					vm.Close()
				}
				return
			}
			c.standby = append(c.standby, vm)
			c.mu.Unlock()
		}
	}()
}

// takeStandby hands over a standby VM along with its slot, or nil.
func (c *Capacity) takeStandby() *luau.VM {
	c.mu.Lock()
	n := len(c.standby)
	if n == 0 {
		c.mu.Unlock()
		return nil
	}
	vm := c.standby[n-1]
	c.standby = c.standby[:n-1]
	c.mu.Unlock()
	c.refill()
	return vm
}

func (c *Capacity) join(ws *Workers) {
	c.mu.Lock()
	c.projects[ws] = struct{}{}
	c.mu.Unlock()
}

func (c *Capacity) leave(ws *Workers) {
	c.mu.Lock()
	delete(c.projects, ws)
	c.mu.Unlock()
}

func (c *Capacity) tryTake() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.used < c.max {
		c.used++
		return true
	}
	return false
}

// take claims a slot: a free one, one freed by closing a standby VM or the
// least recently used idle worker of any project when evict is set, or one
// that comes free before ctx is done.
func (c *Capacity) take(ctx context.Context, evict bool) error {
	if c.tryTake() {
		return nil
	}
	c.mu.Lock()
	c.takers++
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.takers--
		c.mu.Unlock()
		c.refill()
	}()
	for {
		if c.tryTake() {
			return nil
		}
		if evict && (c.evictStandby() || c.evictOldest()) {
			continue
		}
		c.mu.Lock()
		if c.used < c.max {
			c.mu.Unlock()
			continue
		}
		wake := make(chan struct{})
		c.waiters = append(c.waiters, wake)
		c.mu.Unlock()
		select {
		case <-wake:
		case <-ctx.Done():
			c.mu.Lock()
			for i, w := range c.waiters {
				if w == wake {
					c.waiters = append(c.waiters[:i], c.waiters[i+1:]...)
					break
				}
			}
			c.mu.Unlock()
			return ctx.Err()
		}
	}
}

func (c *Capacity) give() {
	c.mu.Lock()
	c.used--
	c.wakeOne()
	c.mu.Unlock()
	c.refill()
}

// notify tells a waiter that a worker went idle somewhere, so it can evict it.
func (c *Capacity) notify() {
	c.mu.Lock()
	c.wakeOne()
	c.mu.Unlock()
}

func (c *Capacity) wakeOne() {
	if len(c.waiters) > 0 {
		close(c.waiters[0])
		c.waiters = c.waiters[1:]
	}
}

func (c *Capacity) evictStandby() bool {
	c.mu.Lock()
	n := len(c.standby)
	if n == 0 {
		c.mu.Unlock()
		return false
	}
	vm := c.standby[0]
	c.standby = c.standby[1:]
	c.used--
	c.mu.Unlock()
	vm.Close()
	return true
}

func (c *Capacity) evictOldest() bool {
	c.mu.Lock()
	projects := make([]*Workers, 0, len(c.projects))
	for ws := range c.projects {
		projects = append(projects, ws)
	}
	c.mu.Unlock()
	var victim *Workers
	var oldest time.Time
	for _, ws := range projects {
		if since, ok := ws.oldestIdle(); ok && (victim == nil || since.Before(oldest)) {
			victim, oldest = ws, since
		}
	}
	return victim != nil && victim.evictOldest()
}

// close closes the standby VMs and stops refilling them.
func (c *Capacity) close() {
	c.mu.Lock()
	c.closed = true
	standby := c.standby
	c.standby = nil
	c.used -= len(standby)
	c.mu.Unlock()
	for _, vm := range standby {
		vm.Close()
	}
}
