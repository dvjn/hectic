package adminsso

import (
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/scope"
	"app/models"
)

// Edit shows the install's own single sign-on provider, without the secret,
// and which of its settings the environment sets.
func Edit(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageAccounts()); err != nil {
		return web.Fail(err)
	}
	if err := scope.Outside(r); err != nil {
		return web.Fail(err)
	}
	sso, err := actions.LoadInstallSSO(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/SSO", inertia.Props{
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
	})
}

type SSO struct {
	Issuer        string `json:"issuer"`
	ClientID      string `json:"client_id"`
	ClientSecret  string `json:"client_secret"`
	AutoProvision bool   `json:"auto_provision"`
	Domains       string `json:"domains"`
	Enabled       bool   `json:"enabled"`
}

func (f *SSO) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Issuer, rule.URL, rule.Max(255)),
		rule.Field(&f.ClientID, rule.Max(255)),
		rule.Field(&f.Domains, rule.Max(2000)),
	)
}

// Update saves the provider's settings that the environment doesn't set. A
// blank secret keeps the one saved before.
func Update(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageAccounts()); err != nil {
		return web.Fail(err)
	}
	sso, err := actions.LoadInstallSSO(r)
	if err != nil {
		return web.Fail(err)
	}
	if sso.ReadOnly() {
		return web.Abort(http.StatusForbidden)
	}
	form, err := r.Validate[SSO]()
	if err != nil {
		return web.Fail(err)
	}
	domains, wrong := actions.ParseDomains(form.Domains)

	editable := func(setting string) bool { return sso.Locked[setting] == "" }
	var invalid validation.Errors
	if editable("issuer") && form.Issuer == "" {
		invalid.Add("issuer", "The issuer field is required.")
	}
	if editable("client_id") && form.ClientID == "" {
		invalid.Add("client_id", "The client ID field is required.")
	}
	if editable("client_secret") && form.ClientSecret == "" && sso.ClientSecret == "" {
		invalid.Add("client_secret", "The client secret field is required.")
	}
	if editable("domains") && wrong != "" {
		invalid.Add("domains", "\""+wrong+"\" isn't a domain. Use names such as example.com, separated by commas.")
	}
	if len(invalid) > 0 {
		return web.InvalidErrors(invalid)
	}

	settings := map[string]string{
		"issuer":         form.Issuer,
		"client_id":      form.ClientID,
		"auto_provision": strconv.FormatBool(form.AutoProvision),
		"domains":        strings.Join(domains, ","),
		"enabled":        strconv.FormatBool(form.Enabled),
	}
	if form.ClientSecret != "" {
		settings["client_secret"] = form.ClientSecret
	}
	for setting := range settings {
		if !editable(setting) {
			delete(settings, setting)
		}
	}
	if err := actions.SaveInstallSSO(r, settings); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}

// Destroy removes the saved provider, leaving what the environment sets.
func Destroy(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageAccounts()); err != nil {
		return web.Fail(err)
	}
	if err := actions.ForgetInstallSSO(r); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
