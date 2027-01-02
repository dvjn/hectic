package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/queuetest"

	"app/actions"
	"app/database/factories"
	"app/jobs"
	"app/mails"
	"app/models"
	"app/tests"
)

var passwordsOff = laraveltest.Env(map[string]string{"OIDC_ISSUER": "", "PASSWORDS_ENABLED": "false"})

// sentCode is the last sign-in code emailed to email.
func sentCode(t *testing.T, emails *mailtest.Fake, email string) string {
	t.Helper()
	sent := emails.Sent[mails.SignInCode]()
	for i := len(sent) - 1; i >= 0; i-- {
		if sent[i].Email.HasTo(email) {
			return sent[i].Mailable.Code
		}
	}
	t.Fatalf("no code sent to %s", email)
	return ""
}

func TestSigningInWithACode(t *testing.T) {
	client := tests.New(t, noSSO)
	emails := mailtest.New(client)
	user := withPassword(t, client, "correct horse")

	client.Post("/login/code", url.Values{"email": {user.Email}}).AssertRedirect("/login")
	client.Get("/login").AssertProp("methods.step", "code").AssertProp("methods.email", user.Email)
	code := sentCode(t, emails, user.Email)

	client.Post("/login", url.Values{"email": {user.Email}, "code": {"000000x"}}).
		AssertInvalidMessage("code", "Wrong or expired code.").AssertGuest()
	client.Post("/login", url.Values{"email": {user.Email}, "code": {code}}).
		AssertRedirect("/").AssertAuthenticatedAs(&user)
	client.Post("/logout", nil)

	// A code works once.
	client.Post("/login", url.Values{"email": {user.Email}, "code": {code}}).AssertInvalid("code").AssertGuest()
}

func TestACodeToNoAccountSendsNothingAndLooksTheSame(t *testing.T) {
	client := tests.New(t, noSSO)
	emails := mailtest.New(client)

	client.Post("/login/code", url.Values{"email": {unknown}}).AssertRedirect("/login")
	client.Get("/login").AssertProp("methods.step", "code")
	emails.AssertNothingSent()
}

func TestACodeIsQueuedForAnyEmail(t *testing.T) {
	client := tests.New(t, noSSO)
	queued := queuetest.New(client)
	emails := mailtest.New(client)
	user := client.Create(factories.User)

	for _, email := range []string{user.Email, unknown} {
		client.Post("/login/code", url.Values{"email": {email}}).AssertRedirect("/login")
		queued.AssertPushed(func(job queuetest.Job[jobs.SendSignInCode]) bool { return job.Job.Email == email })
	}
	emails.AssertNothingSent()
}

func TestACodeStopsAfterFiveWrongTries(t *testing.T) {
	client := tests.New(t, noSSO)
	emails := mailtest.New(client)
	user := client.Create(factories.User)

	client.Post("/login/code", url.Values{"email": {user.Email}})
	code := sentCode(t, emails, user.Email)
	for range 4 {
		client.Post("/login", url.Values{"email": {user.Email}, "code": {"bad"}}).AssertInvalid("code")
	}
	// The fifth wrong try uses the code up; the throttle allows it, then counts it.
	client.Post("/login", url.Values{"email": {user.Email}, "code": {"bad"}}).AssertInvalid("code")
	client.Post("/login", url.Values{"email": {user.Email}, "code": {code}}).AssertInvalid("code").AssertGuest()
}

func TestCodesAreThrottled(t *testing.T) {
	client := tests.New(t, noSSO)
	emails := mailtest.New(client)
	user := client.Create(factories.User)

	for range 3 {
		client.Post("/login/code", url.Values{"email": {user.Email}}).AssertRedirect("/login")
	}
	client.Post("/login/code", url.Values{"email": {user.Email}}).AssertInvalid("email")
	emails.AssertSentTimes[mails.SignInCode](3)
}

func TestACodeIsIssuedForTheConsole(t *testing.T) {
	client := tests.New(t, noSSO)
	user := client.Create(factories.User)
	code, err := actions.IssueSignInCode(client.Context(), &user)
	if err != nil {
		t.Fatal(err)
	}
	client.Post("/login", url.Values{"email": {user.Email}, "code": {code}}).AssertAuthenticatedAs(&user)
}

func TestWithPasswordsOffAnEmailGoesStraightToACode(t *testing.T) {
	client := tests.New(t, passwordsOff)
	emails := mailtest.New(client)
	user := withPassword(t, client, "correct horse")

	client.Get("/login").AssertProp("passwords", false)
	client.Post("/login/methods", url.Values{"email": {user.Email}}).AssertRedirect("/login")
	client.Get("/login").AssertProp("methods.step", "code")
	emails.AssertSent(func(m mails.SignInCode, email *mail.Email) bool { return email.HasTo(user.Email) })

	client.Post("/login", url.Values{"email": {user.Email}, "password": {"correct horse"}}).
		AssertInvalidMessage("password", "Passwords are off. Sign in another way.").AssertGuest()
	client.Post("/login/methods/password", nil)
	client.Get("/login").AssertProp("methods.step", "code")
}

func TestWithPasswordsOffNothingSetsOne(t *testing.T) {
	client := tests.New(t, passwordsOff)
	emails := mailtest.New(client)
	admin := client.Create(factories.User, func(u *models.User) { u.IsAdmin = true })
	other := withPassword(t, client, "correct horse")

	client.ActingAs(&admin).Get("/account/sign-in").AssertNotFound().AssertProp("signIn", false)
	client.ActingAs(&admin).Put("/account/password", url.Values{"password": {"new horse!"}}).AssertNotFound()
	client.ActingAs(&admin).Post("/admin/users/"+id(other)+"/password", nil).AssertNotFound()
	client.ActingAs(&admin).Get("/admin/users").AssertProp("passwords", false)

	client.ActingAs(&admin).Post("/admin/users", url.Values{"email": {"new@example.test"}, "name": {"New"}}).
		AssertRedirect("/admin/users")
	client.AssertDatabaseHas("users", db.Values{"email": "new@example.test", "password": nil})
	emails.AssertSent(func(m mails.Invite, email *mail.Email) bool {
		return email.HasTo("new@example.test") && m.By == admin.Name
	})
}

func TestWithPasswordsOffTheFirstAccountHasNone(t *testing.T) {
	client := tests.New(t, passwordsOff)
	client.Post("/accounts", url.Values{"name": {"Priya Shah"}, "email": {"priya@example.test"}}).
		AssertRedirect("/").AssertAuthenticated()
	client.AssertDatabaseHas("users", db.Values{"email": "priya@example.test", "password": nil})
}

func TestAnAdminTurnsPasswordsOff(t *testing.T) {
	client := tests.New(t, noSSO)
	admin := client.Create(factories.User, func(u *models.User) { u.IsAdmin = true })

	client.ActingAs(&admin).Get("/admin/sign-in").AssertOK().
		AssertProp("passwords.enabled", true).AssertProp("passwords.locked", "").AssertProp("mailer", "log")
	client.ActingAs(&admin).Put("/admin/sign-in", url.Values{"passwords": {"false"}, "codes": {"true"}}).AssertRedirect("/admin/sign-in")
	client.Get("/login").AssertProp("passwords", false)
	client.ActingAs(&admin).Get("/account/sign-in").AssertNotFound().AssertProp("signIn", false)

	member := client.Create(factories.User)
	client.ActingAs(&member).Get("/admin/sign-in").AssertForbidden()
}

func TestTheEnvironmentLocksTheWaysToSignIn(t *testing.T) {
	client := tests.New(t, passwordsOff)
	admin := client.Create(factories.User, func(u *models.User) { u.IsAdmin = true })
	client.ActingAs(&admin).Get("/admin/sign-in").
		AssertProp("passwords.locked", "PASSWORDS_ENABLED").AssertProp("codes.locked", "")
	client.ActingAs(&admin).Put("/admin/sign-in", url.Values{"passwords": {"true"}, "codes": {"true"}}).AssertValid()
	client.ActingAs(&admin).Get("/admin/sign-in").AssertProp("passwords.enabled", false)
}

func TestTheEnvironmentLocksEveryWayToSignIn(t *testing.T) {
	client := tests.New(t, oidcEnv("https://sso.example.test", "true"), onlySSO,
		laraveltest.Env(map[string]string{"OIDC_DOMAINS": "example.test", "OIDC_ENABLED": "true"}))
	admin := client.Create(factories.User, func(u *models.User) { u.IsAdmin = true })
	client.ActingAs(&admin).Get("/admin/sign-in").
		AssertProp("codes.locked", "EMAIL_CODES_ENABLED").AssertProp("sso.read_only", true)
	client.ActingAs(&admin).Put("/admin/sign-in", url.Values{"passwords": {"true"}, "codes": {"true"}}).AssertForbidden()
}
