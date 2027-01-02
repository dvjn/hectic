package engine

import (
	"context"
	"sync"

	"app/engine/luau"
)

type Settings struct {
	Limits Limits
	// MaxWorkers caps workers across every project, standby ones included.
	MaxWorkers int
	// Standby workers are kept booted without a config, so a project that
	// needs a worker only loads its config.
	Standby int
	// Workers sizes each project's workers; Capacity is set by the engine.
	Workers WorkersOptions
}

// Engine is the configuration engine: it loads projects' configs with its
// limits and runs their handlers on workers, one set per project, all
// within one capacity. It is safe for concurrent use.
type Engine struct {
	limits   Limits
	capacity *Capacity
	workers  WorkersOptions

	mu       sync.Mutex
	projects map[string]*Workers
	configs  map[string]loaded
}

type loaded struct {
	version int
	cfg     *ProjectConfig
}

func New(s Settings) *Engine {
	if s.Limits == (Limits{}) {
		s.Limits = DefaultLimits()
	}
	capacity := NewCapacity(s.MaxWorkers)
	if s.Standby > 0 {
		limits := s.Limits
		capacity.keepStandby(s.Standby, func(ctx context.Context) (*luau.VM, error) { return standbyVM(ctx, limits) })
	}
	s.Workers.Capacity = capacity
	return &Engine{limits: s.Limits, capacity: capacity, workers: s.Workers, projects: map[string]*Workers{}, configs: map[string]loaded{}}
}

// Load loads a config to check or save it, and reports every problem. Config
// loads the one in effect.
func (e *Engine) Load(ctx context.Context, src string, host Backend) (*ProjectConfig, error) {
	return load(ctx, src, host, e.limits, false)
}

// Config is a project's config at version, loaded from source the first
// time it is asked for and kept until a later version is asked for or the
// project is forgotten. It was checked when it was saved, so what only a save
// refuses is left out and not a problem.
func (e *Engine) Config(ctx context.Context, key string, version int, source func(context.Context) (string, error)) (*ProjectConfig, error) {
	e.mu.Lock()
	l, ok := e.configs[key]
	e.mu.Unlock()
	if ok && l.version == version {
		return l.cfg, nil
	}

	src, err := source(ctx)
	if err != nil {
		return nil, err
	}
	cfg, err := load(ctx, src, nil, e.limits, true)
	if err != nil {
		return nil, err
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	if l, ok := e.configs[key]; ok && l.version >= version {
		if l.version == version {
			return l.cfg, nil
		}
		return cfg, nil
	}
	e.configs[key] = loaded{version, cfg}
	return cfg, nil
}

// Workers are a project's workers, keyed by whatever names the project
// uniquely. When cfg isn't the config they were started for, the config has
// changed: the old workers close, their capacity frees, and new ones start.
func (e *Engine) Workers(key string, cfg *ProjectConfig) *Workers {
	e.mu.Lock()
	defer e.mu.Unlock()
	if ws, ok := e.projects[key]; ok {
		if ws.cfg == cfg {
			return ws
		}
		ws.Close()
	}
	ws := cfg.NewWorkers(e.workers)
	e.projects[key] = ws
	return ws
}

func (e *Engine) Forget(key string) {
	e.mu.Lock()
	ws, ok := e.projects[key]
	delete(e.projects, key)
	delete(e.configs, key)
	e.mu.Unlock()
	if ok {
		ws.Close()
	}
}

func (e *Engine) Capacity() *Capacity { return e.capacity }

func (e *Engine) Limits() Limits { return e.limits }

func (e *Engine) Close() {
	e.mu.Lock()
	projects := e.projects
	e.projects = map[string]*Workers{}
	e.configs = map[string]loaded{}
	e.mu.Unlock()
	for _, ws := range projects {
		ws.Close()
	}
	e.capacity.close()
}
