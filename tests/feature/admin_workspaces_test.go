package feature_test

import (
	"fmt"
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestAdminWorkspacesAreSearchedAndPaged(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	boss := client.Create(factories.User, admin, named("Aaron Boss", "boss"))
	olive := client.Create(factories.User, named("Olive Admin", "olive"))
	for i := range 50 {
		if _, err := actions.CreateWorkspace(ctx, &olive, fmt.Sprintf("Crowd %02d", i)); err != nil {
			t.Fatal(err)
		}
	}
	mine, err := actions.CreateWorkspace(ctx, &boss, "Zed Needle")
	if err != nil {
		t.Fatal(err)
	}
	if err := actions.AddMember(ctx, mine, olive.ID, models.Member); err != nil {
		t.Fatal(err)
	}
	as := client.ActingAs(&boss)

	as.Get("/admin/workspaces").AssertOK().
		AssertProp("workspaces.total", 51).
		AssertProp("workspaces.per_page", 50).
		AssertProp("workspaces.data.0.name", "Crowd 00").
		AssertProp("workspaces.data.0.admin", "Olive Admin").
		AssertProp("workspaces.data.0.admins", 1).
		AssertPropMissing("people").
		AssertProp("workspaces.data.0.members", 1).
		AssertProp("workspaces.data.0.sso", "none").
		AssertProp("workspaces.data.0.domains", "").
		AssertProp("workspaces.data.0.role", nil).
		AssertPropMissing("workspaces.data.50")
	as.Get("/admin/workspaces?page=2").
		AssertProp("workspaces.data.0.name", "Zed Needle").
		AssertProp("workspaces.data.0.members", 2).
		AssertProp("workspaces.data.0.role", "admin").
		AssertPropMissing("workspaces.data.1")
	as.Get("/admin/workspaces?q=needle").AssertProp("q", "needle").AssertProp("workspaces.total", 1)
	as.Get("/admin/workspaces?q=olive").AssertProp("workspaces.total", 50)

	client.ActingAs(&olive).Get("/admin/workspaces").AssertForbidden()
}

func TestTheMakeAdminPickerSearchesTheWorkspacesMembers(t *testing.T) {
	tm := newTeam(t)
	c := tm.client
	boss := c.Create(factories.User, admin)
	people := "/admin/workspaces?workspace=" + strconv.FormatInt(tm.workspace.ID, 10)

	c.ActingAs(&boss).Get("/admin/workspaces").AssertPropMissing("people")
	c.ActingAs(&boss).Get(people+"&q="+url.QueryEscape(tm.member.Handle)).ReloadOnly("people").
		AssertProp("people.0.id", tm.member.ID).
		AssertPropMissing("people.1").
		AssertPropMissing("workspaces")
	c.ActingAs(&tm.creator).Get(people).AssertForbidden()
}

func TestAnInstanceAdminMakesAMemberAWorkspaceAdmin(t *testing.T) {
	tm := newTeam(t)
	c := tm.client
	boss := c.Create(factories.User, admin)
	admins := "/admin/workspaces/" + strconv.FormatInt(tm.workspace.ID, 10) + "/admins"
	pick := func(u models.User) url.Values { return url.Values{"user": {id(u)}} }

	c.ActingAs(&tm.creator).Put(admins, pick(tm.member)).AssertForbidden()
	c.ActingAs(&boss).Put(admins, pick(tm.outsider)).AssertInvalid("user")
	c.ActingAs(&boss).Put(admins, url.Values{"user": {"0"}}).AssertInvalid("user")
	c.ActingAs(&boss).Put(admins, nil).AssertInvalid("user")
	c.AssertDatabaseHas("user_workspace", db.Values{"workspace_id": tm.workspace.ID, "user_id": tm.member.ID, "role": models.Member})

	c.ActingAs(&boss).Put(admins, pick(tm.member)).AssertValid()
	c.AssertDatabaseHas("user_workspace", db.Values{"workspace_id": tm.workspace.ID, "user_id": tm.member.ID, "role": models.Admin})
	c.ActingAs(&boss).Get("/admin/workspaces").AssertProp("workspaces.data.0.admins", 3)
	c.AssertDatabaseCount("user_workspace", 3)

	c.ActingAs(&boss).Get(tm.base).AssertNotFound()
}

func TestMembersAndAdminsLeaveAWorkspace(t *testing.T) {
	tm := newTeam(t)
	c := tm.client
	c.ActingAs(&tm.creator).Put(tm.at+"/members/"+id(tm.member), url.Values{"role": {"viewer"}}).AssertValid()

	c.ActingAs(&tm.outsider).Delete(tm.base + "/membership").AssertNotFound()
	c.ActingAs(&tm.member).Delete(tm.base + "/membership").AssertRedirect("/workspaces")
	c.AssertDatabaseMissing("user_workspace", db.Values{"workspace_id": tm.workspace.ID, "user_id": tm.member.ID})
	c.AssertDatabaseMissing("project_user", db.Values{"user_id": tm.member.ID})
	c.ActingAs(&tm.member).Get(tm.base).AssertNotFound()
	c.ActingAs(&tm.admin).Delete(tm.base + "/membership").AssertRedirect("/workspaces")
	c.AssertDatabaseCount("user_workspace", 1)
	c.ActingAs(&tm.creator).Delete(tm.base + "/membership").AssertInvalid("leave")
}

func TestAdminWorkspacesShowSignInAndWorkspacesWithoutAnAdmin(t *testing.T) {
	tm := newTeam(t)
	c := tm.client
	ctx := c.Context()
	boss := c.Create(factories.User, admin)
	if err := db.Table("identity_providers").Insert(ctx, db.Values{
		"workspace_id": tm.workspace.ID, "issuer": "https://id.example.test", "client_id": "hectic", "client_secret": "x",
	}); err != nil {
		t.Fatal(err)
	}
	for _, domain := range []string{"b.example.test", "a.example.test", "pending.example.test"} {
		claim, err := actions.ClaimDomain(ctx, tm.workspace, domain)
		if err != nil {
			t.Fatal(err)
		}
		if domain != "pending.example.test" {
			if err := actions.VerifyDomainByHand(ctx, claim); err != nil {
				t.Fatal(err)
			}
		}
	}
	as := c.ActingAs(&boss)
	as.Get("/admin/workspaces").
		AssertProp("workspaces.data.0.sso", "on").
		AssertProp("workspaces.data.0.domains", "a.example.test, b.example.test")
	if _, err := db.Table("identity_providers").WhereEq("workspace_id", tm.workspace.ID).Update(ctx, db.Values{"enabled": false}); err != nil {
		t.Fatal(err)
	}
	as.Get("/admin/workspaces").AssertProp("workspaces.data.0.sso", "off")

	if _, err := db.Table("user_workspace").WhereEq("workspace_id", tm.workspace.ID).WhereEq("role", models.Admin).Delete(ctx); err != nil {
		t.Fatal(err)
	}
	as.Get("/admin/workspaces").
		AssertProp("workspaces.total", 1).
		AssertProp("workspaces.data.0.admins", 0).
		AssertProp("workspaces.data.0.admin", "")
	as.Put("/admin/workspaces/"+strconv.FormatInt(tm.workspace.ID, 10)+"/admins", url.Values{"user": {id(tm.member)}}).AssertValid()
	c.AssertDatabaseHas("user_workspace", db.Values{"workspace_id": tm.workspace.ID, "user_id": tm.member.ID, "role": models.Admin})
}
