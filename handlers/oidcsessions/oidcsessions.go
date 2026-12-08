package oidcsessions

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"golang.org/x/oauth2"

	"app/actions"
	"app/models"
)

const pendingLoginKey = "oidc_pending"

const loginLifetime = 10 * time.Minute

type pendingLogin struct {
	State     string    `json:"state"`
	Nonce     string    `json:"nonce"`
	Verifier  string    `json:"verifier"`
	StartedAt time.Time `json:"started_at"`
}

type claims struct {
	Name          string `json:"name"`
	Username      string `json:"preferred_username"`
	Email         string `json:"email"`
	EmailVerified *bool  `json:"email_verified"`
}

func Create(r *web.Request) *web.Response {
	settings, err := actions.LoadInstallSSO(r)
	if err != nil {
		return web.Fail(err)
	}
	if !settings.Enabled() {
		return web.Abort(http.StatusNotFound)
	}

	ctx := withHTTPClient(r)
	_, client, err := discover(ctx, settings)
	if err != nil {
		return web.Fail(&web.Error{Status: http.StatusBadGateway, Err: err})
	}

	login := pendingLogin{
		State:     rand.Text(),
		Nonce:     rand.Text(),
		Verifier:  oauth2.GenerateVerifier(),
		StartedAt: date.Now(r),
	}
	r.Session().Put(pendingLoginKey, login)

	return web.Redirect(client.AuthCodeURL(login.State, oidc.Nonce(login.Nonce), oauth2.S256ChallengeOption(login.Verifier)))
}

func Store(r *web.Request) *web.Response {
	settings, err := actions.LoadInstallSSO(r)
	if err != nil {
		return web.Fail(err)
	}
	if !settings.Enabled() {
		return web.Abort(http.StatusNotFound)
	}

	pending, ok := r.Session().Value[pendingLogin](pendingLoginKey)
	query := r.URL.Query()
	if !ok || subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(pending.State)) != 1 {
		return web.Abort(http.StatusBadRequest)
	}
	r.Session().Forget(pendingLoginKey)

	age := date.Now(r).Sub(pending.StartedAt)
	if age < 0 || age >= loginLifetime || query.Has("error") || query.Get("code") == "" {
		return web.Abort(http.StatusBadRequest)
	}

	ctx := withHTTPClient(r)
	provider, client, err := discover(ctx, settings)
	if err != nil {
		return web.Fail(&web.Error{Status: http.StatusBadGateway, Err: err})
	}
	token, err := client.Exchange(ctx, query.Get("code"), oauth2.VerifierOption(pending.Verifier))
	if err != nil {
		return web.Fail(&web.Error{Status: http.StatusBadGateway, Err: err})
	}

	rawIDToken, _ := token.Extra("id_token").(string)
	idToken, err := provider.Verifier(&oidc.Config{ClientID: settings.ClientID, Now: func() time.Time { return date.Now(r) }}).Verify(ctx, rawIDToken)
	if err != nil || subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(pending.Nonce)) != 1 {
		return web.Abort(http.StatusUnauthorized)
	}
	var profile claims
	if err := idToken.Claims(&profile); err != nil {
		return web.Abort(http.StatusUnauthorized)
	}

	user, err := findOrProvision(r, idToken.Issuer, idToken.Subject, profile, settings.AutoProvision)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil || user.SuspendedAt != nil {
		return web.Abort(http.StatusForbidden)
	}
	if err := auth.Login(r, user, false); err != nil {
		return web.Fail(err)
	}

	return auth.RedirectIntended("/")
}

func discover(ctx context.Context, settings *actions.InstallSSO) (*oidc.Provider, *oauth2.Config, error) {
	provider, err := oidc.NewProvider(ctx, settings.Issuer)
	if err != nil {
		return nil, nil, err
	}

	return provider, &oauth2.Config{
		ClientID:     settings.ClientID,
		ClientSecret: settings.ClientSecret,
		RedirectURL:  settings.RedirectURI,
		Endpoint:     provider.Endpoint(),
		Scopes:       []string{oidc.ScopeOpenID, "profile", "email"},
	}, nil
}

// The provider's endpoints must not redirect: following one could send the
// client secret or authorization code somewhere other than the issuer.
func withHTTPClient(ctx context.Context) context.Context {
	return oidc.ClientContext(ctx, &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	})
}

// findOrProvision returns nil when the identity has no account and may not get one.
func findOrProvision(ctx context.Context, issuer, subject string, profile claims, autoProvision bool) (*models.User, error) {
	user, err := model.Query[models.User]().
		Where("oidc_issuer", "=", issuer).
		Where("oidc_subject", "=", subject).
		First(ctx)
	if err == nil {
		return &user, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	verified := profile.EmailVerified != nil && *profile.EmailVerified
	if !autoProvision || !verified || profile.Email == "" {
		return nil, nil
	}
	taken, err := model.Query[models.User]().Where("email", "=", profile.Email).Exists(ctx)
	if err != nil || taken {
		return nil, err
	}

	handle, err := actions.FreeHandle(ctx, profile.Username, profile.Email)
	if err != nil {
		return nil, err
	}
	first, err := actions.FirstAccount(ctx)
	if err != nil {
		return nil, err
	}

	now := date.Now(ctx)
	user = models.User{
		Name:            cmp.Or(profile.Name, profile.Email),
		Handle:          handle,
		Email:           profile.Email,
		EmailVerifiedAt: &now,
		OIDCIssuer:      &issuer,
		OIDCSubject:     &subject,
		IsAdmin:         first,
	}

	return &user, model.Create(ctx, &user)
}
