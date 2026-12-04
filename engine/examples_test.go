package engine_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"app/engine"
)

func TestExamplesLoad(t *testing.T) {
	files, err := filepath.Glob("../examples/*.lua")
	if err != nil || len(files) == 0 {
		t.Fatalf("no examples: %v", err)
	}
	for _, path := range files {
		t.Run(filepath.Base(path), func(t *testing.T) {
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := engine.Load(context.Background(), string(src), nil)
			if err != nil {
				t.Fatalf("\n%v", err)
			}
			if cfg.Project.Key == "" || len(cfg.Project.Types) == 0 || len(cfg.Project.Workflows) == 0 {
				t.Fatalf("project looks empty: %+v", cfg.Project)
			}
		})
	}
}
