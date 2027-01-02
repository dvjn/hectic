package feature_test

import (
	"net/http"
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

var onlyPasswords = laraveltest.Env(map[string]string{"EMAIL_CODES_ENABLED": "false"})

func connectIdentity(t *testing.T, client *laraveltest.Client, user models.User, issuer, subject string) *models.UserIdentity {
	t.Helper()
	identity := &models.UserIdentity{UserID: user.ID, Issuer: issuer, Subject: subject}
	if err := model.Create(client.Context(), identity); err != nil {
		t.Fatal(err)
	}
	return identity
}

// withoutPassword is an account that has signed in some other way only.
func withoutPassword(client *laraveltest.Client) models.User {
	return client.Create(factories.User, func(u *models.User) { u.Password = nil })
}

var passwordsOffCodesOn = laraveltest.Env(map[string]string{"PASSWORDS_ENABLED": "false", "EMAIL_CODES_ENABLED": "true"})

func disconnectPath(identity *models.UserIdentity) string {
	return "/account/sso/" + strconv.FormatInt(identity.ID, 10)
}

func TestConnectingTheInstallsSSOToAnAccountWithAnotherEmail(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))
	user := withPasswordAt(t, client, "someone@elsewhere.test", "correct horse")
	as := client.ActingAs(&user)

	as.Get("/account/sign-in").AssertProp("connected", []any{}).AssertProp("available.0.name", "This instance")
	as.Post("/account/sso", nil).AssertInvalid("current_password")
	as.Post("/account/sso", url.Values{"current_password": {"wrong"}}).AssertInvalid("current_password")

	started := as.Post("/account/sso", url.Values{"current_password": {"correct horse"}})
	as.Get(pickAtProvider(t, started, issuer, "priya")).AssertRedirect("/account/sign-in").
		AssertProp("connected.0.name", "This instance").AssertProp("available", []any{})
	client.AssertDatabaseHas("user_identities", db.Values{"user_id": user.ID, "issuer": issuer, "subject": "priya"})
	client.AssertDatabaseMissing("users", db.Values{"email": "priya@example.test"})

	client.Post("/logout", nil)
	client.Get(signInAtProvider(t, client, issuer, "priya")).AssertRedirect("/").AssertAuthenticatedAs(&user)
}

func TestConnectingSSOTakesASignedInAccount(t *testing.T) {
	client := tests.New(t, oidcEnv("https://sso.example.test", "true"))
	client.Create(factories.User)

	client.Get("/account/sign-in").AssertRedirect("/login")
	client.Post("/account/sso", nil).AssertRedirect("/login")
	client.Delete("/account/sso/1").AssertRedirect("/login")
}

func TestConnectingSSOAnotherAccountUsesIsRefused(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))
	owner, user := withoutPassword(client), withoutPassword(client)
	connectIdentity(t, client, owner, issuer, "priya")

	callback := pickAtProvider(t, client.ActingAs(&user).Post("/account/sso", nil), issuer, "priya")
	client.ActingAs(&user).Get(callback).AssertRedirect("/account/sign-in").AssertProp("user.id", user.ID).
		AssertProp("errors.sso", "Another account uses this SSO sign-in. Disconnect it there first.").
		AssertProp("connected", []any{})
	client.AssertDatabaseHas("user_identities", db.Values{"user_id": owner.ID, "subject": "priya"})
}

func TestConnectingSSOAlreadyConnectedChangesNothing(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))
	user := withoutPassword(client)
	identity := connectIdentity(t, client, user, issuer, "priya")

	callback := pickAtProvider(t, client.ActingAs(&user).Post("/account/sso", nil), issuer, "priya")
	client.ActingAs(&user).Get(callback).AssertRedirect("/account/sign-in").AssertPropMissing("errors.sso").
		AssertProp("connected.0.id", identity.ID).AssertPropMissing("connected.1")
}

func TestConnectingSSOStopsWhenTheSessionChangesHands(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))
	user, other := withoutPassword(client), withoutPassword(client)

	callback := pickAtProvider(t, client.ActingAs(&user).Post("/account/sso", nil), issuer, "priya")
	client.ActingAs(&other).Get(callback).AssertRedirect("/account/sign-in").
		AssertProp("errors.sso", "You switched accounts before SSO finished. Try again.")
	client.AssertDatabaseMissing("user_identities", db.Values{"subject": "priya"})
}

func TestCancellingWhileConnectingSSOSaysSoInSettings(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))
	user := withoutPassword(client)

	authorize, err := url.Parse(client.ActingAs(&user).WithoutRedirects().Post("/account/sso", nil).Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&user).Get("/auth/oidc/callback?error=access_denied&state="+url.QueryEscape(authorize.Query().Get("state"))).
		AssertRedirect("/account/sign-in").AssertProp("errors.sso", "SSO didn't finish. Try again.")
}

func TestConnectingSSOThatDoesntAnswerSaysSoInSettings(t *testing.T) {
	client := tests.New(t, oidcEnv("http://127.0.0.1:1", "true"))
	user := withoutPassword(client)

	client.ActingAs(&user).Post("/account/sso", nil).AssertRedirect("/account/sign-in").
		AssertProp("errors.sso", "SSO isn't responding. Try again in a minute.")
}

func TestConnectingAWorkspacesSSOCountsAsSigningInThroughIt(t *testing.T) {
	s := newSSOWorkspace(t, true)
	member := withoutPassword(s.client)
	s.join(t, member, models.Member)
	base := "/w/" + s.workspace.Slug
	as := s.client.ActingAs(&member)
	as.WithoutRedirects().Get(base).AssertRedirectContains("/auth/oidc" + base)

	as.Get("/account/sign-in").
		AssertProp("available.0.name", "Acme").AssertProp("available.0.workspace", s.workspace.Slug)
	started := as.Post("/account/sso", url.Values{"workspace": {s.workspace.Slug}})
	as.Get(pickAtProvider(t, started, s.issuer, "priya")).AssertRedirect("/account/sign-in").
		AssertProp("connected.0.name", "Acme")

	as.WithoutRedirects().Get(base).AssertOK()
	s.client.AssertDatabaseMissing("user_workspace", db.Values{"user_id": member.ID, "sso_signed_in_at": nil})
}

func TestOnlyMembersConnectAWorkspacesSSO(t *testing.T) {
	s := newSSOWorkspace(t, false)
	user := withoutPassword(s.client)
	connect := url.Values{"workspace": {s.workspace.Slug}}
	as := s.client.ActingAs(&user)
	as.Post("/account/sso", connect).AssertNotFound()

	// Someone who leaves on the way isn't let back in.
	s.join(t, user, models.Member)
	callback := pickAtProvider(t, as.Post("/account/sso", connect), s.issuer, "priya")
	if err := actions.RemoveMember(s.client.Context(), s.workspace, user.ID); err != nil {
		t.Fatal(err)
	}
	as.Get(callback).AssertRedirect("/account/sign-in").AssertProp("errors.sso", "You're no longer in Acme.")
	s.client.AssertDatabaseMissing("user_identities", db.Values{"user_id": user.ID})
	s.client.AssertDatabaseMissing("user_workspace", db.Values{"user_id": user.ID})
}

func TestProvidersWithOneIssuerStayOnOfferUntilEachHasAnIdentity(t *testing.T) {
	s := newSSOWorkspace(t, false)
	if err := actions.SaveInstallSSO(s.client.Context(), map[string]string{
		"issuer": s.issuer, "client_id": "hectic", "client_secret": "local-test",
	}); err != nil {
		t.Fatal(err)
	}
	connectIdentity(t, s.client, s.creator, s.issuer, "personal")
	s.client.ActingAs(&s.creator).Get("/account/sign-in").
		AssertProp("connected.0.name", "This instance or Acme").AssertProp("available.1.name", "Acme")

	connectIdentity(t, s.client, s.creator, s.issuer, "work")
	s.client.ActingAs(&s.creator).Get("/account/sign-in").AssertProp("available", []any{})
}

func TestDisconnectingSSOTakesThePassword(t *testing.T) {
	client := tests.New(t, oidcEnv("https://sso.example.test", "true"))
	user := withPassword(t, client, "correct horse")
	other := client.Create(factories.User)
	path := disconnectPath(connectIdentity(t, client, user, "https://sso.example.test", "priya"))

	client.ActingAs(&other).Delete(path).AssertNotFound()
	client.ActingAs(&user).DeleteJSON(path, map[string]string{"current_password": "wrong"}).AssertInvalid("current_password")
	client.AssertDatabaseHas("user_identities", db.Values{"user_id": user.ID})
	client.ActingAs(&user).DeleteJSON(path, map[string]string{"current_password": "correct horse"}).AssertRedirect("/account/sign-in")
	client.AssertDatabaseMissing("user_identities", db.Values{"user_id": user.ID})
}

func TestSSOWhoseProviderIsGoneIsListedByItsIssuer(t *testing.T) {
	client := tests.New(t, passwordsOff)
	user := withoutPassword(client)
	identity := connectIdentity(t, client, user, "https://gone.example.test", "priya")

	client.ActingAs(&user).Get("/account/sign-in").AssertProp("signIn", true).
		AssertProp("connected.0.name", "https://gone.example.test").AssertProp("available", []any{})
	client.ActingAs(&user).Delete(disconnectPath(identity)).AssertValid()
	client.AssertDatabaseMissing("user_identities", db.Values{"user_id": user.ID})
}

func TestTheLastWayInCantBeDisconnected(t *testing.T) {
	const install, gone = "https://sso.example.test", "https://gone.example.test"
	for name, c := range map[string]struct {
		ways    laraveltest.Option
		another string
		refused string
	}{
		"codes go out":                   {ways: laraveltest.Env(nil)},
		"no password":                    {ways: onlyPasswords, refused: "Set a password first, or you can't sign in."},
		"only SSO":                       {ways: onlySSO, refused: "Connect another SSO first, or you can't sign in."},
		"another whose provider is on":   {ways: onlySSO, another: install},
		"another whose provider is gone": {ways: onlySSO, another: gone, refused: "Connect another SSO first, or you can't sign in."},
	} {
		t.Run(name, func(t *testing.T) {
			client := tests.New(t, oidcEnv(install, "true"), c.ways)
			user := withoutPassword(client)
			identity := connectIdentity(t, client, user, install, "priya")
			if c.another != "" {
				connectIdentity(t, client, user, c.another, "alex")
			}

			res := client.ActingAs(&user).Delete(disconnectPath(identity))
			if c.refused == "" {
				res.AssertValid()
				client.AssertDatabaseMissing("user_identities", db.Values{"id": identity.ID})
				return
			}
			res.AssertInvalidMessage("disconnect", c.refused)
			client.AssertDatabaseHas("user_identities", db.Values{"id": identity.ID})
		})
	}
}

func TestAPasswordIsAWayInOnlyWhilePasswordsAreOn(t *testing.T) {
	for name, c := range map[string]struct {
		ways laraveltest.Option
		want int
	}{"on": {onlyPasswords, http.StatusFound}, "off": {onlySSO, http.StatusUnprocessableEntity}} {
		t.Run(name, func(t *testing.T) {
			client := tests.New(t, oidcEnv("https://sso.example.test", "true"), c.ways)
			user := withPassword(t, client, "correct horse")
			identity := connectIdentity(t, client, user, "https://sso.example.test", "priya")
			client.ActingAs(&user).WithoutRedirects().
				DeleteJSON(disconnectPath(identity), map[string]string{"current_password": "correct horse"}).
				AssertStatus(c.want)
		})
	}
}

func TestDisconnectingSSODoesntAskForAPasswordWhilePasswordsAreOff(t *testing.T) {
	client := tests.New(t, oidcEnv("https://sso.example.test", "true"), passwordsOffCodesOn)
	user := withPassword(t, client, "long forgotten")
	identity := connectIdentity(t, client, user, "https://sso.example.test", "priya")

	client.ActingAs(&user).Delete(disconnectPath(identity)).AssertValid()
	client.AssertDatabaseMissing("user_identities", db.Values{"id": identity.ID})
}

func TestAWorkspacesSSOIsAWayInWhileItSignsInTheEmail(t *testing.T) {
	s := newSSOWorkspace(t, false)
	ctx := s.client.Context()
	user := s.client.Create(factories.User, func(u *models.User) { u.Email, u.Password = "priya@example.test", nil })
	connectIdentity(t, s.client, user, s.issuer, "priya")
	identity := connectIdentity(t, s.client, user, "https://gone.example.test", "priya")
	if err := db.Table("instance_settings").Insert(ctx, db.Values{"key": "email_codes.enabled", "value": "false"}); err != nil {
		t.Fatal(err)
	}
	path := disconnectPath(identity)

	// Until the domain is verified, the sign-in page doesn't offer it.
	s.client.ActingAs(&user).Delete(path).AssertInvalid("disconnect")
	s.verify(t)
	s.turn(false, false).AssertValid()
	s.client.ActingAs(&user).Delete(path).AssertInvalid("disconnect")
	s.turn(false, true).AssertValid()
	s.client.ActingAs(&user).Delete(path).AssertValid()
}
