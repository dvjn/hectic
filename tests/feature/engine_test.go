package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/laraveltest"

	"app/engine"
	"app/services"
	"app/tests"
)

func TestTheConfigEngineIsConfiguredFromTheEnvironment(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CONFIG_ENGINE_MAX_WORKERS":      "3",
		"CONFIG_ENGINE_CALL_TIMEOUT":     "40ms",
		"CONFIG_ENGINE_WORKER_MEMORY_MB": "16",
	}))
	e := services.From(client.Context()).ConfigEngine

	if e.Capacity().Max() != 3 {
		t.Fatalf("capacity %d, want 3", e.Capacity().Max())
	}
	if l := e.Limits(); l.Call != 40*time.Millisecond || l.Memory != 16<<20 || l.Load != time.Second {
		t.Fatalf("limits %+v", l)
	}
}

func TestCallsUseTheEnginesTimeLimit(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"CONFIG_ENGINE_CALL_TIMEOUT": "30ms"}))
	ctx := client.Context()
	e := services.From(ctx).ConfigEngine

	cfg, err := e.Load(ctx, `
local h = require("hectic")
local f = require("hectic.fields")
return h.project {
  key = "APP",
  name = "App",
  types = { task = { label = "Task" } },
  workflows = { default = h.workflow { initial = "todo", statuses = { { "todo", label = "To Do" } }, transitions = {} } },
  fields = { spin = f.computed { label = "Spin", value = function() while true do end end } },
}`, engine.Clock(ctx))
	if err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	_, err = e.Workers("APP", cfg).Call(ctx, engine.Clock(ctx), cfg.Project.Field("spin").Value)
	if err == nil || time.Since(start) > time.Second {
		t.Fatalf("got %v after %v", err, time.Since(start))
	}
}

func TestConfigsReadTheApplicationClock(t *testing.T) {
	client := tests.New(t)
	client.TravelTo(time.Date(2027, 2, 28, 23, 0, 0, 0, time.UTC))
	ctx := client.Context()

	cfg, err := services.From(ctx).ConfigEngine.Load(ctx, `
local h = require("hectic")
local f = require("hectic.fields")
local q = require("hectic.query")
local time = require("hectic.time")
return h.project {
  key = "APP",
  name = "App",
  types = { task = { label = "Task" } },
  workflows = { default = h.workflow { initial = "todo", statuses = { { "todo", label = "To Do" } }, transitions = {} } },
  fields = { tomorrow = f.computed { label = "Tomorrow", value = function() return tostring(q.today() + time.days(1)) end } },
}`, engine.Clock(ctx))
	if err != nil {
		t.Fatal(err)
	}

	res, err := cfg.Call(ctx, engine.Clock(ctx), cfg.Project.Field("tomorrow").Value)
	if err != nil {
		t.Fatal(err)
	}
	if res[0] != "2027-03-01" {
		t.Fatalf("got %v", res)
	}
}
