package bootstrap_test

import (
	"testing"

	"go.laravel.com/config"

	"app/bootstrap"
)

func TestEnvDefaultsUnderTheEnvironment(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("APP_NAME", "")
	t.Setenv("SESSION_DRIVER", "cookie")

	cfg := config.FromEnv(bootstrap.Env())
	if cfg.App.Name != "Hectic" {
		t.Errorf("name %q", cfg.App.Name)
	}
	if cfg.Session.Driver != "cookie" {
		t.Errorf("session driver %q", cfg.Session.Driver)
	}
	if cfg.Session.Cookie != "hectic_session" {
		t.Errorf("session cookie %q", cfg.Session.Cookie)
	}
}
