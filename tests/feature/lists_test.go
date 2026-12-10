package feature_test

import (
	"fmt"
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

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

func TestAdminOpensOnUsers(t *testing.T) {
	client := tests.New(t)
	boss := client.Create(factories.User, admin)
	member := client.Create(factories.User)

	client.ActingAs(&boss).Get("/admin").AssertRedirect("/admin/users")
	client.ActingAs(&member).Get("/admin").AssertRedirect("/admin/users")
	client.ActingAs(&member).Get("/admin/users").AssertForbidden()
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
		AssertProp("projects", []map[string]any{{"key": "OPS", "name": "Ops"}}).
		AssertProp("current", "")
	as.Get("/").AssertRedirect("/w/" + beta.Slug)

	loner := client.Create(factories.User)
	client.ActingAs(&loner).Get("/account").AssertOK().AssertPropMissing("workspace")
}

func TestUserPickersSearchTheWorkspacesMembers(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User, named("Aa User", "aauser"))
	workspace, err := actions.CreateWorkspace(ctx, &user, "Team")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := actions.CreateProject(ctx, workspace, &user, actions.StarterConfig("APP", "App")); err != nil {
		t.Fatal(err)
	}
	needle := client.Create(factories.User, named("Zed Needle", "znd"))
	if err := model.AttachWith(ctx, workspace, "users", map[int64]db.Values{needle.ID: {"role": models.Member}}); err != nil {
		t.Fatal(err)
	}
	client.Create(factories.User, named("Zed Outsider", "zout"))
	at := "/w/" + workspace.Slug + "/APP"

	client.ActingAs(&user).Get(at).AssertOK().AssertPropMissing("people").AssertPropMissing("members")
	client.ActingAs(&user).Get(at+"?q=").ReloadOnly("people").
		AssertProp("people.1.handle", "znd").
		AssertPropMissing("people.2").
		AssertPropMissing("items")
	client.ActingAs(&user).Get(at+"?q=zed").ReloadOnly("people").
		AssertProp("people.0", map[string]any{"id": needle.ID, "handle": "znd", "name": "Zed Needle"}).
		AssertPropMissing("people.1")
	client.ActingAs(&user).Get(at + "?q=znd@example").ReloadOnly("people").AssertPropMissing("people.0")
}
