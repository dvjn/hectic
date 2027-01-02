package actions

import (
	"context"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/services"
)

// SignInSwitch is whether one way of signing in is on: as the environment
// sets it, else as the instance's settings do, on unless turned off.
type SignInSwitch struct {
	On bool
	// Locked is the environment variable that sets it, if one does.
	Locked string
}

const (
	passwordsSetting  = "passwords.enabled"
	emailCodesSetting = "email_codes.enabled"
)

// SignInMethods are the ways into the install, as they stand now.
type SignInMethods struct {
	Passwords SignInSwitch
	// Codes is the switch for sign-in codes by email. EmailsCodes is whether
	// they go out.
	Codes SignInSwitch
	SSO   *InstallSSO
}

// EmailsCodes is whether people can have a sign-in code emailed. With
// passwords off too, codes go out while the install's SSO is off, whatever
// their switch says, so turning SSO off can't leave the install with no way in.
func (m SignInMethods) EmailsCodes() bool {
	return m.Codes.On || !m.Passwords.On && !m.SSO.Enabled()
}

// OnlySSO is whether SSO is the only way in.
func (m SignInMethods) OnlySSO() bool {
	return !m.Passwords.On && !m.EmailsCodes()
}

func LoadSignInMethods(ctx context.Context) (SignInMethods, error) {
	var m SignInMethods
	var err error
	if m.Passwords, err = LoadPasswordsSwitch(ctx); err != nil {
		return m, err
	}
	if m.Codes, err = loadSignInSwitch(ctx, services.From(ctx).EmailCodesEnabled, "EMAIL_CODES_ENABLED", emailCodesSetting); err != nil {
		return m, err
	}
	m.SSO, err = LoadInstallSSO(ctx)
	return m, err
}

// LoadPasswordsSwitch is whether accounts sign in with passwords. Off,
// nothing offers to set or reset one.
func LoadPasswordsSwitch(ctx context.Context) (SignInSwitch, error) {
	return loadSignInSwitch(ctx, services.From(ctx).PasswordsEnabled, "PASSWORDS_ENABLED", passwordsSetting)
}

func loadSignInSwitch(ctx context.Context, env *bool, variable, setting string) (SignInSwitch, error) {
	if env != nil {
		return SignInSwitch{On: *env, Locked: variable}, nil
	}
	values, err := db.Select[string](ctx, "select value from instance_settings where key = ?", setting)
	if err != nil {
		return SignInSwitch{}, err
	}
	on := true
	if len(values) > 0 {
		on, _ = strconv.ParseBool(values[0])
	}
	return SignInSwitch{On: on}, nil
}

// SaveSignInMethods turns passwords and emailed codes on or off for the
// install, apart from what the environment sets. Accounts keep their
// passwords, which work again once passwords are back on. With both off the
// install's SSO must be on, and the admin must have signed in with it, so it's
// known to work and to let them back in. An environment that turns both off
// has decided that already.
func SaveSignInMethods(ctx context.Context, admin *models.User, passwords, codes bool) error {
	m, err := LoadSignInMethods(ctx)
	if err != nil {
		return err
	}
	now := date.Now(ctx)
	var rows []db.Values
	set := func(s SignInSwitch, setting string, on bool) bool {
		if s.Locked != "" {
			return s.On
		}
		rows = append(rows, db.Values{"key": setting, "value": strconv.FormatBool(on), "created_at": now, "updated_at": now})
		return on
	}
	passwords = set(m.Passwords, passwordsSetting, passwords)
	codes = set(m.Codes, emailCodesSetting, codes)
	if len(rows) > 0 && !passwords && !codes {
		if !m.SSO.Enabled() {
			return invalid("codes", "Keep one way to sign in on.")
		}
		known, err := HasIdentity(ctx, admin.ID, m.SSO.Issuer)
		if err != nil {
			return err
		}
		if !known {
			return invalid("codes", "Sign in with SSO yourself first, to check that it works.")
		}
	}
	if len(rows) == 0 {
		return nil
	}
	_, err = db.Table("instance_settings").Upsert(ctx, rows, []string{"key"}, []string{"value", "updated_at"})
	return err
}

// HasIdentity is whether an account has signed in through the provider with
// this issuer.
func HasIdentity(ctx context.Context, userID int64, issuer string) (bool, error) {
	return model.Query[models.UserIdentity]().WhereEq("user_id", userID).WhereEq("issuer", issuer).Exists(ctx)
}

// GoesToSSO is whether the sign-in page goes straight to the install's
// provider, without asking for an email: it's the only way in, and no
// workspace has a provider of its own to choose instead.
func (m SignInMethods) GoesToSSO(ctx context.Context) (bool, error) {
	if !m.OnlySSO() {
		return false, nil
	}
	workspaces, err := model.Query[models.IdentityProvider]().WhereEq("enabled", true).Exists(ctx)
	return !workspaces, err
}

// ConfirmsPassword is whether an account confirms its password before changing
// how it signs in. One kept while passwords are off may be long forgotten.
func (m SignInMethods) ConfirmsPassword(user *models.User) bool {
	return m.Passwords.On && user.Password != nil
}
