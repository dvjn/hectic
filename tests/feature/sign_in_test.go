package feature_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

var noSSO = laraveltest.Env(map[string]string{"OIDC_ISSUER": ""})

func TestAFreshInstallOffersTheFirstAccount(t *testing.T) {
	client := tests.New(t, noSSO)

	client.Get("/login").AssertOK().AssertInertia("SignIn").
		AssertProp("setup", true).AssertProp("steps", false)

	client.Post("/accounts", url.Values{
		"name":                  {"Priya Shah"},
		"email":                 {"Priya@Example.test"},
		"password":              {"correct horse"},
		"password_confirmation": {"correct horse"},
	}).AssertRedirect("/").AssertAuthenticated()
	client.AssertDatabaseHas("users", db.Values{"email": "priya@example.test", "handle": "priya_shah"})
}

func TestTheFirstAccountCanOnlyBeMadeOnce(t *testing.T) {
	client := tests.New(t, noSSO)
	client.Create(factories.User)

	client.Get("/login").AssertProp("setup", false)
	client.Post("/accounts", url.Values{
		"name":                  {"Mallory"},
		"email":                 {"mallory@example.test"},
		"password":              {"correct horse"},
		"password_confirmation": {"correct horse"},
	}).AssertNotFound().AssertGuest()
}

func TestTheFirstAccountIsNotOfferedWithSSO(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))

	client.Get("/login").AssertProp("setup", true).AssertProp("sso", "/auth/oidc").AssertProp("methods", nil)
	client.Post("/accounts", url.Values{"name": {"Mallory"}}).AssertNotFound()
}

func TestSigningInWithAPassword(t *testing.T) {
	client := tests.New(t, noSSO)
	user := withPassword(t, client, "correct horse")

	client.Post("/login", url.Values{"email": {user.Email}, "password": {"wrong"}}).
		AssertInvalid("password").AssertGuest()
	client.Post("/login", url.Values{"email": {user.Email}, "password": {"correct horse"}}).
		AssertRedirect("/").AssertAuthenticatedAs(&user)

	client.Post("/logout", nil).AssertRedirect("/login").AssertGuest()
}

func TestWrongPasswordsAreThrottled(t *testing.T) {
	client := tests.New(t, noSSO)
	client.Freeze()
	user := withPassword(t, client, "correct horse")

	for range 5 {
		client.Post("/login", url.Values{"email": {user.Email}, "password": {"wrong"}}).AssertInvalid("password")
	}
	client.Post("/login", url.Values{"email": {user.Email}, "password": {"correct horse"}}).
		AssertInvalidMessage("password", "Too many tries. Wait 12 seconds.").AssertGuest()
}

// unknown is an address no account has, to show that what the sign-in page
// answers doesn't tell accounts apart.
const unknown = "nobody@example.test"

func TestAnInstallWithoutSSOSignsInOnOneForm(t *testing.T) {
	client := tests.New(t, noSSO)
	user := withPassword(t, client, "correct horse")

	for _, email := range []string{user.Email, unknown} {
		client.Get("/login").AssertInertia("SignIn").
			AssertProp("setup", false).AssertProp("steps", false).AssertProp("methods", nil)
		client.Post("/login", url.Values{"email": {email}, "password": {"wrong"}}).
			AssertInvalidMessage("password", "Wrong email or password.").AssertGuest()
		client.Post("/login/methods", url.Values{"email": {email}}).AssertRedirect("/login")
	}
}

func TestAnAccountWithoutAPasswordGetsTheSameAnswer(t *testing.T) {
	client := tests.New(t, noSSO)
	user := client.Create(factories.User)

	client.Post("/login", url.Values{"email": {user.Email}, "password": {"correct horse"}}).
		AssertInvalidMessage("password", "Wrong email or password.").AssertGuest()
}

func TestAnEmailWithTheInstallsSSOGetsItsOptions(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))
	withPasswordAt(t, client, "priya@example.test", "correct horse")

	for _, email := range []string{"Priya@Example.test", unknown} {
		hint := "/auth/oidc?login_hint=" + url.QueryEscape(strings.ToLower(email))
		client.Post("/login/methods", url.Values{"email": {email}}).AssertRedirect("/login")
		client.Get("/login").AssertProp("steps", true).
			AssertProp("methods.email", strings.ToLower(email)).
			AssertProp("methods.step", "options").
			AssertProp("methods.sso.url", hint)

		client.Post("/login/methods/password", nil).AssertRedirect("/login")
		client.Get("/login").AssertProp("methods.step", "password").AssertProp("methods.sso.url", hint)
		client.Post("/login", url.Values{"email": {email}, "password": {"wrong"}}).
			AssertInvalidMessage("password", "Wrong email or password.").AssertGuest()
		client.Get("/login").AssertProp("methods.step", "password")

		client.Delete("/login/methods").AssertRedirect("/login")
		client.Get("/login").AssertProp("methods", nil)
	}
}

func TestUsingAPasswordNeedsAnEmailFirst(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))

	client.Post("/login/methods/password", nil).AssertRedirect("/login")
	client.Get("/login").AssertProp("methods", nil)
	client.Post("/login/methods", url.Values{"email": {"not an email"}}).AssertInvalid("email")
}

func TestSigningInWithAPasswordAfterTheOptions(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))
	user := withPassword(t, client, "correct horse")

	client.Post("/login/methods", url.Values{"email": {user.Email}})
	client.Post("/login/methods/password", nil)
	client.Post("/login", url.Values{"email": {user.Email}, "password": {"correct horse"}}).
		AssertRedirect("/").AssertAuthenticatedAs(&user)

	client.Post("/logout", nil)
	client.Get("/login").AssertProp("methods", nil)
}

func TestTheConsoleCreatesAccountsAndResetsPasswords(t *testing.T) {
	client := tests.New(t, noSSO)

	created := client.Command("users:create --name Alex alex@example.test").AssertSuccessful()
	client.AssertDatabaseHas("users", db.Values{"email": "alex@example.test", "name": "Alex"})
	client.Command("users:create alex@example.test").AssertFailed()

	reset := client.Command("users:password alex@example.test").AssertSuccessful()
	client.Command("users:password nobody@example.test").AssertFailed()

	signIn := func(output string) url.Values {
		return url.Values{"email": {"alex@example.test"}, "password": {strings.TrimSpace(output)}}
	}
	client.Post("/login", signIn(created.Stdout)).AssertInvalid("password")
	client.Post("/login", signIn(reset.Stdout)).AssertRedirect("/").AssertAuthenticated()
}

func withPassword(t *testing.T, client *laraveltest.Client, password string) models.User {
	t.Helper()
	return withPasswordAt(t, client, "", password)
}

// withPasswordAt is an account with a password, at an email when one is given.
func withPasswordAt(t *testing.T, client *laraveltest.Client, email, password string, more ...func(*models.User)) models.User {
	t.Helper()
	hashed, err := hash.Make(client.Context(), password)
	if err != nil {
		t.Fatal(err)
	}
	return client.Create(factories.User, func(u *models.User) {
		u.Password = &hashed
		if email != "" {
			u.Email = email
		}
		for _, change := range more {
			change(u)
		}
	})
}
