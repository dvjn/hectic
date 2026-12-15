package actions

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// The install is an OAuth 2.1 authorization server for its own MCP
// endpoint, as the MCP authorization spec asks: clients register or publish
// a metadata document, people sign in as usual and consent in the browser,
// and the tokens work only at /mcp.
const (
	MCPPath    = "/mcp"
	OAuthScope = "hectic"

	oauthCodeLifetime  = 10 * time.Minute
	OAuthAccessLife    = time.Hour
	oauthRefreshLife   = 30 * 24 * time.Hour
	oauthLastUsedEvery = time.Minute

	oauthAccessPrefix  = "hca_"
	oauthRefreshPrefix = "hcr_"
	oauthClientPrefix  = "hcc_"
	oauthCodePrefix    = "hck_"

	maxRedirectURIs = 10
	maxClientName   = 100
)

// OAuthProblem is an OAuth error: its code (invalid_grant, ...) and why.
type OAuthProblem struct {
	Code        string
	Description string
}

func (p *OAuthProblem) Error() string { return p.Description }

func oauthProblem(code, description string) *OAuthProblem {
	return &OAuthProblem{Code: code, Description: description}
}

// OAuthIssuer is the install's public URL, APP_URL, which names it to
// clients.
func OAuthIssuer(ctx context.Context) string {
	return strings.TrimSuffix(config.From(ctx).App.URL, "/")
}

// MCPResource is the MCP endpoint's canonical URL, the one resource tokens
// are issued for.
func MCPResource(ctx context.Context) string { return OAuthIssuer(ctx) + MCPPath }

// IsMCPResource compares resource URIs as RFC 8707 asks: the scheme and host
// ignore case, and a trailing slash makes no difference.
func IsMCPResource(ctx context.Context, resource string) bool {
	canonical := func(raw string) string {
		u, err := url.Parse(raw)
		if err != nil {
			return ""
		}
		return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host) + strings.TrimSuffix(u.Path, "/")
	}
	return canonical(resource) != "" && canonical(resource) == canonical(MCPResource(ctx))
}

// CheckOAuthScope accepts a requested scope: none, or the one there is.
func CheckOAuthScope(scope string) *OAuthProblem {
	for _, s := range strings.Fields(scope) {
		if s != OAuthScope {
			return oauthProblem("invalid_scope", "unknown scope "+s)
		}
	}
	return nil
}

// RegisterOAuthClient signs up a client, as dynamic client registration
// (RFC 7591) does, for clients without a metadata document.
func RegisterOAuthClient(ctx context.Context, m ClientMetadata) (*models.OAuthClient, error) {
	name, p := m.check("MCP client")
	if p != nil {
		return nil, p
	}
	client := models.OAuthClient{
		ClientID:     oauthClientPrefix + newOAuthSecret(),
		Name:         name,
		RedirectURIs: db.NewJSON(m.RedirectURIs),
	}
	if err := model.Create(ctx, &client); err != nil {
		return nil, fmt.Errorf("register oauth client: %w", err)
	}
	return &client, nil
}

// AuthorizeOAuthClient records the user's consent for client and returns an
// authorization code for it.
func AuthorizeOAuthClient(ctx context.Context, user *models.User, client *models.OAuthClient, redirectURI, challenge string) (string, error) {
	code := oauthCodePrefix + newOAuthSecret()
	err := db.Transaction(ctx, func(ctx context.Context) error {
		grantID, err := db.SelectOne[int64](ctx, `
			insert into oauth_grants (user_id, oauth_client_id, created_at, updated_at) values (?, ?, ?, ?)
			on conflict (user_id, oauth_client_id) do update set updated_at = excluded.updated_at
			returning id`, user.ID, client.ID, date.Now(ctx), date.Now(ctx))
		if err != nil {
			return err
		}
		return model.Create(ctx, &models.OAuthCode{
			OAuthGrantID:  grantID,
			CodeHash:      hashOAuthSecret(code),
			RedirectURI:   redirectURI,
			CodeChallenge: challenge,
			ExpiresAt:     date.Now(ctx).Add(oauthCodeLifetime),
		})
	})
	if err != nil {
		return "", fmt.Errorf("authorize oauth client: %w", err)
	}
	return code, nil
}

// OAuthTokens are what a client gets for a code or a refresh token.
type OAuthTokens struct {
	Access  string
	Refresh string
}

// ExchangeOAuthCode redeems an authorization code for tokens. The code is
// gone once tried, whatever the outcome, so a stolen one can't be retried.
func ExchangeOAuthCode(ctx context.Context, clientID, code, redirectURI, verifier string) (OAuthTokens, error) {
	taken, err := db.SelectOne[models.OAuthCode](ctx,
		"delete from oauth_codes where code_hash = ? returning *", hashOAuthSecret(code))
	if db.IsNotFound(err) || (err == nil && !taken.ExpiresAt.After(date.Now(ctx))) {
		return OAuthTokens{}, oauthProblem("invalid_grant", "the code is invalid, expired or already used")
	}
	if err != nil {
		return OAuthTokens{}, err
	}
	grant, err := oauthGrant(ctx, taken.OAuthGrantID)
	if err != nil {
		return OAuthTokens{}, err
	}
	switch {
	case grant.Client.ClientID != clientID:
		return OAuthTokens{}, oauthProblem("invalid_grant", "the code was issued to another client")
	case taken.RedirectURI != redirectURI:
		return OAuthTokens{}, oauthProblem("invalid_grant", "redirect_uri doesn't match the authorization request")
	case !verifyPKCE(verifier, taken.CodeChallenge):
		return OAuthTokens{}, oauthProblem("invalid_grant", "code_verifier doesn't match the code_challenge")
	}
	return issueOAuthTokens(ctx, grant)
}

// RefreshOAuthTokens redeems a refresh token for new tokens. Refresh tokens
// rotate: each works once, as public clients need.
func RefreshOAuthTokens(ctx context.Context, clientID, refresh string) (OAuthTokens, error) {
	taken, err := db.SelectOne[models.OAuthToken](ctx,
		"delete from oauth_tokens where token_hash = ? and kind = ? returning *", hashOAuthSecret(refresh), models.RefreshToken)
	if db.IsNotFound(err) || (err == nil && !taken.ExpiresAt.After(date.Now(ctx))) {
		return OAuthTokens{}, oauthProblem("invalid_grant", "the refresh token is invalid, expired or already used")
	}
	if err != nil {
		return OAuthTokens{}, err
	}
	grant, err := oauthGrant(ctx, taken.OAuthGrantID)
	if err != nil {
		return OAuthTokens{}, err
	}
	if grant.Client.ClientID != clientID {
		return OAuthTokens{}, oauthProblem("invalid_grant", "the refresh token was issued to another client")
	}
	return issueOAuthTokens(ctx, grant)
}

// RevokeOAuthToken ends a token (RFC 7009). A refresh token takes the
// grant's other tokens with it, so a client that disconnects leaves nothing
// usable.
func RevokeOAuthToken(ctx context.Context, clientID, token string) error {
	_, err := db.Exec(ctx, `
		with target as (
			select t.oauth_grant_id, t.kind from oauth_tokens t
			join oauth_grants g on g.id = t.oauth_grant_id
			join oauth_clients c on c.id = g.oauth_client_id
			where t.token_hash = ? and (? = '' or c.client_id = ?)
		)
		delete from oauth_tokens t using target
		where t.token_hash = ? or (target.kind = ? and t.oauth_grant_id = target.oauth_grant_id)`,
		hashOAuthSecret(token), clientID, clientID, hashOAuthSecret(token), models.RefreshToken)
	if err != nil {
		return fmt.Errorf("revoke oauth token: %w", err)
	}
	return nil
}

// UserForAccessToken returns the person behind a live access token, or nil
// for a token that's unknown, expired, revoked or whose account is
// suspended.
func UserForAccessToken(ctx context.Context, token string) (*models.User, error) {
	if !strings.HasPrefix(token, oauthAccessPrefix) {
		return nil, nil
	}
	type row struct {
		GrantID    int64      `json:"grant_id"`
		UserID     int64      `json:"user_id"`
		LastUsedAt *time.Time `json:"last_used_at"`
	}
	found, err := db.SelectOne[row](ctx, `
		select g.id as grant_id, g.user_id, g.last_used_at
		from oauth_tokens t
		join oauth_grants g on g.id = t.oauth_grant_id
		join users u on u.id = g.user_id
		where t.token_hash = ? and t.kind = ? and t.expires_at > ? and u.suspended_at is null`,
		hashOAuthSecret(token), models.AccessToken, date.Now(ctx))
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if found.LastUsedAt == nil || date.Now(ctx).Sub(*found.LastUsedAt) > oauthLastUsedEvery {
		if _, err := db.Table("oauth_grants").WhereEq("id", found.GrantID).Update(ctx, db.Values{"last_used_at": date.Now(ctx)}); err != nil {
			return nil, err
		}
	}
	user, err := model.Find[models.User](ctx, found.UserID)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// AppForAccessToken is the name of the app holding a live access token, or
// "" for none.
func AppForAccessToken(ctx context.Context, token string) (string, error) {
	names, err := db.Select[string](ctx, `
		select c.name from oauth_tokens t
		join oauth_grants g on g.id = t.oauth_grant_id
		join oauth_clients c on c.id = g.oauth_client_id
		where t.token_hash = ? and t.kind = ? and t.expires_at > ?`,
		hashOAuthSecret(token), models.AccessToken, date.Now(ctx))
	if err != nil || len(names) == 0 {
		return "", err
	}
	return names[0], nil
}

func oauthGrant(ctx context.Context, id int64) (models.OAuthGrant, error) {
	return model.Query[models.OAuthGrant]().With("client").Find(ctx, id)
}

// issueOAuthTokens stores a new access and refresh token for a grant,
// unless its user is suspended. Expired tokens and codes go at the same
// time, so the tables don't grow.
func issueOAuthTokens(ctx context.Context, grant models.OAuthGrant) (OAuthTokens, error) {
	user, err := model.Find[models.User](ctx, grant.UserID)
	if err != nil {
		return OAuthTokens{}, err
	}
	if user.SuspendedAt != nil {
		return OAuthTokens{}, oauthProblem("invalid_grant", "the account that granted access is suspended")
	}

	now := date.Now(ctx)
	tokens := OAuthTokens{Access: oauthAccessPrefix + newOAuthSecret(), Refresh: oauthRefreshPrefix + newOAuthSecret()}
	for _, t := range []models.OAuthToken{
		{OAuthGrantID: grant.ID, Kind: models.AccessToken, TokenHash: hashOAuthSecret(tokens.Access), ExpiresAt: now.Add(OAuthAccessLife)},
		{OAuthGrantID: grant.ID, Kind: models.RefreshToken, TokenHash: hashOAuthSecret(tokens.Refresh), ExpiresAt: now.Add(oauthRefreshLife)},
	} {
		if err := model.Create(ctx, &t); err != nil {
			return OAuthTokens{}, err
		}
	}
	if _, err := db.Table("oauth_tokens").WhereLt("expires_at", now).Delete(ctx); err != nil {
		return OAuthTokens{}, err
	}
	if _, err := db.Table("oauth_codes").WhereLt("expires_at", now).Delete(ctx); err != nil {
		return OAuthTokens{}, err
	}
	return tokens, nil
}

// CheckRedirectURI accepts where an authorization can be sent back: an
// https URL, http only to this machine, or an app's own scheme. Fragments
// are never allowed, as OAuth requires.
func CheckRedirectURI(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() {
		return errors.New("redirect URIs must be absolute URLs")
	}
	if u.Fragment != "" || strings.Contains(raw, "#") {
		return errors.New("redirect URIs can't have a fragment")
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		if u.Host == "" {
			return errors.New("https redirect URIs need a host")
		}
	case "http":
		if !IsLoopback(u.Hostname()) {
			return errors.New("http redirect URIs must point at localhost; use https elsewhere")
		}
	case "javascript", "data", "file", "vbscript", "about", "blob":
		return errors.New("that redirect URI scheme isn't allowed")
	}
	return nil
}

// RedirectAllowed matches a redirect URI against those registered exactly,
// except that a loopback one may use any port, since a native app listens
// wherever it can (RFC 8252, section 7.3).
func RedirectAllowed(registered []string, uri string) bool {
	if slices.Contains(registered, uri) {
		return true
	}
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "http" || !IsLoopback(u.Hostname()) {
		return false
	}
	for _, r := range registered {
		allowed, err := url.Parse(r)
		if err == nil && allowed.Scheme == "http" && allowed.Hostname() == u.Hostname() &&
			allowed.Path == u.Path && allowed.RawQuery == u.RawQuery {
			return true
		}
	}
	return false
}

func IsLoopback(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

func verifyPKCE(verifier, challenge string) bool {
	if len(verifier) < 43 || len(verifier) > 128 {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))
	return subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(challenge)) == 1
}

func newOAuthSecret() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashOAuthSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}
