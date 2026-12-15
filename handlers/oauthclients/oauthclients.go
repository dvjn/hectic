package oauthclients

import (
	"net/http"

	"go.laravel.com/web"

	"app/actions"
	"app/handlers/oauthtokens"
)

// Store registers a client, as dynamic client registration (RFC 7591)
// does. Every client is public: it gets an identifier but no secret, and
// PKCE stands in for one.
func Store(r *web.Request) *web.Response {
	metadata, err := r.Bind[actions.ClientMetadata]()
	if err != nil {
		return oauthtokens.Problem(&actions.OAuthProblem{Code: "invalid_client_metadata", Description: "the body must be a JSON object"})
	}
	client, err := actions.RegisterOAuthClient(r, metadata)
	if err != nil {
		return oauthtokens.Problem(err)
	}
	return web.JSON(map[string]any{
		"client_id":                  client.ClientID,
		"client_id_issued_at":        client.CreatedAt.Unix(),
		"client_name":                client.Name,
		"redirect_uris":              client.RedirectURIs.V,
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	}).WithStatus(http.StatusCreated)
}
