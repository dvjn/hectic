package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

var onlySSO = laraveltest.Env(map[string]string{"PASSWORDS_ENABLED": "false", "EMAIL_CODES_ENABLED": "false"})

func withEmail(client *laraveltest.Client, email string) models.User {
	return client.Create(factories.User, func(u *models.User) { u.Email = email })
}

func TestWithOnlySSOTheSignInPageGoesStraightToIt(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "false"), onlySSO)
	emails := mailtest.New(client)
	user := withEmail(client, "priya@example.test")

	client.Get("/login").AssertProp("sso", "/auth/oidc").AssertProp("setup", false).
		AssertProp("codes", false).AssertProp("passwords", false)
	client.Post("/login/code", url.Values{"email": {user.Email}}).AssertInvalid("email")
	emails.AssertNothingSent()

	client.Get(signInAtProvider(t, client, issuer, "priya")).AssertRedirect("/").AssertAuthenticatedAs(&user)
}

func TestWithOnlySSOACodeFromTheConsoleStillSignsIn(t *testing.T) {
	client := tests.New(t, oidcEnv("https://sso.example.test", "false"), onlySSO)
	user := client.Create(factories.User)
	code, err := actions.IssueSignInCode(client.Context(), &user)
	if err != nil {
		t.Fatal(err)
	}

	client.Get("/login/code?email=" + url.QueryEscape(user.Email)).AssertRedirect("/login")
	client.Get("/login").AssertProp("methods.step", "code").AssertProp("methods.email", user.Email)
	client.Post("/login", url.Values{"email": {user.Email}, "code": {code}}).AssertAuthenticatedAs(&user)
}

func TestWithOnlySSOAWorkspacesProviderNeedsTheEmail(t *testing.T) {
	s := newSSOWorkspace(t, false)
	s.verify(t)
	ctx := s.client.Context()
	if err := actions.SaveInstallSSO(ctx, map[string]string{
		"issuer": s.issuer, "client_id": "hectic", "client_secret": "local-test", "domains": "covered.test",
	}); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, &models.UserIdentity{UserID: s.creator.ID, Issuer: s.issuer, Subject: "creator"}); err != nil {
		t.Fatal(err)
	}
	if err := actions.SaveSignInMethods(ctx, &s.creator, false, false); err != nil {
		t.Fatal(err)
	}

	s.client.Get("/login").AssertProp("sso", "").AssertProp("steps", true)
	for email, to := range map[string]string{
		"priya@example.test": "/auth/oidc/w/" + s.workspace.Slug + "?login_hint=priya%40example.test",
		"priya@covered.test": "/auth/oidc?login_hint=priya%40covered.test",
	} {
		s.client.Post("/login/methods", url.Values{"email": {email}}).AssertRedirect(to)
	}
	s.client.Post("/login/methods", url.Values{"email": {"priya@elsewhere.test"}}).
		AssertInvalidMessage("email", "SSO isn't set up for this email. Ask an admin.")
}

func TestTurningEverythingButSSOOff(t *testing.T) {
	client := tests.New(t, installEnv(nil))
	admin := client.Create(factories.User, func(u *models.User) { u.IsAdmin = true })
	off := url.Values{"passwords": {"false"}, "codes": {"false"}}
	onlySSO := provider("https://sso.example.test", off)

	client.ActingAs(&admin).Put("/admin/sign-in", off).AssertInvalidMessage("codes", "Keep one way to sign in on.")
	client.ActingAs(&admin).Put("/admin/sign-in", onlySSO).
		AssertInvalidMessage("codes", "Sign in with SSO yourself first, to check that it works.")
	client.AssertDatabaseEmpty("instance_settings")
	client.ActingAs(&admin).Put("/admin/sign-in", provider("https://sso.example.test", nil)).AssertValid()

	identity := &models.UserIdentity{UserID: admin.ID, Issuer: "https://sso.example.test", Subject: "admin"}
	if err := model.Create(client.Context(), identity); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&admin).Put("/admin/sign-in", onlySSO).AssertValid()
	client.ActingAs(&admin).Put("/admin/sign-in", provider("https://sso.example.test", url.Values{
		"passwords": {"false"}, "codes": {"false"}, "sso": {"false"},
	})).AssertInvalidMessage("codes", "Keep one way to sign in on.")
	client.Post("/logout", nil)
	client.Get("/login").AssertProp("sso", "/auth/oidc")

	// With SSO off some other way, such as by the environment, codes are the
	// way back in.
	if err := actions.SaveInstallSSO(client.Context(), map[string]string{"enabled": "false"}); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&admin).Get("/admin/sign-in").AssertProp("fallback", true).AssertProp("codes.enabled", false)
	client.Post("/logout", nil)
	client.Get("/login").AssertProp("sso", "").AssertProp("codes", true)
}

func TestEmailCodesTurnOffWithPasswordsOn(t *testing.T) {
	client := tests.New(t, noSSO)
	admin := client.Create(factories.User, func(u *models.User) { u.IsAdmin = true })
	client.ActingAs(&admin).Put("/admin/sign-in", url.Values{"passwords": {"true"}, "codes": {"false"}}).AssertValid()
	client.Post("/logout", nil)

	client.Get("/login").AssertProp("passwords", true).AssertProp("codes", false)
	client.Post("/login/code", url.Values{"email": {admin.Email}}).AssertInvalid("email")
}

func TestTheFirstAccountComesFromSSOWhenItsSetUp(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "false"))

	client.Get("/login").AssertProp("setup", true).AssertProp("sso", "/auth/oidc")
	client.Get(signInAtProvider(t, client, issuer, "priya")).AssertRedirect("/").AssertAuthenticated()
	client.AssertDatabaseHas("users", db.Values{"email": "priya@example.test", "is_admin": true})
	client.Post("/logout", nil)
	client.Get("/login").AssertProp("setup", false).AssertProp("sso", "")

	// Only the first: nobody else gets an account without auto-provisioning.
	client.Get(signInAtProvider(t, client, issuer, "alex")).AssertRedirect("/login").AssertGuest()
}

func TestTheInstallsSSOLinksAnAccountByItsVerifiedEmail(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "false"))
	user := withEmail(client, "priya@example.test")

	client.Get(signInAtProvider(t, client, issuer, "priya")).AssertRedirect("/").AssertAuthenticatedAs(&user)
	client.AssertDatabaseHas("user_identities", db.Values{"user_id": user.ID, "issuer": issuer, "subject": "priya"})
}

func TestTheInstallsSSODoesntLinkAnAccountAnotherIdentityUses(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))
	user := withEmail(client, "priya@example.test")
	if err := model.Create(client.Context(), &models.UserIdentity{UserID: user.ID, Issuer: issuer, Subject: "someone-before"}); err != nil {
		t.Fatal(err)
	}

	client.Get(signInAtProvider(t, client, issuer, "priya")).AssertRedirect("/login").AssertGuest()
}

func TestTheInstallsSSOLeavesAWorkspacesDomainToItsProvider(t *testing.T) {
	s := newSSOWorkspace(t, false)
	s.verify(t)
	withEmail(s.client, "priya@example.test")
	if err := actions.SaveInstallSSO(s.client.Context(), map[string]string{
		"issuer": s.issuer, "client_id": "hectic", "client_secret": "local-test",
	}); err != nil {
		t.Fatal(err)
	}

	s.client.Get(signInAtProvider(t, s.client, s.issuer, "priya")).AssertRedirect("/login").AssertGuest()
}
