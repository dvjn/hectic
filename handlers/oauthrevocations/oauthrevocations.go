package oauthrevocations

import (
	"net/http"

	"go.laravel.com/web"

	"app/actions"
	"app/handlers/oauthtokens"
)

type revocation struct {
	Token    string `json:"token"`
	ClientID string `json:"client_id"`
}

// Store ends a token (RFC 7009). It answers OK whatever the token was, so
// it can't be used to probe for them.
func Store(r *web.Request) *web.Response {
	in, err := r.Bind[revocation]()
	if err != nil {
		return oauthtokens.Problem(&actions.OAuthProblem{Code: "invalid_request", Description: "send the request form-encoded"})
	}
	if err := actions.RevokeOAuthToken(r, in.ClientID, in.Token); err != nil {
		return oauthtokens.Problem(err)
	}
	return web.NoContent().WithStatus(http.StatusOK)
}
