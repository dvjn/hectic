package actions

import (
	"context"
	"strconv"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/services"
)

// InstallSSO is the install's own OpenID Connect provider. Each setting comes
// from the environment when it's set there, else from the instance's
// settings, which an instance admin edits while the install runs.
type InstallSSO struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	RedirectURI  string
	// AutoProvision creates an account on first sign-in for a verified email
	// that no account uses yet.
	AutoProvision bool
	// On is the switch that turns the provider on or off, on unless turned
	// off.
	On bool
	// Locked holds the environment variable of each setting the environment
	// sets, by the setting's name.
	Locked map[string]string
	// Stored is whether the instance's settings hold any of the provider,
	// apart from its switch.
	Stored bool
}

// InstallSSOSettings are the settings an instance admin may edit, each with
// its environment variable.
var InstallSSOSettings = map[string]string{
	"issuer":         "OIDC_ISSUER",
	"client_id":      "OIDC_CLIENT_ID",
	"client_secret":  "OIDC_CLIENT_SECRET",
	"auto_provision": "OIDC_AUTO_PROVISION",
	"enabled":        "OIDC_ENABLED",
}

const installSSOPrefix = "oidc."

// Configured is whether the provider has everything it needs to sign
// people in.
func (s *InstallSSO) Configured() bool {
	return s.Issuer != "" && s.ClientID != "" && s.ClientSecret != "" && s.RedirectURI != ""
}

// Enabled is whether people can sign in through the provider.
func (s *InstallSSO) Enabled() bool {
	return s.Configured() && s.On
}

// ReadOnly is whether the environment sets everything an admin could edit.
func (s *InstallSSO) ReadOnly() bool {
	for setting := range InstallSSOSettings {
		if s.Locked[setting] == "" {
			return false
		}
	}
	return true
}

// LoadInstallSSO reads the provider as it stands now, so a change to the
// instance's settings holds from the next request.
func LoadInstallSSO(ctx context.Context) (*InstallSSO, error) {
	env := services.From(ctx).OIDC
	sso := &InstallSSO{
		Issuer: env.Issuer, ClientID: env.ClientID, ClientSecret: env.ClientSecret,
		RedirectURI: env.RedirectURI,
		Locked:      map[string]string{},
		On:          true,
	}
	if env.AutoProvision != nil {
		sso.AutoProvision = *env.AutoProvision
	}
	if env.Enabled != nil {
		sso.On = *env.Enabled
	}
	set := map[string]bool{
		"issuer": env.Issuer != "", "client_id": env.ClientID != "", "client_secret": env.ClientSecret != "",
		"auto_provision": env.AutoProvision != nil, "enabled": env.Enabled != nil,
	}
	for setting, variable := range InstallSSOSettings {
		if set[setting] {
			sso.Locked[setting] = variable
		}
	}
	if sso.RedirectURI == "" {
		sso.RedirectURI = config.From(ctx).App.URL + "/auth/oidc/callback"
	} else {
		sso.Locked["redirect_uri"] = "OIDC_REDIRECT_URI"
	}
	if sso.ReadOnly() {
		return sso, nil
	}

	type setting struct{ Key, Value string }
	rows, err := db.Select[setting](ctx, "select key, value from instance_settings where key like ?", installSSOPrefix+"%")
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		name := strings.TrimPrefix(row.Key, installSSOPrefix)
		if name != "enabled" {
			sso.Stored = true
		}
		if sso.Locked[name] != "" {
			continue
		}
		switch name {
		case "issuer":
			sso.Issuer = row.Value
		case "client_id":
			sso.ClientID = row.Value
		case "client_secret":
			if sso.ClientSecret, err = crypt.DecryptString(ctx, row.Value); err != nil {
				return nil, err
			}
		case "auto_provision":
			sso.AutoProvision, _ = strconv.ParseBool(row.Value)
		case "enabled":
			sso.On, _ = strconv.ParseBool(row.Value)
		}
	}
	return sso, nil
}

// SaveInstallSSO stores the provider's settings, by name; the client secret
// encrypted.
func SaveInstallSSO(ctx context.Context, settings map[string]string) error {
	now := date.Now(ctx)
	rows := make([]db.Values, 0, len(settings))
	for name, value := range settings {
		if name == "client_secret" {
			var err error
			if value, err = crypt.EncryptString(ctx, value); err != nil {
				return err
			}
		}
		rows = append(rows, db.Values{"key": installSSOPrefix + name, "value": value, "created_at": now, "updated_at": now})
	}
	if len(rows) == 0 {
		return nil
	}
	_, err := db.Table("instance_settings").Upsert(ctx, rows, []string{"key"}, []string{"value", "updated_at"})
	return err
}

// ForgetInstallSSO removes what the instance's settings hold of the
// provider, leaving what the environment sets.
func ForgetInstallSSO(ctx context.Context) error {
	_, err := db.Table("instance_settings").WhereLike("key", installSSOPrefix+"%", true).Delete(ctx)
	return err
}
