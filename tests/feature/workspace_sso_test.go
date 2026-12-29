package feature_test

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

// ssoWorkspace is a workspace with its own provider, the mock SSO, which may
// verify example.test.
type ssoWorkspace struct {
	client    *laraveltest.Client
	issuer    string
	workspace *models.Workspace
	creator   models.User
	claim     *models.DomainClaim
	dns       *fakeDNS
}

func newSSOWorkspace(t *testing.T, requireSSO bool) ssoWorkspace {
	t.Helper()
	issuer := startMockSSO(t)
	client := tests.New(t, laraveltest.Env(map[string]string{"OIDC_ISSUER": "", "APP_URL": "http://localhost:8000"}))
	s := ssoWorkspace{client: client, issuer: issuer, creator: client.Create(factories.User), dns: fakeDNSFor(client)}
	workspace, err := actions.CreateWorkspace(client.Context(), &s.creator, "Acme")
	if err != nil {
		t.Fatal(err)
	}
	s.workspace = workspace
	settings := "/w/" + workspace.Slug + "/settings"
	client.ActingAs(&s.creator).Put(settings+"/sso", s.form(requireSSO, true)).AssertValid()
	client.ActingAs(&s.creator).Post(settings+"/domains", url.Values{"domain": {"Example.test"}}).AssertValid()
	claims, err := db.Select[models.DomainClaim](client.Context(), "select * from domain_claims where domain = 'example.test'")
	if err != nil || len(claims) != 1 {
		t.Fatal(err, claims)
	}
	s.claim = &claims[0]
	client.Post("/logout", nil)
	return s
}

func (s ssoWorkspace) verify(t *testing.T) {
	t.Helper()
	s.dns.publish(s.claim)
	if err := actions.VerifyDomain(s.client.Context(), s.claim); err != nil {
		t.Fatal(err)
	}
}

func (s ssoWorkspace) join(t *testing.T, user models.User, role models.WorkspaceRole) {
	t.Helper()
	if err := actions.AddMember(s.client.Context(), s.workspace, user.ID, role); err != nil {
		t.Fatal(err)
	}
}

func TestTheProvidersSecretIsStoredEncrypted(t *testing.T) {
	s := newSSOWorkspace(t, false)

	s.client.AssertDatabaseMissing("identity_providers", db.Values{"client_secret": "local-test"})
	s.client.AssertDatabaseHas("identity_providers", db.Values{"workspace_id": s.workspace.ID, "client_id": "hectic"})
}

func TestEmailsOnAVerifiedDomainGetTheWorkspacesSSOAsAnOption(t *testing.T) {
	s := newSSOWorkspace(t, false)
	withPasswordAt(t, s.client, "priya@example.test", "correct horse")

	s.client.Get("/login").AssertProp("steps", true)
	s.client.Post("/login/methods", url.Values{"email": {"priya@example.test"}}).AssertRedirect("/login")
	s.client.Get("/login").AssertProp("methods.step", "password").AssertProp("methods.sso", nil)

	s.verify(t)
	for _, email := range []string{"Priya@Example.test", unknown} {
		s.client.Post("/login/methods", url.Values{"email": {email}}).AssertRedirect("/login")
		s.client.Get("/login").
			AssertProp("methods.email", strings.ToLower(email)).
			AssertProp("methods.step", "options").
			AssertProp("methods.sso.url", "/auth/oidc/w/"+s.workspace.Slug+"?login_hint="+url.QueryEscape(strings.ToLower(email)))
	}
}

func TestEmailsOnOtherDomainsGoStraightToThePassword(t *testing.T) {
	s := newSSOWorkspace(t, false)
	s.verify(t)
	withPasswordAt(t, s.client, "priya@elsewhere.test", "correct horse")

	for _, email := range []string{"priya@elsewhere.test", "nobody@elsewhere.test"} {
		s.client.Post("/login/methods", url.Values{"email": {email}}).AssertRedirect("/login")
		s.client.Get("/login").AssertProp("steps", true).
			AssertProp("methods.email", email).
			AssertProp("methods.step", "password").
			AssertProp("methods.sso", nil)
		s.client.Post("/login", url.Values{"email": {email}, "password": {"wrong"}}).
			AssertInvalidMessage("password", "Wrong email or password.").AssertGuest()
	}
	s.client.Post("/login", url.Values{"email": {"priya@elsewhere.test"}, "password": {"correct horse"}}).
		AssertAuthenticated()
}

func TestTheWorkspacesSSOMakesAndJoinsAccounts(t *testing.T) {
	s := newSSOWorkspace(t, false)
	s.verify(t)

	callback := signInThrough(t, s.client, "/auth/oidc/w/"+s.workspace.Slug, s.issuer, "priya")
	s.client.Get(callback).AssertRedirect("/w/" + s.workspace.Slug).AssertAuthenticated()

	users, _ := db.Select[models.User](s.client.Context(), "select * from users where email = 'priya@example.test'")
	if len(users) != 1 {
		t.Fatalf("want one account, got %v", users)
	}
	user := users[0]
	s.client.AssertDatabaseHas("user_workspace", db.Values{"workspace_id": s.workspace.ID, "user_id": user.ID, "role": "member"})
	s.client.AssertDatabaseHas("user_identities", db.Values{"user_id": user.ID, "issuer": s.issuer, "subject": "priya"})
	signedIn, err := db.SelectOne[*time.Time](s.client.Context(),
		"select sso_signed_in_at from user_workspace where workspace_id = ? and user_id = ?", s.workspace.ID, user.ID)
	if err != nil || signedIn == nil {
		t.Fatalf("the sign-in wasn't recorded for agents: %v %v", signedIn, err)
	}
}

func TestTheWorkspacesSSOLinksAnExistingAccountByEmail(t *testing.T) {
	s := newSSOWorkspace(t, false)
	s.verify(t)
	existing := s.client.Create(factories.User, func(u *models.User) { u.Email = "alex@example.test" })

	callback := signInThrough(t, s.client, "/auth/oidc/w/"+s.workspace.Slug, s.issuer, "alex")
	s.client.Get(callback).AssertAuthenticatedAs(&existing)
	s.client.AssertDatabaseHas("user_identities", db.Values{"user_id": existing.ID, "subject": "alex"})
	s.client.AssertDatabaseHas("user_workspace", db.Values{"workspace_id": s.workspace.ID, "user_id": existing.ID})
}

func TestTheWorkspacesSSOSpeaksOnlyForVerifiedDomains(t *testing.T) {
	s := newSSOWorkspace(t, false)

	callback := signInThrough(t, s.client, "/auth/oidc/w/"+s.workspace.Slug, s.issuer, "priya")
	s.client.Get(callback).AssertRedirect("/login").AssertGuest()
	s.client.AssertDatabaseMissing("users", db.Values{"email": "priya@example.test"})
}

func TestWorkspacesThatRequireSSOSendPasswordSessionsToIt(t *testing.T) {
	s := newSSOWorkspace(t, true)
	s.verify(t)
	member := withPassword(t, s.client, "correct horse")
	if err := actions.AddMember(s.client.Context(), s.workspace, member.ID, models.Member); err != nil {
		t.Fatal(err)
	}
	base := "/w/" + s.workspace.Slug

	s.client.Post("/login", url.Values{"email": {member.Email}, "password": {"correct horse"}}).AssertAuthenticated()
	s.client.WithoutRedirects().Get(base).AssertRedirectContains("/auth/oidc/w/" + s.workspace.Slug)

	s.client.ActingAs(&s.creator).Get(base).AssertOK()

	// The sign-in page would send someone signed in straight back here.
	if _, err := model.Query[models.IdentityProvider]().WhereEq("workspace_id", s.workspace.ID).
		Update(s.client.Context(), db.Values{"issuer": "http://127.0.0.1:1"}); err != nil {
		t.Fatal(err)
	}
	s.client.ActingAs(&member).Get(base).AssertStatus(http.StatusBadGateway).AssertInertia("Error").
		AssertProp("error.message", "SSO isn't responding. Try again in a minute.").
		AssertProp("retry", "/auth/oidc/w/"+s.workspace.Slug+"?login_hint="+url.QueryEscape(member.Email))
}

func TestWorkspacesThatRequireSSORefuseTheirMembersPasswords(t *testing.T) {
	s := newSSOWorkspace(t, true)
	s.verify(t)
	member := withPasswordAt(t, s.client, "priya@example.test", "correct horse")
	s.join(t, member, models.Member)
	signIn := func(password string) url.Values {
		return url.Values{"email": {member.Email}, "password": {password}}
	}

	s.client.Post("/login", signIn("wrong")).
		AssertInvalidMessage("password", "Wrong email or password.").AssertGuest()
	s.client.Get("/login").AssertProp("methods", nil)
	s.client.Post("/login", signIn("correct horse")).
		AssertInvalidMessage("sso", "Your workspace requires SSO.").AssertGuest()
	s.client.Get("/login").
		AssertProp("methods.email", member.Email).
		AssertProp("methods.step", "password").
		AssertProp("methods.sso.url", "/auth/oidc/w/"+s.workspace.Slug+"?login_hint=priya%40example.test")
}

func TestRequiringSSOLeavesPasswordsToWorkspaceAdminsInstanceAdminsAndOutsiders(t *testing.T) {
	s := newSSOWorkspace(t, true)
	s.verify(t)
	manager := withPasswordAt(t, s.client, "manager@example.test", "correct horse")
	s.join(t, manager, models.Admin)
	boss := withPasswordAt(t, s.client, "boss@example.test", "correct horse", admin)
	s.join(t, boss, models.Member)
	outsider := withPasswordAt(t, s.client, "outsider@example.test", "correct horse")

	for _, user := range []models.User{manager, boss, outsider} {
		s.client.Post("/login", url.Values{"email": {user.Email}, "password": {"correct horse"}}).
			AssertRedirect("/").AssertAuthenticatedAs(&user)
		s.client.Post("/logout", nil)
	}
	s.client.Post("/login", url.Values{"email": {manager.Email}, "password": {"correct horse"}}).AssertAuthenticatedAs(&manager)
	s.client.WithoutRedirects().Get("/w/" + s.workspace.Slug).AssertOK()
}

func TestWorkspacesThatDoNotRequireSSOTakePasswords(t *testing.T) {
	s := newSSOWorkspace(t, false)
	s.verify(t)
	member := withPasswordAt(t, s.client, "priya@example.test", "correct horse")
	s.join(t, member, models.Member)

	s.client.Post("/login", url.Values{"email": {member.Email}, "password": {"correct horse"}}).
		AssertAuthenticatedAs(&member)
}

func TestInstanceAdminsVerifyAndRevokeDomainsByHand(t *testing.T) {
	s := newSSOWorkspace(t, false)
	boss := s.client.Create(factories.User, admin)
	verify := "/admin/domains/" + strconv.FormatInt(s.claim.ID, 10)

	s.client.ActingAs(&s.creator).Post(verify+"/verify", nil).AssertForbidden()
	s.client.ActingAs(&boss).Get("/admin/domains").AssertOK().AssertInertia("Admin/Domains")
	s.client.ActingAs(&boss).Post(verify+"/verify", nil).AssertValid()
	s.client.AssertDatabaseMissing("domain_claims", db.Values{"id": s.claim.ID, "verified_at": nil})
	s.client.ActingAs(&boss).Post(verify+"/revoke", nil).AssertValid()
	s.client.AssertDatabaseHas("domain_claims", db.Values{"id": s.claim.ID, "verified_at": nil})
}

// form is the provider's settings as the SSO page saves them.
func (s ssoWorkspace) form(requireSSO, enabled bool) url.Values {
	return url.Values{
		"issuer": {s.issuer}, "client_id": {"hectic"}, "client_secret": {"local-test"},
		"join_role": {"member"}, "require_sso": {strconv.FormatBool(requireSSO)}, "enabled": {strconv.FormatBool(enabled)},
	}
}

func (s ssoWorkspace) turn(requireSSO, on bool) *webtest.Response {
	return s.client.ActingAs(&s.creator).Put("/w/"+s.workspace.Slug+"/settings/sso", s.form(requireSSO, on))
}

func TestSwitchingTheWorkspacesSSOOffKeepsItsSettingsButStopsSendingPeopleToIt(t *testing.T) {
	s := newSSOWorkspace(t, false)
	s.verify(t)
	page := "/w/" + s.workspace.Slug + "/settings/sso"

	s.client.ActingAs(&s.creator).Get(page).AssertProp("provider.enabled", true)
	s.turn(false, false).AssertValid()
	s.client.AssertDatabaseHas("identity_providers", db.Values{"workspace_id": s.workspace.ID, "enabled": false, "client_id": "hectic"})
	s.client.ActingAs(&s.creator).Get(page).
		AssertProp("provider.enabled", false).AssertProp("provider.issuer", s.issuer)
	s.client.Post("/logout", nil)

	s.client.Get("/login").AssertProp("steps", false)
	s.client.Get("/auth/oidc/w/" + s.workspace.Slug).AssertNotFound()

	s.turn(false, true).AssertValid()
	s.client.Post("/logout", nil)
	stepFor(s.client, "priya@example.test", "options", "/auth/oidc/w/"+s.workspace.Slug+"?login_hint=priya%40example.test")
}

func TestSwitchingTheWorkspacesSSOOffLiftsRequireSSO(t *testing.T) {
	s := newSSOWorkspace(t, true)
	s.verify(t)
	member := withPasswordAt(t, s.client, "priya@example.test", "correct horse")
	s.join(t, member, models.Member)
	outsider := withPassword(t, s.client, "correct horse")
	s.join(t, outsider, models.Member)
	base := "/w/" + s.workspace.Slug

	s.turn(true, false).AssertValid()
	s.client.AssertDatabaseHas("identity_providers", db.Values{"workspace_id": s.workspace.ID, "require_sso": true, "enabled": false})
	s.client.Post("/logout", nil)

	s.client.Post("/login", url.Values{"email": {member.Email}, "password": {"correct horse"}}).
		AssertRedirect("/").AssertAuthenticatedAs(&member)
	s.client.Get(base).AssertOK()
	s.client.Post("/logout", nil)
	s.client.Post("/login", url.Values{"email": {outsider.Email}, "password": {"correct horse"}}).
		AssertAuthenticatedAs(&outsider)
	s.client.WithoutRedirects().Get(base).AssertOK()
}

func TestOnlyWorkspaceAdminsSwitchItsSSO(t *testing.T) {
	s := newSSOWorkspace(t, false)
	member := s.client.Create(factories.User)
	s.join(t, member, models.Member)
	stranger := s.client.Create(factories.User)
	at := "/w/" + s.workspace.Slug + "/settings/sso"

	s.client.ActingAs(&member).Put(at, s.form(false, false)).AssertForbidden()
	s.client.ActingAs(&stranger).Put(at, s.form(false, false)).AssertNotFound()
	s.client.AssertDatabaseHas("identity_providers", db.Values{"workspace_id": s.workspace.ID, "enabled": true})
}

func TestANewProviderIsSavedSwitchedOn(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.User)
	workspace, err := actions.CreateWorkspace(client.Context(), &owner, "Acme")
	if err != nil {
		t.Fatal(err)
	}
	page := "/w/" + workspace.Slug + "/settings/sso"

	client.ActingAs(&owner).Get(page).AssertProp("provider", nil)
	client.ActingAs(&owner).Put(page, url.Values{"enabled": {"true"}, "join_role": {"member"}}).
		AssertInvalid("issuer").AssertInvalid("client_id")
	client.ActingAs(&owner).Put(page, url.Values{
		"issuer": {"https://sso.example.test"}, "client_id": {"hectic"}, "join_role": {"member"}, "enabled": {"true"},
	}).AssertInvalid("client_secret")
	client.ActingAs(&owner).Put(page, url.Values{
		"issuer": {"https://sso.example.test"}, "client_id": {"hectic"}, "client_secret": {"local-test"},
		"join_role": {"member"}, "enabled": {"true"},
	}).AssertValid()
	client.ActingAs(&owner).Get(page).AssertProp("provider.enabled", true)
}
