package feature_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/dev/mocksso"
	"app/tests"
)

const redirectURI = "http://localhost:8000/auth/oidc/callback"

func TestSSORoutesAreUnavailableWithoutConfiguration(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"OIDC_ISSUER": ""}))

	client.Get("/auth/oidc").AssertNotFound()
	client.Get("/auth/oidc/callback").AssertNotFound()
}

func TestTheCallbackRequiresALoginStartedInTheSameSession(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))

	client.Get("/auth/oidc/callback?code=unused&state=unknown").AssertRedirect("/login").
		AssertProp("errors.sso_failed", "SSO didn't finish. Try again.")
}

func TestAProviderThatDoesntAnswerSendsPeopleBackToSignIn(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	client := tests.New(t, oidcEnv(server.URL, "true"))
	client.Create(factories.User)

	client.Get("/auth/oidc").AssertRedirect("/login").AssertInertia("SignIn").
		AssertProp("errors.sso_failed", "SSO isn't responding. Try again in a minute.")
	client.Get("/login").AssertPropMissing("errors.sso_failed")
}

func TestCancellingAtTheProviderSendsPeopleBackToSignIn(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))

	authorize, err := url.Parse(client.WithoutRedirects().Get("/auth/oidc").Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	client.Get("/auth/oidc/callback?error=access_denied&state="+url.QueryEscape(authorize.Query().Get("state"))).
		AssertRedirect("/login").AssertProp("errors.sso_failed", "SSO didn't finish. Try again.").AssertGuest()
}

func TestSigningInProvisionsAnAccount(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))

	callback := signInAtProvider(t, client, issuer, "priya")

	client.Get(callback).
		AssertRedirect("/").
		AssertAuthenticated().
		AssertOK().
		AssertInertia("Welcome").
		AssertProp("signedInAs", "Priya Shah")
	client.AssertDatabaseHas("users", db.Values{"email": "priya@example.test", "handle": "priya_shah"})
	client.AssertDatabaseHas("user_identities", db.Values{"issuer": issuer, "subject": "priya"})
}

func TestUnknownIdentitiesAreRefusedWithoutAutoProvisioning(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "false"))
	client.Create(factories.User)

	callback := signInAtProvider(t, client, issuer, "alex")

	client.Get(callback).AssertRedirect("/login").AssertGuest().
		AssertProp("errors.sso_failed", "No account here uses this SSO sign-in. Ask an admin.")
	client.AssertDatabaseMissing("users", db.Values{"email": "alex@example.test"})
}

func TestACodeCannotBeUsedTwice(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))

	callback := signInAtProvider(t, client, issuer, "jordan")
	client.Get(callback).AssertRedirect("/")

	client.NewBrowser().Get(callback).AssertRedirect("/login").AssertGuest()
}

func startMockSSO(t *testing.T) string {
	t.Helper()

	server := httptest.NewUnstartedServer(nil)
	issuer := "http://" + server.Listener.Addr().String() + "/hectic"
	handler, err := mocksso.Handler(mocksso.Config{
		Issuer:       issuer,
		ClientID:     "hectic",
		ClientSecret: "local-test",
		RedirectURI:  redirectURI,
	})
	if err != nil {
		t.Fatal(err)
	}
	server.Config.Handler = handler
	server.Start()
	t.Cleanup(server.Close)

	return issuer
}

func oidcEnv(issuer, autoProvision string) laraveltest.Option {
	return laraveltest.Env(map[string]string{
		"OIDC_ISSUER":         issuer,
		"OIDC_CLIENT_ID":      "hectic",
		"OIDC_CLIENT_SECRET":  "local-test",
		"OIDC_REDIRECT_URI":   redirectURI,
		"OIDC_AUTO_PROVISION": autoProvision,
	})
}

var requestIDField = regexp.MustCompile(`name="request_id" value="([^"]+)"`)

// signInAtProvider starts a login, picks the person at the mock provider, and
// returns the app callback path the provider sends the browser back to.
func signInAtProvider(t *testing.T, client *laraveltest.Client, issuer, person string) string {
	t.Helper()
	return signInThrough(t, client, "/auth/oidc", issuer, person)
}

// signInThrough is signInAtProvider for the sign-in that start begins.
func signInThrough(t *testing.T, client *laraveltest.Client, start, issuer, person string) string {
	t.Helper()

	return pickAtProvider(t, client.Get(start), issuer, person)
}

// pickAtProvider is signInAtProvider for a response that goes to the provider.
func pickAtProvider(t *testing.T, started *webtest.Response, issuer, person string) string {
	t.Helper()

	authorize := started.AssertRedirectContains(issuer + "/authorize").Header.Get("Location")
	browser := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	page, err := browser.Get(authorize)
	if err != nil {
		t.Fatal(err)
	}
	defer page.Body.Close()
	raw, err := io.ReadAll(page.Body)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	match := requestIDField.FindStringSubmatch(body)
	if match == nil {
		t.Fatalf("the provider's page has no request ID:\n%s", body)
	}

	chosen, err := browser.PostForm(issuer+"/authorize", url.Values{"request_id": {match[1]}, "person": {person}})
	if err != nil {
		t.Fatal(err)
	}
	chosen.Body.Close()
	location, err := url.Parse(chosen.Header.Get("Location"))
	if err != nil || chosen.StatusCode != http.StatusSeeOther {
		t.Fatalf("the provider answered %d with location %q", chosen.StatusCode, chosen.Header.Get("Location"))
	}

	return location.Path + "?" + location.RawQuery
}
