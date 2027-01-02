package adminsignin

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/scope"
	"app/models"
)

// Edit shows the ways to sign in that are on: passwords, codes by email and
// the instance's own SSO, with its settings, without the secret. Each says
// what the environment sets.
func Edit(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageAccounts()); err != nil {
		return web.Fail(err)
	}
	if err := scope.Outside(r); err != nil {
		return web.Fail(err)
	}
	ways, err := actions.LoadSignInMethods(r)
	if err != nil {
		return web.Fail(err)
	}
	sso := ways.SSO
	return inertia.Render("Admin/SignIn", inertia.Props{
		"passwords": map[string]any{"enabled": ways.Passwords.On, "locked": ways.Passwords.Locked},
		"codes":     map[string]any{"enabled": ways.Codes.On, "locked": ways.Codes.Locked},
		"sso": map[string]any{
			"issuer":         sso.Issuer,
			"client_id":      sso.ClientID,
			"secret_set":     sso.ClientSecret != "",
			"redirect_uri":   sso.RedirectURI,
			"auto_provision": sso.AutoProvision,
			"domains":        strings.Join(sso.Domains, ", "),
			"locked":         sso.Locked,
			"read_only":      sso.ReadOnly(),
			"enabled":        sso.On,
			"configured":     sso.Configured(),
			"stored":         sso.Stored,
		},
		// Codes go out though they're off, since there's no other way in.
		"fallback": ways.EmailsCodes() && !ways.Codes.On,
		"mailer":   config.From(r).Mail.Mailer,
	})
}

type SignIn struct {
	Passwords bool `json:"passwords"`
	Codes     bool `json:"codes"`
	SSO       bool `json:"sso"`

	Issuer        string `json:"issuer"`
	ClientID      string `json:"client_id"`
	ClientSecret  string `json:"client_secret"`
	AutoProvision bool   `json:"auto_provision"`
	Domains       string `json:"domains"`
}

func (f *SignIn) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Issuer, rule.URL, rule.Max(255)),
		rule.Field(&f.ClientID, rule.Max(255)),
		rule.Field(&f.Domains, rule.Max(2000)),
	)
}

// Update saves the ways to sign in and the provider's settings, apart from
// what the environment sets.
func Update(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageAccounts()); err != nil {
		return web.Fail(err)
	}
	ways, err := actions.LoadSignInMethods(r)
	if err != nil {
		return web.Fail(err)
	}
	if ways.Passwords.Locked != "" && ways.Codes.Locked != "" && ways.SSO.ReadOnly() {
		return web.Abort(http.StatusForbidden)
	}
	form, err := r.Validate[SignIn]()
	if err != nil {
		return web.Fail(err)
	}
	settings, invalid := form.provider(ways.SSO)
	if len(invalid) > 0 {
		return web.InvalidErrors(invalid)
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		if len(settings) > 0 {
			if err := actions.SaveInstallSSO(ctx, settings); err != nil {
				return err
			}
		}
		return actions.SaveSignInMethods(ctx, models.CurrentUser(r), form.Passwords, form.Codes)
	})
	if err != nil {
		return scope.Fail(err)
	}
	return web.Back()
}

// provider is the provider's settings to save: those the environment doesn't
// set. Turning SSO off saves only that, and keeps the rest. A blank secret
// keeps the one saved before.
func (f *SignIn) provider(sso *actions.InstallSSO) (map[string]string, validation.Errors) {
	var invalid validation.Errors
	if sso.ReadOnly() {
		return nil, invalid
	}
	if !f.SSO {
		if sso.Locked["enabled"] != "" || !sso.Stored && !sso.Configured() {
			return nil, invalid
		}
		return map[string]string{"enabled": "false"}, invalid
	}
	domains, wrong := actions.ParseDomains(f.Domains)
	editable := func(setting string) bool { return sso.Locked[setting] == "" }
	if editable("issuer") && f.Issuer == "" {
		invalid.Add("issuer", "The issuer field is required.")
	}
	if editable("client_id") && f.ClientID == "" {
		invalid.Add("client_id", "The client ID field is required.")
	}
	if editable("client_secret") && f.ClientSecret == "" && sso.ClientSecret == "" {
		invalid.Add("client_secret", "The client secret field is required.")
	}
	if editable("domains") && wrong != "" {
		invalid.Add("domains", "\""+wrong+"\" isn't a domain. Use names such as example.com, separated by commas.")
	}

	settings := map[string]string{
		"issuer":         f.Issuer,
		"client_id":      f.ClientID,
		"auto_provision": strconv.FormatBool(f.AutoProvision),
		"domains":        strings.Join(domains, ","),
		"enabled":        "true",
	}
	if f.ClientSecret != "" {
		settings["client_secret"] = f.ClientSecret
	}
	for setting := range settings {
		if !editable(setting) {
			delete(settings, setting)
		}
	}
	return settings, invalid
}
