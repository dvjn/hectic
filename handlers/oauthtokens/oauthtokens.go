package oauthtokens

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type tokenRequest struct {
	GrantType    string `json:"grant_type"`
	ClientID     string `json:"client_id"`
	Code         string `json:"code"`
	RedirectURI  string `json:"redirect_uri"`
	CodeVerifier string `json:"code_verifier"`
	RefreshToken string `json:"refresh_token"`
	Resource     string `json:"resource"`
	Scope        string `json:"scope"`
}

// Store exchanges an authorization code or a refresh token for tokens.
func Store(r *web.Request) *web.Response {
	in, err := r.Bind[tokenRequest]()
	if err != nil {
		return Problem(&actions.OAuthProblem{Code: "invalid_request", Description: "send the request form-encoded"})
	}
	if in.Resource != "" && !actions.IsMCPResource(r, in.Resource) {
		return Problem(&actions.OAuthProblem{Code: "invalid_target", Description: "tokens are only issued for " + actions.MCPResource(r)})
	}
	if p := actions.CheckOAuthScope(in.Scope); p != nil {
		return Problem(p)
	}

	var tokens actions.OAuthTokens
	switch in.GrantType {
	case "authorization_code":
		tokens, err = actions.ExchangeOAuthCode(r, in.ClientID, in.Code, in.RedirectURI, in.CodeVerifier)
	case "refresh_token":
		tokens, err = actions.RefreshOAuthTokens(r, in.ClientID, in.RefreshToken)
	default:
		err = &actions.OAuthProblem{Code: "unsupported_grant_type", Description: "use authorization_code or refresh_token"}
	}
	if err != nil {
		return Problem(err)
	}

	return web.JSON(map[string]any{
		"access_token":  tokens.Access,
		"token_type":    "Bearer",
		"expires_in":    int(actions.OAuthAccessLife.Seconds()),
		"refresh_token": tokens.Refresh,
		"scope":         actions.OAuthScope,
	}).WithHeader("Cache-Control", "no-store")
}

// User is the request guard for the MCP endpoint: the person behind the
// request's access token.
func User(r *web.Request) (*models.User, error) {
	token := r.BearerToken()
	if token == "" {
		return nil, nil
	}
	return actions.UserForAccessToken(r, token)
}

// Challenge points a client that gets a 401 at the resource metadata, so
// it can find where to get a token (RFC 9728). The guard sends a guest whose
// request doesn't ask for JSON to the sign-in page; MCP never redirects, so
// that's a 401 too.
func Challenge(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	if res.Status == http.StatusFound {
		res = web.JSON(map[string]string{"message": "Unauthenticated."}).WithStatus(http.StatusUnauthorized)
	}
	if res.Status == http.StatusUnauthorized {
		value := `Bearer resource_metadata="` + actions.OAuthIssuer(r) + `/.well-known/oauth-protected-resource` + actions.MCPPath + `"`
		if r.BearerToken() != "" {
			value += `, error="invalid_token"`
		}
		res.Header.Set("WWW-Authenticate", value)
	}
	return res
}

// Problem answers in OAuth's error format: an OAuthProblem as a 400, and
// anything else as a 500 that names no detail.
func Problem(err error) *web.Response {
	var p *actions.OAuthProblem
	if !errors.As(err, &p) {
		slog.Error("oauth endpoint failed", "error", err)
		p = &actions.OAuthProblem{Code: "server_error", Description: "the request couldn't be completed"}
		return problem(http.StatusInternalServerError, p)
	}
	return problem(http.StatusBadRequest, p)
}

func problem(status int, p *actions.OAuthProblem) *web.Response {
	return web.JSON(map[string]string{"error": p.Code, "error_description": strings.TrimSpace(p.Description)}).
		WithStatus(status).
		WithHeader("Cache-Control", "no-store")
}

// AgentsOn answers 404 while the install has agents turned off, as if it
// had no MCP endpoint or OAuth server, so agents and their clients stop at
// once and pick up again when it's back on.
func AgentsOn(r *web.Request, next web.Next) *web.Response {
	agents, err := actions.LoadAgentsSwitch(r)
	if err != nil {
		return web.Fail(err)
	}
	if !agents.On {
		return web.Abort(http.StatusNotFound)
	}
	return next(r)
}
