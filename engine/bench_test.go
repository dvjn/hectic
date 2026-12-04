package engine_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"app/engine"
)

func examples(b *testing.B) map[string]string {
	files, _ := filepath.Glob("../examples/*.lua")
	out := map[string]string{}
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			b.Fatal(err)
		}
		out[strings.TrimSuffix(filepath.Base(f), ".lua")] = string(src)
	}
	return out
}

func BenchmarkLoad(b *testing.B) {
	for name, src := range examples(b) {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				if _, err := engine.Load(context.Background(), src, clock()); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkCall runs one guard per example: each call starts a VM and runs
// the whole config before the function.
func BenchmarkCall(b *testing.B) {
	host := func(name string, args []any) (any, error) {
		if name == "tasks.count" {
			return 0.0, nil
		}
		return clock()(name, args)
	}
	for name, src := range examples(b) {
		cfg, err := engine.Load(context.Background(), src, clock())
		if err != nil {
			b.Fatal(err)
		}
		var guard engine.Handler
		for _, w := range cfg.Project.Workflows {
			for _, t := range w.Transitions {
				if guard == "" && t.Guard != "" {
					guard = t.Guard
				}
			}
		}
		if guard == "" {
			continue
		}
		task := map[string]any{"key": "X-1", "type": "task", "status": "todo", "tags": []any{}, "fields": map[string]any{}}
		change := map[string]any{"from": "todo", "to": "done"}
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				if _, err := cfg.Call(context.Background(), host, guard, task, change); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(name+"/worker", func(b *testing.B) {
			worker, err := cfg.NewWorker(context.Background())
			if err != nil {
				b.Fatal(err)
			}
			defer worker.Close()
			for b.Loop() {
				if _, err := worker.Call(context.Background(), host, guard, task, change); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(name+"/open", func(b *testing.B) {
			for b.Loop() {
				worker, err := cfg.NewWorker(context.Background())
				if err != nil {
					b.Fatal(err)
				}
				worker.Close()
			}
			worker, _ := cfg.NewWorker(context.Background())
			b.ReportMetric(float64(worker.Memory()), "vm-bytes")
			worker.Close()
		})
		b.Run(name+"/parallel", func(b *testing.B) {
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					if _, err := cfg.Call(context.Background(), host, guard, task, change); err != nil {
						b.Fatal(err)
					}
				}
			})
		})
	}
}
