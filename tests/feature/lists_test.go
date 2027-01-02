package feature_test

import (
	"fmt"
	"net/url"
	"testing"

	"go.laravel.com/laraveltest"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func named(name, handle string) func(*models.User) {
	return func(u *models.User) {
		u.Name, u.Handle, u.Email = name, handle, handle+"@example.test"
	}
}

func TestAdminUsersAreSearchedAndPaged(t *testing.T) {
	client := tests.New(t)
	boss := client.Create(factories.User, admin, named("Aaron Boss", "boss"))
	for i := range 50 {
		client.Create(factories.User, named(fmt.Sprintf("Crowd %02d", i), fmt.Sprintf("crowd%02d", i)))
	}
	client.Create(factories.User, named("Zed Needle", "znd"))
	as := client.ActingAs(&boss)

	as.Get("/admin/users").AssertOK().
		AssertProp("q", "").
		AssertProp("users.total", 52).
		AssertProp("users.per_page", 50).
		AssertProp("users.data.0.handle", "boss").
		AssertProp("users.data.49.handle", "crowd48").
		AssertPropMissing("users.data.50")
	as.Get("/admin/users?page=2").
		AssertProp("users.data.0.handle", "crowd49").
		AssertProp("users.data.1.handle", "znd").
		AssertPropMissing("users.data.2")

	as.Get("/admin/users?q=needle").AssertProp("q", "needle").AssertProp("users.total", 1).AssertProp("users.data.0.handle", "znd")
	as.Get("/admin/users?q=ZND@example").AssertProp("users.total", 1)
	as.Get("/admin/users?q=crowd0").AssertProp("users.total", 10)
	as.Get("/admin/users?q=100%25").AssertProp("users.total", 0)
	next, err := url.Parse(as.Get("/admin/users?q=example.test").Prop[string]("users.next_page_url"))
	if err != nil || next.Query().Get("q") != "example.test" || next.Query().Get("page") != "2" {
		t.Fatalf("next page is %v, want it to keep the search", next)
	}
}

func TestAdminUsersSayWhetherOTPsAreEmailed(t *testing.T) {
	for env, want := range map[string]bool{"true": true, "false": false} {
		client := tests.New(t, laraveltest.Env(map[string]string{"EMAIL_OTP_ENABLED": env}))
		admin := client.Create(factories.User, func(u *models.User) { u.IsAdmin = true })
		client.ActingAs(&admin).Get("/admin/users").AssertOK().AssertProp("codes", want)
	}
}

func TestAdminOpensOnUsers(t *testing.T) {
	client := tests.New(t)
	boss := client.Create(factories.User, admin)
	member := client.Create(factories.User)

	client.ActingAs(&boss).Get("/admin").AssertRedirect("/admin/users")
	client.ActingAs(&member).Get("/admin").AssertRedirect("/admin/users")
	client.ActingAs(&member).Get("/admin/users").AssertForbidden()
}

func TestAdminDomainsAreSearched(t *testing.T) {
	s := newSSOWorkspace(t, false)
	boss := s.client.Create(factories.User, admin)
	as := s.client.ActingAs(&boss)

	as.Get("/admin/domains").AssertProp("claims.total", 1).AssertProp("claims.data.0.domain", "example.test")
	as.Get("/admin/domains?q=EXAMPLE").AssertProp("claims.total", 1)
	as.Get("/admin/domains?q=acme").AssertProp("claims.total", 1)
	as.Get("/admin/domains?q=elsewhere").AssertProp("q", "elsewhere").AssertProp("claims.total", 0)
}

func TestWorkspaceMembersAreSearchedAndPaged(t *testing.T) {
	tm := newTeam(t)
	c := tm.client
	members := tm.base + "/settings/members"

	c.ActingAs(&tm.member).Get(members).AssertForbidden()
	c.ActingAs(&tm.outsider).Get(members).AssertNotFound()
	c.ActingAs(&tm.admin).Get(members).AssertOK().AssertInertia("Workspaces/Members").
		AssertProp("members.total", 3).
		AssertProp("me", tm.admin.ID)
	c.ActingAs(&tm.admin).Get(members+"?q="+url.QueryEscape(tm.member.Email)).
		AssertProp("members.total", 1).
		AssertProp("members.data.0.id", tm.member.ID).
		AssertProp("members.data.0.role", "member")
	c.ActingAs(&tm.admin).Get(members+"?q="+url.QueryEscape(tm.outsider.Email)).AssertProp("members.total", 0)

	for i := range 50 {
		user := c.Create(factories.User, named(fmt.Sprintf("Zz Crowd %02d", i), fmt.Sprintf("zzcrowd%02d", i)))
		if err := actions.AddMember(c.Context(), tm.workspace, user.ID, models.Member); err != nil {
			t.Fatal(err)
		}
	}
	c.ActingAs(&tm.admin).Get(members).AssertProp("members.total", 53).AssertPropMissing("members.data.50")
	c.ActingAs(&tm.admin).Get(members+"?page=2").
		AssertProp("members.data.2.handle", "zzcrowd49").
		AssertPropMissing("members.data.3")
}

func TestWorkspaceSSOShowsTheProviderWithoutItsSecret(t *testing.T) {
	s := newSSOWorkspace(t, true)
	member := s.client.Create(factories.User)
	if err := actions.AddMember(s.client.Context(), s.workspace, member.ID, models.Member); err != nil {
		t.Fatal(err)
	}
	sso := "/w/" + s.workspace.Slug + "/settings/sso"

	s.client.ActingAs(&s.creator).Get(sso).AssertOK().AssertInertia("Workspaces/SSO").
		AssertProp("provider.client_id", "hectic").
		AssertProp("provider.require_sso", true).
		AssertPropMissing("provider.client_secret").
		AssertProp("domains.0.domain", "example.test").
		AssertProp("domains.0.verified", false).
		AssertProp("callback", "http://localhost:8000/auth/oidc/callback")
}

func TestProjectAccessIsSearchedWithRoleHoldersFirst(t *testing.T) {
	tm := newTeam(t)
	c := tm.client
	late := c.Create(factories.User, named("Zz Late", "zzlate"))
	early := c.Create(factories.User, named("Aa Early", "aaearly"))
	for _, user := range []models.User{late, early} {
		if err := actions.AddMember(c.Context(), tm.workspace, user.ID, models.Member); err != nil {
			t.Fatal(err)
		}
	}
	c.ActingAs(&tm.creator).Put(tm.at+"/members/"+id(late), url.Values{"role": {"viewer"}}).AssertValid()

	c.ActingAs(&tm.creator).Get(tm.at+"/access").AssertOK().AssertInertia("Projects/Access").
		AssertProp("members.total", 5).
		AssertProp("members.data.2.handle", "zzlate").
		AssertProp("members.data.2.project", "viewer").
		AssertProp("members.data.3.handle", "aaearly").
		AssertProp("members.data.3.project", nil)
	c.ActingAs(&tm.creator).Get(tm.at+"/access?q=zzla").
		AssertProp("q", "zzla").
		AssertProp("members.total", 1).
		AssertProp("members.data.0.workspace", "member")
	c.ActingAs(&tm.creator).Get(tm.at+"/access?q=zzlate@example").AssertProp("members.total", 0)
}

func TestPeopleListAndSwitchTheirWorkspaces(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	other := client.Create(factories.User)
	for _, name := range []string{"Beta", "Alpha"} {
		if _, err := actions.CreateWorkspace(client.Context(), &user, name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := actions.CreateWorkspace(client.Context(), &other, "Alpine"); err != nil {
		t.Fatal(err)
	}
	as := client.ActingAs(&user)

	as.Get("/workspaces").AssertOK().AssertInertia("Workspaces/Index").
		AssertProp("memberships.total", 2).
		AssertProp("memberships.data.0.name", "Alpha").
		AssertProp("memberships.data.0.role", "admin").
		AssertProp("workspaces.more", false).
		AssertProp("workspaces.items.1.name", "Beta")
	as.Get("/workspaces?q=alp").AssertProp("q", "alp").AssertProp("memberships.total", 1)

	for i := range 19 {
		if _, err := actions.CreateWorkspace(client.Context(), &user, fmt.Sprintf("Crowd %02d", i)); err != nil {
			t.Fatal(err)
		}
	}
	as.Get("/workspaces").
		AssertProp("memberships.total", 21).
		AssertProp("workspaces.more", true).
		AssertProp("workspaces.items.19.name", "Crowd 17").
		AssertPropMissing("workspaces.items.20")
}

func TestPagesOutsideAWorkspaceKeepTheLastOnesSidebar(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	alpha, err := actions.CreateWorkspace(client.Context(), &user, "Alpha")
	if err != nil {
		t.Fatal(err)
	}
	beta, err := actions.CreateWorkspace(client.Context(), &user, "Beta")
	if err != nil {
		t.Fatal(err)
	}
	as := client.ActingAs(&user)

	as.Get("/account").AssertProp("workspace.slug", alpha.Slug)
	as.Get("/w/" + beta.Slug).AssertOK()
	if _, err := actions.CreateProject(client.Context(), beta, &user, actions.StarterConfig("OPS", "Ops")); err != nil {
		t.Fatal(err)
	}
	as.Get("/account").AssertProp("workspace.slug", beta.Slug).AssertProp("workspace.name", "Beta").
		AssertProp("projects", []map[string]any{{"key": "OPS", "name": "Ops", "icon": ""}}).
		AssertProp("current", "")
	as.Get("/").AssertRedirect("/w/" + beta.Slug)

	loner := client.Create(factories.User)
	client.ActingAs(&loner).Get("/account").AssertOK().AssertPropMissing("workspace")
}

func TestUserPickersSearchTheWorkspacesMembers(t *testing.T) {
	tm := newTeam(t)
	c := tm.client
	needle := c.Create(factories.User, named("Zed Needle", "znd"))
	if err := actions.AddMember(c.Context(), tm.workspace, needle.ID, models.Member); err != nil {
		t.Fatal(err)
	}
	c.Create(factories.User, named("Zed Outsider", "zout"))

	c.ActingAs(&tm.member).Get(tm.at).AssertOK().AssertPropMissing("people").AssertPropMissing("members")
	c.ActingAs(&tm.member).Get(tm.at+"?q=").ReloadOnly("people").
		AssertProp("people.3.handle", "znd").
		AssertPropMissing("people.4").
		AssertPropMissing("items")
	c.ActingAs(&tm.member).Get(tm.at+"?q=zed").ReloadOnly("people").
		AssertProp("people.0", map[string]any{"id": needle.ID, "handle": "znd", "name": "Zed Needle"}).
		AssertPropMissing("people.1")
	c.ActingAs(&tm.member).Get(tm.at + "?q=znd@example").ReloadOnly("people").AssertPropMissing("people.0")
}
