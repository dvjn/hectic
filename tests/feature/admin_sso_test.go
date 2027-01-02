package feature_test

import (
	"maps"
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/actions"
	"app/database/factories"
	"app/tests"
)

// installEnv is an environment that sets only these of the install's
// provider settings.
func installEnv(set map[string]string) laraveltest.Option {
	env := map[string]string{
		"APP_URL":     "http://localhost:8000",
		"OIDC_ISSUER": "", "OIDC_CLIENT_ID": "", "OIDC_CLIENT_SECRET": "", "OIDC_REDIRECT_URI": "",
		"OIDC_AUTO_PROVISION": "", "OIDC_DOMAINS": "", "OIDC_ENABLED": "",
	}
	maps.Copy(env, set)
	return laraveltest.Env(env)
}

func provider(issuer string, more url.Values) url.Values {
	form := url.Values{
		"issuer": {issuer}, "client_id": {"hectic"}, "client_secret": {"local-test"}, "auto_provision": {"true"},
		"sso": {"true"}, "passwords": {"true"}, "codes": {"true"},
	}
	maps.Copy(form, more)
	return form
}

// stepFor is the sign-in step an email gets, and its single sign-on.
func stepFor(client *laraveltest.Client, email, step string, sso any) {
	client.Post("/login/methods", url.Values{"email": {email}}).AssertRedirect("/login")
	page := client.Get("/login").AssertProp("methods.step", step)
	if sso == nil {
		page.AssertProp("methods.sso", nil)
	} else {
		page.AssertProp("methods.sso.url", sso)
	}
	client.Delete("/login/methods")
}

func TestOnlyInstanceAdminsOpenTheInstallsSSO(t *testing.T) {
	client := tests.New(t, installEnv(nil))
	user := client.Create(factories.User)

	client.Get("/admin/sign-in").AssertRedirect("/login")
	client.ActingAs(&user).Get("/admin/sign-in").AssertForbidden()
	client.ActingAs(&user).Put("/admin/sign-in", provider("https://sso.example.test", nil)).AssertForbidden()
	client.AssertDatabaseEmpty("instance_settings")
}

func TestAProviderSetByTheEnvironmentIsReadOnly(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, installEnv(map[string]string{
		"OIDC_ISSUER": issuer, "OIDC_CLIENT_ID": "hectic", "OIDC_CLIENT_SECRET": "local-test",
		"OIDC_REDIRECT_URI": redirectURI, "OIDC_AUTO_PROVISION": "false", "OIDC_DOMAINS": "Example.test",
		"OIDC_ENABLED": "true",
	}))
	boss := client.Create(factories.User, admin)

	client.ActingAs(&boss).Get("/admin/sign-in").AssertOK().AssertInertia("Admin/SignIn").
		AssertProp("sso.issuer", issuer).
		AssertProp("sso.secret_set", true).
		AssertProp("sso.domains", "example.test").
		AssertProp("sso.auto_provision", false).
		AssertProp("sso.read_only", true).
		AssertProp("sso.enabled", true).
		AssertProp("sso.stored", false).
		AssertProp("sso.locked.issuer", "OIDC_ISSUER").
		AssertProp("sso.locked.client_id", "OIDC_CLIENT_ID").
		AssertProp("sso.locked.client_secret", "OIDC_CLIENT_SECRET").
		AssertProp("sso.locked.redirect_uri", "OIDC_REDIRECT_URI").
		AssertProp("sso.locked.auto_provision", "OIDC_AUTO_PROVISION").
		AssertProp("sso.locked.domains", "OIDC_DOMAINS").
		AssertProp("sso.locked.enabled", "OIDC_ENABLED").
		AssertDontSee("local-test")

	client.ActingAs(&boss).Put("/admin/sign-in", provider("https://other.example.test", nil)).AssertValid()
	client.AssertDatabaseMissing("instance_settings", db.Values{"key": "oidc.issuer"})
}

func TestAnAdminSetsTheInstallsProviderWhileItRuns(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, installEnv(nil))
	boss := client.Create(factories.User, admin)

	client.Get("/login").AssertProp("steps", false)
	client.Get("/auth/oidc").AssertNotFound()
	client.ActingAs(&boss).Get("/admin/sign-in").
		AssertProp("sso.configured", false).AssertProp("sso.read_only", false).AssertProp("sso.secret_set", false).
		AssertProp("sso.redirect_uri", redirectURI).AssertPropMissing("sso.locked.issuer")

	client.ActingAs(&boss).Put("/admin/sign-in", provider(issuer, url.Values{"client_secret": {""}})).
		AssertInvalid("client_secret")
	client.ActingAs(&boss).Put("/admin/sign-in", provider("", nil)).AssertInvalid("issuer")
	client.ActingAs(&boss).Put("/admin/sign-in", provider(issuer, nil)).AssertValid()
	client.ActingAs(&boss).Put("/admin/sign-in", provider(issuer, url.Values{"client_secret": {""}})).AssertValid()

	client.AssertDatabaseHas("instance_settings", db.Values{"key": "oidc.issuer", "value": issuer})
	client.AssertDatabaseMissing("instance_settings", db.Values{"value": "local-test"})
	client.ActingAs(&boss).Get("/admin/sign-in").
		AssertProp("sso.issuer", issuer).AssertProp("sso.configured", true).AssertProp("sso.enabled", true).AssertProp("sso.stored", true).
		AssertProp("sso.secret_set", true).AssertProp("sso.auto_provision", true).
		AssertDontSee("local-test")

	client.Post("/logout", nil)
	client.Get("/login").AssertProp("steps", true)
	stepFor(client, "priya@example.test", "options", "/auth/oidc?login_hint=priya%40example.test")
	callback := signInAtProvider(t, client, issuer, "priya")
	client.Get(callback).AssertRedirect("/").AssertAuthenticated()
	client.AssertDatabaseHas("users", db.Values{"email": "priya@example.test"})
}

func TestTheEnvironmentWinsOverSavedSettings(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, installEnv(map[string]string{"OIDC_ISSUER": issuer, "OIDC_CLIENT_ID": "hectic"}))
	boss := client.Create(factories.User, admin)

	if err := actions.SaveInstallSSO(client.Context(), map[string]string{"issuer": "https://saved.example.test"}); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&boss).Get("/admin/sign-in").
		AssertProp("sso.issuer", issuer).AssertProp("sso.configured", false).AssertProp("sso.read_only", false).
		AssertProp("sso.locked.issuer", "OIDC_ISSUER").AssertProp("sso.locked.client_id", "OIDC_CLIENT_ID").
		AssertPropMissing("sso.locked.client_secret").AssertPropMissing("sso.locked.domains")

	client.ActingAs(&boss).Put("/admin/sign-in", url.Values{
		"passwords": {"true"}, "codes": {"true"}, "sso": {"true"},
		"issuer": {"https://other.example.test"}, "client_id": {"other"}, "client_secret": {"local-test"},
		"auto_provision": {"true"}, "domains": {"@Example.test, corp.test example.test"}, "enabled": {"true"},
	}).AssertValid()
	client.AssertDatabaseMissing("instance_settings", db.Values{"value": "https://other.example.test"})
	client.AssertDatabaseMissing("instance_settings", db.Values{"key": "oidc.client_id"})
	client.ActingAs(&boss).Get("/admin/sign-in").
		AssertProp("sso.issuer", issuer).AssertProp("sso.client_id", "hectic").
		AssertProp("sso.configured", true).AssertProp("sso.domains", "example.test, corp.test")

	client.Post("/logout", nil)
	callback := signInAtProvider(t, client, issuer, "priya")
	client.Get(callback).AssertRedirect("/").AssertAuthenticated()
}

func TestTheInstallsProviderSignsInOnlyItsDomains(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, installEnv(nil))
	boss := client.Create(factories.User, admin)

	client.ActingAs(&boss).Put("/admin/sign-in", provider(issuer, url.Values{"domains": {"not a domain"}})).
		AssertInvalid("domains")
	client.ActingAs(&boss).Put("/admin/sign-in", provider(issuer, nil)).AssertValid()
	client.Post("/logout", nil)
	stepFor(client, "test@example.com", "options", "/auth/oidc?login_hint=test%40example.com")

	client.ActingAs(&boss).Put("/admin/sign-in", provider(issuer, url.Values{"domains": {"corp.test"}})).AssertValid()
	client.Post("/logout", nil)
	client.Get("/login").AssertProp("steps", true)
	stepFor(client, "priya@corp.test", "options", "/auth/oidc?login_hint=priya%40corp.test")
	stepFor(client, "test@example.com", "password", nil)

	callback := signInAtProvider(t, client, issuer, "priya")
	client.Get(callback).AssertRedirect("/login").AssertGuest()
	client.AssertDatabaseMissing("users", db.Values{"email": "priya@example.test"})
}

func TestDomainsFromTheEnvironmentRouteSignIn(t *testing.T) {
	issuer := startMockSSO(t)
	env := oidcEnv(issuer, "true")
	client := tests.New(t, env, laraveltest.Env(map[string]string{"OIDC_DOMAINS": "example.test, corp.test"}))

	stepFor(client, "priya@example.test", "options", "/auth/oidc?login_hint=priya%40example.test")
	stepFor(client, "priya@corp.test", "options", "/auth/oidc?login_hint=priya%40corp.test")
	stepFor(client, "test@example.com", "password", nil)
}

func TestAWorkspacesVerifiedDomainWinsOverTheInstallsDomains(t *testing.T) {
	s := newSSOWorkspace(t, false)
	s.verify(t)
	err := actions.SaveInstallSSO(s.client.Context(), map[string]string{
		"issuer": s.issuer, "client_id": "hectic", "client_secret": "local-test", "domains": "example.test,corp.test",
	})
	if err != nil {
		t.Fatal(err)
	}

	stepFor(s.client, "priya@example.test", "options", "/auth/oidc/w/"+s.workspace.Slug+"?login_hint=priya%40example.test")
	stepFor(s.client, "priya@corp.test", "options", "/auth/oidc?login_hint=priya%40corp.test")
	stepFor(s.client, "priya@elsewhere.test", "password", nil)
}

func TestOnlyInstanceAdminsSwitchTheInstallsSSO(t *testing.T) {
	client := tests.New(t, installEnv(nil))
	user := client.Create(factories.User)
	off := provider("https://sso.example.test", url.Values{"sso": {"false"}})

	client.Put("/admin/sign-in", off).AssertRedirect("/login")
	client.ActingAs(&user).Put("/admin/sign-in", off).AssertForbidden()
	client.AssertDatabaseEmpty("instance_settings")
}

func TestSwitchingTheInstallsSSOOffKeepsItsSettings(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, installEnv(nil))
	boss := client.Create(factories.User, admin)

	client.ActingAs(&boss).Get("/admin/sign-in").AssertProp("sso.configured", false).AssertProp("sso.stored", false)
	client.ActingAs(&boss).Put("/admin/sign-in", provider(issuer, nil)).AssertValid()
	client.AssertDatabaseHas("instance_settings", db.Values{"key": "oidc.enabled", "value": "true"})

	client.ActingAs(&boss).Put("/admin/sign-in", provider("", url.Values{"client_secret": {""}, "sso": {"false"}})).
		AssertValid()
	client.AssertDatabaseHas("instance_settings", db.Values{"key": "oidc.enabled", "value": "false"})
	client.ActingAs(&boss).Get("/admin/sign-in").
		AssertProp("sso.enabled", false).AssertProp("sso.configured", true).
		AssertProp("sso.issuer", issuer).AssertProp("sso.secret_set", true).AssertProp("sso.stored", true)
	client.Post("/logout", nil)
	client.Get("/login").AssertProp("steps", false)
	client.Get("/auth/oidc").AssertNotFound()

	client.ActingAs(&boss).Put("/admin/sign-in", provider(issuer, url.Values{"client_secret": {""}})).AssertValid()
	client.Post("/logout", nil)
	client.Get("/login").AssertProp("steps", true)
	stepFor(client, "priya@example.test", "options", "/auth/oidc?login_hint=priya%40example.test")
}

func TestOIDCEnabledLocksTheSwitch(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, installEnv(map[string]string{
		"OIDC_ISSUER": issuer, "OIDC_CLIENT_ID": "hectic", "OIDC_CLIENT_SECRET": "local-test", "OIDC_ENABLED": "false",
	}))
	boss := client.Create(factories.User, admin)

	client.ActingAs(&boss).Get("/admin/sign-in").
		AssertProp("sso.enabled", false).AssertProp("sso.configured", true).
		AssertProp("sso.locked.enabled", "OIDC_ENABLED").AssertProp("sso.read_only", false)
	client.ActingAs(&boss).Put("/admin/sign-in", provider(issuer, url.Values{"client_secret": {""}})).AssertValid()
	client.AssertDatabaseMissing("instance_settings", db.Values{"key": "oidc.enabled"})
	client.Post("/logout", nil)
	client.Get("/login").AssertProp("steps", false)
}

func TestTheSwitchAloneSavesWhenTheEnvironmentSetsTheProvider(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, installEnv(map[string]string{
		"OIDC_ISSUER": issuer, "OIDC_CLIENT_ID": "hectic", "OIDC_CLIENT_SECRET": "local-test",
		"OIDC_AUTO_PROVISION": "true", "OIDC_DOMAINS": "example.test",
	}))
	boss := client.Create(factories.User, admin)

	client.ActingAs(&boss).Get("/admin/sign-in").AssertProp("sso.read_only", false).AssertProp("sso.enabled", true)
	client.ActingAs(&boss).Put("/admin/sign-in", url.Values{"sso": {"false"}, "passwords": {"true"}, "codes": {"true"}}).AssertValid()
	client.AssertDatabaseHas("instance_settings", db.Values{"key": "oidc.enabled", "value": "false"})
	client.AssertDatabaseMissing("instance_settings", db.Values{"key": "oidc.issuer"})
	client.Post("/logout", nil)
	client.Get("/login").AssertProp("steps", false)
}
