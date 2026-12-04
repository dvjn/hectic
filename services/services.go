package services

import (
	"context"
	"errors"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/engine"
)

type Services struct {
	OIDC         OIDC
	ConfigEngine *engine.Engine
}

// OIDC holds the single sign-on provider's settings. Sign-in is off until all
// four connection settings are present.
type OIDC struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	RedirectURI  string
	// AutoProvision creates an account on first sign-in for a verified email
	// that no account uses yet.
	AutoProvision bool
}

func (o OIDC) Enabled() bool {
	return o.Issuer != "" && o.ClientID != "" && o.ClientSecret != "" && o.RedirectURI != ""
}

func New(env *config.Env, app *laravel.App) Services {
	return Services{
		OIDC: OIDC{
			Issuer:        env.String("OIDC_ISSUER", ""),
			ClientID:      env.String("OIDC_CLIENT_ID", ""),
			ClientSecret:  env.String("OIDC_CLIENT_SECRET", ""),
			RedirectURI:   env.String("OIDC_REDIRECT_URI", ""),
			AutoProvision: env.Bool("OIDC_AUTO_PROVISION", false),
		},
		ConfigEngine: engine.New(configEngineSettings(env)),
	}
}

func configEngineSettings(env *config.Env) engine.Settings {
	defaults := engine.DefaultLimits()
	return engine.Settings{
		Limits: engine.Limits{
			Load:   env.Value("CONFIG_ENGINE_LOAD_TIMEOUT", defaults.Load, duration),
			Call:   env.Value("CONFIG_ENGINE_CALL_TIMEOUT", defaults.Call, duration),
			Memory: env.Int("CONFIG_ENGINE_WORKER_MEMORY_MB", defaults.Memory>>20) << 20,
		},
		MaxWorkers: env.Int("CONFIG_ENGINE_MAX_WORKERS", 64),
		Standby:    env.Int("CONFIG_ENGINE_STANDBY_WORKERS", 2),
		Workers: engine.WorkersOptions{
			Min:         env.Int("CONFIG_ENGINE_MIN_WORKERS_PER_PROJECT", 0),
			Max:         env.Int("CONFIG_ENGINE_MAX_WORKERS_PER_PROJECT", 4),
			IdleTimeout: env.Value("CONFIG_ENGINE_WORKER_IDLE_TIMEOUT", 5*time.Minute, duration),
		},
	}
}

func duration(s string) (time.Duration, error) {
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, errors.New("isn't a duration such as 250ms, 1s or 5m")
	}
	return d, nil
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
