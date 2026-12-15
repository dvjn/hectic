package feature_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

const (
	agentRedirect = "http://127.0.0.1:33418/callback"
	agentVerifier = "a-pkce-verifier-that-is-long-enough-to-be-accepted-by-the-server"
)

func agentChallenge() string {
	sum := sha256.Sum256([]byte(agentVerifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func decodeJSON(t *testing.T, body string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("decode %q: %v", body, err)
	}
	return out
}

func registerAgent(t *testing.T, client *laraveltest.Client) string {
	t.Helper()
	res := client.PostJSON("/oauth/register", map[string]any{
		"client_name":   "Test Agent",
		"redirect_uris": []string{"http://127.0.0.1/callback"},
	}).AssertCreated()
	return decodeJSON(t, res.Body)["client_id"].(string)
}

func authorizeQuery(client *laraveltest.Client, clientID string) url.Values {
	return url.Values{
		"client_id":             {clientID},
		"redirect_uri":          {agentRedirect},
		"response_type":         {"code"},
		"code_challenge":        {agentChallenge()},
		"code_challenge_method": {"S256"},
		"state":                 {"xyz"},
		"resource":              {actions.MCPResource(client.Context())},
	}
}

// approve consents as user and returns where the browser is sent back to.
func approve(t *testing.T, client *laraveltest.Client, user *models.User, clientID string, allow bool) *url.URL {
	t.Helper()
	request := map[string]string{}
	for key, values := range authorizeQuery(client, clientID) {
		request[key] = values[0]
	}
	res := client.ActingAs(user).WithHeader("X-Inertia", "true").
		PostJSON("/oauth/authorize", map[string]any{"request": request, "approve": allow}).
		AssertStatus(http.StatusConflict)
	back, err := url.Parse(res.Header.Get("X-Inertia-Location"))
	if err != nil {
		t.Fatal(err)
	}
	return back
}

func exchange(client *laraveltest.Client, clientID, code string) *webtest.Response {
	return client.Post("/oauth/token", url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {clientID},
		"code":          {code},
		"redirect_uri":  {agentRedirect},
		"code_verifier": {agentVerifier},
	})
}

// connectAgent runs the whole flow and returns the client ID and tokens.
func connectAgent(t *testing.T, client *laraveltest.Client, user *models.User) (string, map[string]any) {
	t.Helper()
	clientID := registerAgent(t, client)
	back := approve(t, client, user, clientID, true)
	tokens := decodeJSON(t, exchange(client, clientID, back.Query().Get("code")).AssertOK().Body)
	return clientID, tokens
}

func callTool(client *laraveltest.Client, token, tool string) *webtest.Response {
	body, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": tool, "arguments": map[string]any{}},
	})
	return client.WithToken(token).
		WithHeader("Accept", "application/json, text/event-stream").
		WithHeader("Mcp-Protocol-Version", "2025-06-18").
		PostBody("/mcp", "application/json", body)
}

func TestTheServerDescribesItself(t *testing.T) {
	client := tests.New(t)

	issuer := actions.OAuthIssuer(client.Context())

	server := decodeJSON(t, client.Get("/.well-known/oauth-authorization-server").AssertOK().Body)
	if server["issuer"] != issuer || server["token_endpoint"] != issuer+"/oauth/token" {
		t.Errorf("server metadata = %v", server)
	}
	if server["client_id_metadata_document_supported"] != true || server["registration_endpoint"] == nil {
		t.Errorf("both kinds of client should be supported: %v", server)
	}

	for _, path := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp"} {
		resource := decodeJSON(t, client.Get(path).AssertOK().Body)
		if resource["resource"] != issuer+"/mcp" {
			t.Errorf("%s: resource = %v", path, resource["resource"])
		}
	}
}

func TestMCPAsksForAToken(t *testing.T) {
	client := tests.New(t)
	issuer := actions.OAuthIssuer(client.Context())

	callTool(client.NewBrowser(), "", "list_workspaces").
		AssertUnauthorized().
		AssertHeader("WWW-Authenticate", `Bearer resource_metadata="`+issuer+`/.well-known/oauth-protected-resource/mcp"`)
	callTool(client, "hca_nonsense", "list_workspaces").
		AssertUnauthorized().
		AssertHeaderContains("WWW-Authenticate", `error="invalid_token"`)
	client.NewBrowser().WithoutRedirects().PostBody("/mcp", "application/json", []byte("{}")).AssertUnauthorized()
}

func TestAnAgentConnectsAndCallsATool(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	if _, err := actions.CreateWorkspace(client.Context(), &user, "Acme"); err != nil {
		t.Fatal(err)
	}

	clientID := registerAgent(t, client)
	client.ActingAs(&user).Get("/oauth/authorize?"+authorizeQuery(client, clientID).Encode()).
		AssertInertia("OAuth/Authorize").
		AssertProp("app.name", "Test Agent").
		AssertProp("local", true)

	back := approve(t, client, &user, clientID, true)
	if back.Host != "127.0.0.1:33418" || back.Query().Get("state") != "xyz" || back.Query().Get("iss") != actions.OAuthIssuer(client.Context()) {
		t.Fatalf("sent back to %s", back)
	}
	tokens := decodeJSON(t, exchange(client, clientID, back.Query().Get("code")).AssertOK().Body)
	if tokens["token_type"] != "Bearer" || tokens["refresh_token"] == nil {
		t.Fatalf("tokens = %v", tokens)
	}

	callTool(client, tokens["access_token"].(string), "list_workspaces").AssertOK().AssertSee(`"name":"Acme"`)
	client.AssertDatabaseCount("oauth_grants", 1)
}

func TestACodeWorksOnce(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	clientID := registerAgent(t, client)
	code := approve(t, client, &user, clientID, true).Query().Get("code")

	exchange(client, clientID, code).AssertOK()
	exchange(client, clientID, code).AssertBadRequest().AssertJSON(map[string]string{
		"error": "invalid_grant", "error_description": "the code is invalid, expired or already used",
	})
}

func TestACodeNeedsItsVerifier(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	clientID := registerAgent(t, client)
	code := approve(t, client, &user, clientID, true).Query().Get("code")

	client.Post("/oauth/token", url.Values{
		"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {code},
		"redirect_uri": {agentRedirect}, "code_verifier": {strings.Repeat("x", 50)},
	}).AssertBadRequest()
	exchange(client, clientID, code).AssertBadRequest()
}

func TestACodeExpires(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	clientID := registerAgent(t, client)
	code := approve(t, client, &user, clientID, true).Query().Get("code")

	client.Travel(11 * time.Minute)
	exchange(client, clientID, code).AssertBadRequest()
}

func TestRefreshTokensRotate(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	clientID, tokens := connectAgent(t, client, &user)
	refresh := func(token string) *webtest.Response {
		return client.Post("/oauth/token", url.Values{
			"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {token},
		})
	}

	fresh := decodeJSON(t, refresh(tokens["refresh_token"].(string)).AssertOK().Body)
	refresh(tokens["refresh_token"].(string)).AssertBadRequest()
	callTool(client, fresh["access_token"].(string), "list_workspaces").AssertOK()
}

func TestAccessTokensExpire(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	_, tokens := connectAgent(t, client, &user)

	client.Travel(61 * time.Minute)
	callTool(client, tokens["access_token"].(string), "list_workspaces").AssertUnauthorized()
}

func TestRevokingARefreshTokenEndsTheGrantsTokens(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	clientID, tokens := connectAgent(t, client, &user)

	client.Post("/oauth/revoke", url.Values{"token": {tokens["refresh_token"].(string)}, "client_id": {clientID}}).AssertOK()
	callTool(client, tokens["access_token"].(string), "list_workspaces").AssertUnauthorized()
	client.Post("/oauth/revoke", url.Values{"token": {"unknown"}}).AssertOK()
}

func TestASuspendedAccountsTokensStop(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	_, tokens := connectAgent(t, client, &user)

	if _, err := db.Table("users").WhereEq("id", user.ID).Update(client.Context(), db.Values{"suspended_at": date.Now(client.Context())}); err != nil {
		t.Fatal(err)
	}
	callTool(client, tokens["access_token"].(string), "list_workspaces").AssertUnauthorized()
}

func TestDenyingSendsTheAgentAnError(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	clientID := registerAgent(t, client)

	back := approve(t, client, &user, clientID, false)
	if back.Query().Get("error") != "access_denied" || back.Query().Get("code") != "" {
		t.Fatalf("sent back to %s", back)
	}
	client.AssertDatabaseEmpty("oauth_grants")
}

func TestConsentNeedsASignIn(t *testing.T) {
	client := tests.New(t)
	clientID := registerAgent(t, client)

	client.Get("/oauth/authorize?" + authorizeQuery(client, clientID).Encode()).AssertRedirect("/login")
}

func TestConsentNeverFollowsAnUnknownRedirect(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	clientID := registerAgent(t, client)

	q := authorizeQuery(client, clientID)
	q.Set("redirect_uri", "https://evil.example/callback")
	client.ActingAs(&user).Get("/oauth/authorize?" + q.Encode()).AssertBadRequest()

	q = authorizeQuery(client, "hcc_unknown")
	client.ActingAs(&user).Get("/oauth/authorize?" + q.Encode()).AssertBadRequest()
}

func TestABadRequestGoesBackToTheAgent(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	clientID := registerAgent(t, client)

	q := authorizeQuery(client, clientID)
	q.Del("code_challenge")
	client.ActingAs(&user).Get("/oauth/authorize?" + q.Encode()).
		AssertRedirectContains("http://127.0.0.1:33418/callback?").
		AssertRedirectContains("error=invalid_request")
}

func TestRegistrationChecksRedirectURIs(t *testing.T) {
	client := tests.New(t)

	for _, uri := range []string{"http://example.com/callback", "https://example.com/cb#frag", "javascript:alert(1)", "relative/path"} {
		client.PostJSON("/oauth/register", map[string]any{"redirect_uris": []string{uri}}).
			AssertBadRequest().
			AssertJSONPath("error", "invalid_redirect_uri")
	}
	client.PostJSON("/oauth/register", map[string]any{
		"redirect_uris": []string{"https://example.com/cb"}, "token_endpoint_auth_method": "client_secret_basic",
	}).AssertBadRequest().AssertJSONPath("error", "invalid_client_metadata")
}

func TestAMetadataDocumentClientConnects(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	clientID := "https://agent.example/oauth/client.json"
	httpclienttest.New(client).Respond("agent.example/oauth/client.json", httpclienttest.JSON(map[string]any{
		"client_id":     clientID,
		"client_name":   "Example Agent",
		"redirect_uris": []string{"http://127.0.0.1/callback"},
	}))

	client.ActingAs(&user).Get("/oauth/authorize?"+authorizeQuery(client, clientID).Encode()).
		AssertInertia("OAuth/Authorize").
		AssertProp("app.name", "Example Agent").
		AssertProp("app.host", "agent.example")

	back := approve(t, client, &user, clientID, true)
	exchange(client, clientID, back.Query().Get("code")).AssertOK()
}

func TestAMetadataDocumentMustNameItsClient(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	clientID := "https://agent.example/oauth/client.json"
	httpclienttest.New(client).Respond("agent.example/*", httpclienttest.JSON(map[string]any{
		"client_id":     "https://other.example/client.json",
		"redirect_uris": []string{"http://127.0.0.1/callback"},
	}))

	client.ActingAs(&user).Get("/oauth/authorize?" + authorizeQuery(client, clientID).Encode()).
		AssertBadRequest().
		AssertInertia("OAuth/Authorize").
		AssertProp("refused", "The app's details can't be used: the app's metadata names another client_id.")
	client.AssertDatabaseEmpty("oauth_clients")
}

func TestConnectedAppsListsAndDisconnects(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	other := client.Create(factories.User)
	_, tokens := connectAgent(t, client, &user)
	grant, err := db.SelectOne[int64](client.Context(), "select id from oauth_grants where user_id = ?", user.ID)
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&user).Get("/account/apps").
		AssertInertia("Account/Apps").
		AssertProp("apps.0.name", "Test Agent").
		AssertProp("mcp", actions.MCPResource(client.Context()))

	client.ActingAs(&other).Delete("/account/apps/" + strconv.FormatInt(grant, 10)).AssertNotFound()
	client.ActingAs(&user).Delete("/account/apps/" + strconv.FormatInt(grant, 10)).AssertRedirect("/account/apps")
	client.AssertDatabaseEmpty("oauth_grants")
	callTool(client, tokens["access_token"].(string), "list_workspaces").AssertUnauthorized()
}
