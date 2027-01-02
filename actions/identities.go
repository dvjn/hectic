package actions

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// SSOProvider is a provider an account may connect to: the install's, or that
// of a workspace its owner belongs to.
type SSOProvider struct {
	Name string
	// Workspace is the slug of the workspace whose provider it is, or empty
	// for the install's.
	Workspace string
	Issuer    string
	Enabled   bool
}

// SSOConnection is an identity connected to an account, named for the
// providers it may sign in through, or for its issuer when they're gone.
type SSOConnection struct {
	models.UserIdentity
	Name string
}

// SSOConnections are the identities connected to an account, and the providers
// it can connect. Providers may share an issuer, such as Google's, where an
// identity doesn't tell which of them it's for: they stay on offer until the
// account has an identity for each.
func SSOConnections(ctx context.Context, userID int64) ([]SSOConnection, []SSOProvider, error) {
	providers, err := ssoProviders(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	identities, err := model.Query[models.UserIdentity]().WhereEq("user_id", userID).OrderBy("id").Get(ctx)
	if err != nil {
		return nil, nil, err
	}

	names, wanted := map[string][]string{}, map[string]int{}
	for _, p := range providers {
		names[p.Issuer] = append(names[p.Issuer], p.Name)
		if p.Enabled {
			wanted[p.Issuer]++
		}
	}
	connected := make([]SSOConnection, len(identities))
	for i, identity := range identities {
		name := identity.Issuer
		if known := names[identity.Issuer]; len(known) > 0 {
			name = strings.Join(known, " or ")
		}
		connected[i] = SSOConnection{UserIdentity: identity, Name: name}
		wanted[identity.Issuer]--
	}
	var available []SSOProvider
	for _, p := range providers {
		if p.Enabled && wanted[p.Issuer] > 0 {
			available = append(available, p)
		}
	}
	return connected, available, nil
}

// ssoProviders are the install's provider and those of the user's workspaces,
// turned off or not.
func ssoProviders(ctx context.Context, userID int64) ([]SSOProvider, error) {
	install, err := LoadInstallSSO(ctx)
	if err != nil {
		return nil, err
	}
	providers, err := db.Select[SSOProvider](ctx, `select w.name, w.slug as workspace, p.issuer, p.enabled
		from identity_providers p
		join workspaces w on w.id = p.workspace_id
		join user_workspace m on m.workspace_id = w.id and m.user_id = ?
		order by w.name, w.id`, userID)
	if err != nil || !install.Configured() {
		return providers, err
	}
	return append([]SSOProvider{{Name: "This instance", Issuer: install.Issuer, Enabled: install.Enabled()}}, providers...), nil
}

// OffersSSO is whether an account has SSO connected, or could connect some.
func OffersSSO(ctx context.Context, userID int64) (bool, error) {
	install, err := LoadInstallSSO(ctx)
	if err != nil || install.Enabled() {
		return err == nil, err
	}
	return db.SelectOne[bool](ctx, `select exists (select 1 from user_identities where user_id = ?)
		or exists (select 1 from identity_providers p
			join user_workspace m on m.workspace_id = p.workspace_id and m.user_id = ?
			where p.enabled)`, userID, userID)
}

// ConnectIdentity lets an identity sign in to the account, and is false when
// it already signs in to another.
func ConnectIdentity(ctx context.Context, userID int64, issuer, subject string) (bool, error) {
	identity, _, err := model.FirstOrCreate[models.UserIdentity](ctx,
		db.Values{"issuer": issuer, "subject": subject}, db.Values{"user_id": userID})
	return identity.UserID == userID, err
}

// DisconnectIdentity stops an identity signing in to its account, unless that
// leaves the account no way in.
func DisconnectIdentity(ctx context.Context, identity *models.UserIdentity) error {
	ways, err := LoadSignInMethods(ctx)
	if err != nil {
		return err
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		// Two disconnects at once would each count on the other's identity.
		user, err := model.Query[models.User]().LockForUpdate().Find(ctx, identity.UserID)
		if err != nil {
			return err
		}
		if !ways.EmailsCodes() && (!ways.Passwords.On || user.Password == nil) {
			issuer, err := offeredIssuer(ctx, ways, user.Email)
			if err != nil {
				return err
			}
			another, err := model.Query[models.UserIdentity]().
				WhereEq("user_id", user.ID).
				Where("id", "!=", identity.ID).
				WhereEq("issuer", issuer).
				Exists(ctx)
			if err != nil {
				return err
			}
			if !another && ways.Passwords.On {
				return invalid("disconnect", "Set a password first, or you can't sign in.")
			}
			if !another {
				return invalid("disconnect", "Connect another SSO first, or you can't sign in.")
			}
		}
		return model.Delete(ctx, identity)
	})
}

// offeredIssuer is the issuer of the provider the sign-in page sends an email
// to, or empty when it has none. Other identities of an account can't be used
// from there, so they're no way in.
func offeredIssuer(ctx context.Context, ways SignInMethods, email string) (string, error) {
	_, provider, err := ProviderForEmail(ctx, email)
	if err != nil {
		return "", err
	}
	if provider != nil {
		return provider.Issuer, nil
	}
	if !ways.SSO.Enabled() {
		return "", nil
	}
	if ways.SSO.Covers(email) {
		return ways.SSO.Issuer, nil
	}
	direct, err := ways.GoesToSSO(ctx)
	if err != nil || !direct {
		return "", err
	}
	return ways.SSO.Issuer, nil
}
