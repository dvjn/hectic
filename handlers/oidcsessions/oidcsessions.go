package oidcsessions

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"golang.org/x/oauth2"

	"app/actions"
	"app/models"
)

const pendingLoginKey = "oidc_pending"

// SignedInKey holds the ids of the workspaces whose provider this session
// signed in through, for workspaces that require it.
const SignedInKey = "sso_workspaces"

const loginLifetime = 10 * time.Minute

type pendingLogin struct {
	State     string    `json:"state"`
	Nonce     string    `json:"nonce"`
	Verifier  string    `json:"verifier"`
	StartedAt time.Time `json:"started_at"`
	// Workspace is the id of the workspace whose provider is signing in, or
	// 0 for the install's own.
	Workspace int64 `json:"workspace"`
}

type claims struct {
	Name          string `json:"name"`
	Username      string `json:"preferred_username"`
	Email         string `json:"email"`
	EmailVerified *bool  `json:"email_verified"`
}

// provider is the install's own provider, or a workspace's.
type provider struct {
	issuer, clientID, secret, redirectURI string
	autoProvision                         bool
	// covers is whether the install's provider signs in an email.
	covers    func(email string) bool
	workspace *models.Workspace
	joinRole  models.WorkspaceRole
}

// installProvider is the install's provider, or nil while it's off.
func installProvider(r *web.Request) (*provider, error) {
	s, err := actions.LoadInstallSSO(r)
	if err != nil || !s.Enabled() {
		return nil, err
	}
	return &provider{
		issuer: s.Issuer, clientID: s.ClientID, secret: s.ClientSecret, redirectURI: s.RedirectURI,
		autoProvision: s.AutoProvision, covers: s.Covers,
	}, nil
}

func workspaceProvider(r *web.Request, workspaceID int64) (*provider, error) {
	p, err := model.Query[models.IdentityProvider]().WhereEq("workspace_id", workspaceID).WhereEq("enabled", true).First(r)
	if err != nil {
		return nil, err
	}
	workspace, err := model.Query[models.Workspace]().Find(r, workspaceID)
	if err != nil {
		return nil, err
	}
	return &provider{
		issuer: p.Issuer, clientID: p.ClientID, secret: p.ClientSecret.Value,
		redirectURI: config.From(r).App.URL + "/auth/oidc/callback",
		workspace:   &workspace, joinRole: p.JoinRole,
	}, nil
}

// Create starts signing in through the install's provider.
func Create(r *web.Request) *web.Response {
	p, err := installProvider(r)
	if err != nil {
		return web.Fail(err)
	}
	if p == nil {
		return web.Abort(http.StatusNotFound)
	}
	return start(r, p, 0)
}

// CreateForWorkspace starts signing in through a workspace's provider.
func CreateForWorkspace(r *web.Request) *web.Response {
	workspace, err := model.FromRouteBy[models.Workspace](r, "workspace", "slug")
	if err != nil {
		return web.Fail(err)
	}
	p, err := workspaceProvider(r, workspace.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	return start(r, p, workspace.ID)
}

func start(r *web.Request, p *provider, workspaceID int64) *web.Response {
	ctx := withHTTPClient(r)
	_, client, err := discover(ctx, p)
	if err != nil {
		return unreachable(r, workspaceID, err)
	}

	login := pendingLogin{
		State:     rand.Text(),
		Nonce:     rand.Text(),
		Verifier:  oauth2.GenerateVerifier(),
		StartedAt: date.Now(r),
		Workspace: workspaceID,
	}
	r.Session().Put(pendingLoginKey, login)

	options := []oauth2.AuthCodeOption{oidc.Nonce(login.Nonce), oauth2.S256ChallengeOption(login.Verifier)}
	if hint := r.URL.Query().Get("login_hint"); hint != "" {
		options = append(options, oauth2.SetAuthURLParam("login_hint", hint))
	}
	return web.Redirect(client.AuthCodeURL(login.State, options...))
}

func Store(r *web.Request) *web.Response {
	install, err := installProvider(r)
	if err != nil {
		return web.Fail(err)
	}
	pending, ok := r.Session().Value[pendingLogin](pendingLoginKey)
	if !ok && install == nil {
		return web.Abort(http.StatusNotFound)
	}
	query := r.URL.Query()
	if !ok || subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(pending.State)) != 1 {
		return failed(r, pending.Workspace, http.StatusBadRequest, unfinished)
	}
	r.Session().Forget(pendingLoginKey)

	age := date.Now(r).Sub(pending.StartedAt)
	if age < 0 || age >= loginLifetime || query.Has("error") || query.Get("code") == "" {
		return failed(r, pending.Workspace, http.StatusBadRequest, unfinished)
	}

	p := install
	if pending.Workspace != 0 {
		if p, err = workspaceProvider(r, pending.Workspace); err != nil {
			return failed(r, pending.Workspace, http.StatusBadRequest, unfinished)
		}
	} else if p == nil {
		return web.Abort(http.StatusNotFound)
	}

	ctx := withHTTPClient(r)
	oidcProvider, client, err := discover(ctx, p)
	if err != nil {
		return unreachable(r, pending.Workspace, err)
	}
	token, err := client.Exchange(ctx, query.Get("code"), oauth2.VerifierOption(pending.Verifier))
	if err != nil {
		return unreachable(r, pending.Workspace, err)
	}

	rawIDToken, _ := token.Extra("id_token").(string)
	idToken, err := oidcProvider.Verifier(&oidc.Config{ClientID: p.clientID, Now: func() time.Time { return date.Now(r) }}).Verify(ctx, rawIDToken)
	if err != nil || subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(pending.Nonce)) != 1 {
		return failed(r, pending.Workspace, http.StatusUnauthorized, unfinished)
	}
	var profile claims
	if err := idToken.Claims(&profile); err != nil {
		return failed(r, pending.Workspace, http.StatusUnauthorized, unfinished)
	}

	user, err := findOrProvision(r, p, idToken.Issuer, idToken.Subject, profile)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		return failed(r, pending.Workspace, http.StatusForbidden, "No account here uses this SSO sign-in. Ask an admin.")
	}
	if user.SuspendedAt != nil {
		return failed(r, pending.Workspace, http.StatusForbidden, "Your account is suspended. Ask an admin.")
	}
	if err := auth.Login(r, user, false); err != nil {
		return web.Fail(err)
	}
	if p.workspace != nil {
		if err := actions.RecordSSOSignIn(r, p.workspace.ID, user.ID); err != nil {
			return web.Fail(err)
		}
		signedIn, _ := r.Session().Value[[]int64](SignedInKey)
		if !slices.Contains(signedIn, p.workspace.ID) {
			r.Session().Put(SignedInKey, append(signedIn, p.workspace.ID))
		}
		return auth.RedirectIntended("/w/" + p.workspace.Slug)
	}
	return auth.RedirectIntended("/")
}

const unfinished = "SSO didn't finish. Try again."

// unreachable reports a provider that didn't answer, or answered wrongly, and
// tells the person to try again.
func unreachable(r *web.Request, workspaceID int64, err error) *web.Response {
	r.Report(&web.Error{Status: http.StatusBadGateway, Err: err})
	return failed(r, workspaceID, http.StatusBadGateway, "SSO isn't responding. Try again in a minute.")
}

// failed says why a sign-in through a provider stopped: on the sign-in page,
// or, for someone signed in whose workspace sent them to its provider, on an
// error page, since the sign-in page would send them back.
func failed(r *web.Request, workspaceID int64, status int, message string) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.RedirectRoute("login").WithError("sso_failed", message)
	}
	retry := "/auth/oidc"
	if workspaceID != 0 {
		workspace, err := model.Find[models.Workspace](r, workspaceID)
		if err != nil {
			return web.Fail(err)
		}
		retry += "/w/" + workspace.Slug
	}
	return inertia.Render("Error", inertia.Props{
		"error": map[string]any{"status": status, "message": message},
		"retry": retry + "?login_hint=" + url.QueryEscape(user.Email),
	}).WithStatus(status)
}

func discover(ctx context.Context, p *provider) (*oidc.Provider, *oauth2.Config, error) {
	oidcProvider, err := oidc.NewProvider(ctx, p.issuer)
	if err != nil {
		return nil, nil, err
	}

	return oidcProvider, &oauth2.Config{
		ClientID:     p.clientID,
		ClientSecret: p.secret,
		RedirectURL:  p.redirectURI,
		Endpoint:     oidcProvider.Endpoint(),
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

// findOrProvision returns the account the identity signs in to, or nil when
// it has none and may not get one.
//
// The provider must have verified the email. A workspace's provider speaks for
// its verified domains: it links an account that already uses the email, or
// makes one, and adds the person to the workspace.
func findOrProvision(ctx context.Context, p *provider, issuer, subject string, profile claims) (*models.User, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (*models.User, error) {
		user, err := model.Query[models.User]().
			WhereRaw("exists (select 1 from user_identities i where i.user_id = users.id and i.issuer = ? and i.subject = ?)", issuer, subject).
			First(ctx)
		if err == nil {
			return &user, join(ctx, p, &user)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}

		email := strings.ToLower(profile.Email)
		if profile.EmailVerified == nil || !*profile.EmailVerified || email == "" {
			return nil, nil
		}
		existing, err := model.Query[models.User]().Where("email", "=", email).First(ctx)
		found := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}

		switch {
		case p.workspace == nil:
			if allowed, err := installSignsIn(ctx, p, issuer, email, existing, found); err != nil || !allowed {
				return nil, err
			}
		default:
			owner, _, err := actions.ProviderForEmail(ctx, email)
			if err != nil || owner == nil || owner.ID != p.workspace.ID {
				return nil, err
			}
		}

		if found {
			user = existing
		} else {
			if user, err = create(ctx, email, profile); err != nil {
				return nil, err
			}
		}
		if err := model.Create(ctx, &models.UserIdentity{UserID: user.ID, Issuer: issuer, Subject: subject}); err != nil {
			return nil, err
		}
		return &user, join(ctx, p, &user)
	})
}

// installSignsIn is whether the install's provider may sign in an identity it
// hasn't before: by linking the account that uses its email, or by making one,
// when auto-provisioning is on or the install has no accounts yet.
//
// It links no account on a domain a workspace's provider speaks for, nor one
// that another of its identities signs in to: there the email has passed from
// one person to another.
func installSignsIn(ctx context.Context, p *provider, issuer, email string, existing models.User, found bool) (bool, error) {
	if !p.covers(email) {
		return false, nil
	}
	if !found {
		if p.autoProvision {
			return true, nil
		}
		return actions.FirstAccount(ctx)
	}
	if workspace, _, err := actions.ProviderForEmail(ctx, email); err != nil || workspace != nil {
		return false, err
	}
	linked, err := actions.HasIdentity(ctx, existing.ID, issuer)
	return !linked, err
}

func create(ctx context.Context, email string, profile claims) (models.User, error) {
	handle, err := actions.FreeHandle(ctx, profile.Username, email)
	if err != nil {
		return models.User{}, err
	}
	first, err := actions.FirstAccount(ctx)
	if err != nil {
		return models.User{}, err
	}
	now := date.Now(ctx)
	user := models.User{
		Name:            cmp.Or(profile.Name, email),
		Handle:          handle,
		Email:           email,
		EmailVerifiedAt: &now,
		IsAdmin:         first,
	}
	return user, model.Create(ctx, &user)
}

// join adds someone a workspace's provider signed in to the workspace.
func join(ctx context.Context, p *provider, user *models.User) error {
	if p.workspace == nil {
		return nil
	}
	role, err := models.RoleIn(ctx, p.workspace.ID, user.ID)
	if err != nil || role != "" {
		return err
	}
	return actions.AddMember(ctx, p.workspace, user.ID, p.joinRole)
}
