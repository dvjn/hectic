package services

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/httpclient"

	"app/engine"
	"app/support/publicnet"
)

type Services struct {
	OIDC OIDC
	// MCPEnabled is MCP_ENABLED, nil when unset: then the instance's
	// settings decide whether agents can connect.
	MCPEnabled *bool
	// PasswordsEnabled is PASSWORDS_ENABLED, nil when unset: then the
	// instance's settings decide whether accounts sign in with passwords.
	PasswordsEnabled *bool
	// EmailCodesEnabled is EMAIL_CODES_ENABLED, nil when unset: then the
	// instance's settings decide whether sign-in codes go out by email.
	EmailCodesEnabled *bool
	ConfigEngine      *engine.Engine
	// LookupTXT resolves a name's TXT records, for domain verification.
	LookupTXT func(ctx context.Context, name string) ([]string, error)
	// ClientMetadata fetches OAuth clients' metadata documents and logos,
	// from public addresses only.
	ClientMetadata *httpclient.Client
}

// OIDC is what the environment sets of the install's own single sign-on
// provider. A setting left out here comes from the instance's settings; the
// provider as it stands is actions.InstallSSO.
type OIDC struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	// RedirectURI is APP_URL's callback unless set.
	RedirectURI string
	// AutoProvision and Enabled are nil when unset.
	AutoProvision *bool
	Enabled       *bool
	Domains       []string
}

func New(env *config.Env, app *laravel.App) Services {
	return Services{
		OIDC: OIDC{
			Issuer:        env.String("OIDC_ISSUER", ""),
			ClientID:      env.String("OIDC_CLIENT_ID", ""),
			ClientSecret:  env.String("OIDC_CLIENT_SECRET", ""),
			RedirectURI:   env.String("OIDC_REDIRECT_URI", ""),
			AutoProvision: optionalBool(env, "OIDC_AUTO_PROVISION"),
			Enabled:       optionalBool(env, "OIDC_ENABLED"),
			Domains:       env.List("OIDC_DOMAINS"),
		},
		MCPEnabled:        optionalBool(env, "MCP_ENABLED"),
		PasswordsEnabled:  optionalBool(env, "PASSWORDS_ENABLED"),
		EmailCodesEnabled: optionalBool(env, "EMAIL_CODES_ENABLED"),
		ConfigEngine:      engine.New(configEngineSettings(env)),
		LookupTXT:         net.DefaultResolver.LookupTXT,
		ClientMetadata:    clientMetadata(env),
	}
}

// clientMetadata follows no redirects: a document must be at its client ID
// itself. An install on this machine may fetch from itself, to be tried out
// locally.
func clientMetadata(env *config.Env) *httpclient.Client {
	const timeout = 5 * time.Second
	appURL, err := url.Parse(env.String("APP_URL", "http://localhost"))
	if err != nil {
		appURL = &url.URL{}
	}
	host := appURL.Hostname()
	local := host == "localhost" || host == "127.0.0.1" || host == "::1"
	return httpclient.Transport(publicnet.Transport(local, timeout)).
		Timeout(timeout).
		CheckRedirect(func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse })
}

func optionalBool(env *config.Env, name string) *bool {
	if _, set := env.Lookup(name); !set {
		return nil
	}
	return new(env.Bool(name, false))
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
