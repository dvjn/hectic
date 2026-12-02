package services

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/config"
)

type Services struct {
	OIDC OIDC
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
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
