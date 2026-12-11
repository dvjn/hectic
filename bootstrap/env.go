package bootstrap

import "go.laravel.com/config"

// defaults are Hectic's settings where the framework's suit a different app:
// it always has Postgres, so sessions, the cache and the queue live there.
var defaults = map[string]string{
	"APP_NAME":         "Hectic",
	"SESSION_DRIVER":   "database",
	"CACHE_STORE":      "database",
	"QUEUE_CONNECTION": "database",
}

// Env reads the environment as Laravel does, with Hectic's defaults under it.
// They go in before the configuration is built, because Laravel names the
// session cookie, the cache prefix and the mail sender after APP_NAME.
func Env() *config.Env {
	env := config.ReadEnv(config.Root())
	unset := map[string]string{}
	for name, value := range defaults {
		if _, ok := env.Lookup(name); !ok {
			unset[name] = value
		}
	}
	return env.With(unset)
}
