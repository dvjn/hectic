package oauthauthorizations

import (
	"errors"
	"net/http"
	"net/url"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// authorizeRequest is an authorization request as the client sent it.
type authorizeRequest struct {
	ClientID            string `json:"client_id"`
	RedirectURI         string `json:"redirect_uri"`
	ResponseType        string `json:"response_type"`
	CodeChallenge       string `json:"code_challenge"`
	CodeChallengeMethod string `json:"code_challenge_method"`
	Scope               string `json:"scope"`
	Resource            string `json:"resource"`
	State               string `json:"state"`
}

type decision struct {
	Request authorizeRequest `json:"request"`
	Approve bool             `json:"approve"`
}

// Create asks the signed-in person whether the client may act as them. A
// request the client got wrong goes straight back to it; one that can't be
// answered safely, because the client or its redirect URI is unknown, is
// shown here and never followed.
func Create(r *web.Request) *web.Response {
	req, err := r.Query[authorizeRequest]()
	if err != nil {
		return web.Fail(err)
	}
	c, err := check(r, req)
	if err != nil {
		return web.Fail(err)
	}
	if c.refused != "" {
		return refuse(c.refused)
	}
	if c.problem != nil {
		return web.Redirect(answer(r, c.redirectURI, req.State, map[string]string{
			"error": c.problem.Code, "error_description": c.problem.Description,
		}))
	}

	redirect, _ := url.Parse(c.redirectURI)
	redirectHost := redirect.Host
	if redirectHost == "" {
		redirectHost = redirect.Scheme + ":"
	}
	app := map[string]any{"name": c.client.Name, "logo": c.client.Logo, "host": nil}
	if actions.IsMetadataClient(c.client.ClientID) {
		clientURL, _ := url.Parse(c.client.ClientID)
		app["host"] = clientURL.Host
	}
	req.RedirectURI = c.redirectURI
	return inertia.Render("OAuth/Authorize", inertia.Props{
		"app":          app,
		"redirectHost": redirectHost,
		"local":        actions.IsLoopback(redirect.Hostname()),
		"request":      req,
	})
}

// Store answers the client: with a code when the person allows it, and
// access_denied when they don't.
func Store(r *web.Request) *web.Response {
	in, err := r.Bind[decision]()
	if err != nil {
		return web.Fail(err)
	}
	c, err := check(r, in.Request)
	if err != nil {
		return web.Fail(err)
	}
	switch {
	case c.refused != "":
		return refuse(c.refused)
	case c.problem != nil:
		return inertia.Location(answer(r, c.redirectURI, in.Request.State, map[string]string{
			"error": c.problem.Code, "error_description": c.problem.Description,
		}))
	case !in.Approve:
		return inertia.Location(answer(r, c.redirectURI, in.Request.State, map[string]string{
			"error": "access_denied", "error_description": "the user declined",
		}))
	}

	code, err := actions.AuthorizeOAuthClient(r, models.CurrentUser(r), c.client, c.redirectURI, in.Request.CodeChallenge)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Location(answer(r, c.redirectURI, in.Request.State, map[string]string{"code": code}))
}

// consent is a request checked: who asks and where the answer goes, and,
// when set, the problem to answer the client with. Refused is why it can't
// be answered at all, shown to the person instead.
type consent struct {
	client      *models.OAuthClient
	redirectURI string
	problem     *actions.OAuthProblem
	refused     string
}

func refuse(why string) *web.Response {
	return inertia.Render("OAuth/Authorize", inertia.Props{"refused": why}).WithStatus(http.StatusBadRequest)
}

func check(r *web.Request, req authorizeRequest) (consent, error) {
	client, err := actions.FindOAuthClient(r, req.ClientID)
	var unusable *actions.ClientMetadataError
	switch {
	case errors.Is(err, actions.ErrUnknownOAuthClient):
		return consent{refused: "The app asking for access isn't registered here. Connect it again from the app."}, nil
	case errors.As(err, &unusable):
		return consent{refused: "The app's details can't be used: " + unusable.Error() + "."}, nil
	case err != nil:
		return consent{}, err
	}

	c := consent{client: client, redirectURI: req.RedirectURI}
	if c.redirectURI == "" && len(client.RedirectURIs.V) == 1 {
		c.redirectURI = client.RedirectURIs.V[0]
	}
	if !actions.RedirectAllowed(client.RedirectURIs.V, c.redirectURI) {
		return consent{refused: "The app's redirect URI doesn't match any it registered, so its answer could go anywhere."}, nil
	}

	switch {
	case req.ResponseType != "code":
		c.problem = &actions.OAuthProblem{Code: "unsupported_response_type", Description: "only response_type=code is supported"}
	case req.CodeChallenge == "" || req.CodeChallengeMethod != "S256":
		c.problem = &actions.OAuthProblem{Code: "invalid_request", Description: "PKCE with code_challenge_method=S256 is required"}
	case req.Resource != "" && !actions.IsMCPResource(r, req.Resource):
		c.problem = &actions.OAuthProblem{Code: "invalid_target", Description: "tokens are only issued for " + actions.MCPResource(r)}
	default:
		c.problem = actions.CheckOAuthScope(req.Scope)
	}
	return c, nil
}

// answer builds the redirect back to the client, keeping its own query and
// naming the issuer, as RFC 9207 asks.
func answer(r *web.Request, redirectURI, state string, params map[string]string) string {
	u, _ := url.Parse(redirectURI)
	q := u.Query()
	for key, value := range params {
		q.Set(key, value)
	}
	if state != "" {
		q.Set("state", state)
	}
	q.Set("iss", actions.OAuthIssuer(r))
	u.RawQuery = q.Encode()
	return u.String()
}
