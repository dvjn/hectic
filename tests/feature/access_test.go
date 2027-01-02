package feature_test

import (
	"errors"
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

// team is a workspace with its creator and another admin, a member, and one
// project the creator made.
type team struct {
	client                 *laraveltest.Client
	workspace              *models.Workspace
	project                *models.Project
	creator, admin, member models.User
	outsider               models.User
	base, at               string
}

func newTeam(t *testing.T) team {
	t.Helper()
	client := tests.New(t)
	ctx := client.Context()
	tm := team{client: client, creator: client.Create(factories.User), admin: client.Create(factories.User),
		member: client.Create(factories.User), outsider: client.Create(factories.User)}
	workspace, err := actions.CreateWorkspace(ctx, &tm.creator, "Team")
	if err != nil {
		t.Fatal(err)
	}
	tm.workspace = workspace
	for user, role := range map[int64]models.WorkspaceRole{tm.admin.ID: models.Admin, tm.member.ID: models.Member} {
		if err := actions.AddMember(ctx, workspace, user, role); err != nil {
			t.Fatal(err)
		}
	}
	tm.project, err = actions.CreateProject(ctx, workspace, &tm.creator, actions.StarterConfig("APP", "App"))
	if err != nil {
		t.Fatal(err)
	}
	tm.base = "/w/" + workspace.Slug
	tm.at = tm.base + "/APP"
	return tm
}

func id(u models.User) string { return strconv.FormatInt(u.ID, 10) }

func (tm team) restrict(t *testing.T) {
	t.Helper()
	tm.client.ActingAs(&tm.creator).Patch(tm.at+"/access", url.Values{"restricted": {"true"}}).AssertValid()
}

func TestOpenProjectsLetMembersEditButNotConfigure(t *testing.T) {
	tm := newTeam(t)
	c := tm.client

	c.ActingAs(&tm.member).Get(tm.at).AssertOK().AssertProp("role", "editor")
	c.ActingAs(&tm.member).Post(tm.at+"/items", url.Values{"type": {"task"}, "title": {"Do it"}}).AssertValid()
	c.AssertDatabaseHas("work_items", db.Values{"project_id": tm.project.ID, "title": "Do it"})
	c.ActingAs(&tm.member).Get(tm.at + "/access").AssertForbidden()
	c.ActingAs(&tm.admin).Get(tm.at).AssertOK().AssertProp("role", "maintainer")
	c.ActingAs(&tm.creator).Get(tm.at).AssertOK().AssertProp("role", "maintainer")
	c.ActingAs(&tm.outsider).Get(tm.at).AssertNotFound()
}

func TestRestrictedProjectsAreHiddenFromOthers(t *testing.T) {
	tm := newTeam(t)
	c := tm.client
	tm.restrict(t)

	c.ActingAs(&tm.member).Get(tm.at).AssertNotFound()
	c.ActingAs(&tm.member).Get(tm.base).AssertOK().AssertInertia("Workspaces/Show")
	c.ActingAs(&tm.admin).Get(tm.at).AssertOK()

	c.ActingAs(&tm.creator).Put(tm.at+"/members/"+id(tm.member), url.Values{"role": {"viewer"}}).AssertValid()
	c.ActingAs(&tm.member).Get(tm.at).AssertOK().AssertProp("role", "viewer")
	c.ActingAs(&tm.member).Post(tm.at+"/items", url.Values{"type": {"task"}, "title": {"Do it"}}).AssertForbidden()

	c.ActingAs(&tm.creator).Delete(tm.at + "/members/" + id(tm.member)).AssertValid()
	c.ActingAs(&tm.member).Get(tm.at).AssertNotFound()
}

func TestOnlyWorkspaceMembersGetProjectRoles(t *testing.T) {
	tm := newTeam(t)

	tm.client.ActingAs(&tm.creator).Put(tm.at+"/members/"+id(tm.outsider), url.Values{"role": {"editor"}}).AssertNotFound()
	tm.client.AssertDatabaseMissing("project_user", db.Values{"user_id": tm.outsider.ID})
}

func TestAdminsManageMembers(t *testing.T) {
	tm := newTeam(t)
	c := tm.client
	settings := tm.base + "/settings"

	c.ActingAs(&tm.member).Get(settings).AssertForbidden()
	c.ActingAs(&tm.admin).Get(settings).AssertOK().AssertInertia("Workspaces/Settings").AssertProp("workspace.role", "admin")

	c.ActingAs(&tm.admin).Post(settings+"/members", url.Values{"email": {"nobody@example.test"}, "role": {"member"}}).AssertInvalid("email")
	c.ActingAs(&tm.admin).Post(settings+"/members", url.Values{"email": {tm.outsider.Email}, "role": {"member"}}).AssertValid()
	c.ActingAs(&tm.outsider).Get(tm.at).AssertOK()

	c.ActingAs(&tm.creator).Put(tm.at+"/members/"+id(tm.member), url.Values{"role": {"viewer"}})
	c.ActingAs(&tm.admin).Delete(settings + "/members/" + id(tm.member)).AssertValid()
	c.AssertDatabaseMissing("user_workspace", db.Values{"user_id": tm.member.ID})
	c.AssertDatabaseMissing("project_user", db.Values{"user_id": tm.member.ID})
}

func TestAnyAdminDeletesTheWorkspaceByItsName(t *testing.T) {
	tm := newTeam(t)
	c := tm.client

	c.ActingAs(&tm.admin).Patch(tm.base, url.Values{"name": {"Renamed"}}).AssertValid()
	c.AssertDatabaseHas("workspaces", db.Values{"id": tm.workspace.ID, "name": "Renamed"})
	c.ActingAs(&tm.member).DeleteJSON(tm.base, map[string]any{"name": "Renamed"}).AssertForbidden()
	c.ActingAs(&tm.admin).DeleteJSON(tm.base, map[string]any{"name": "Team"}).AssertInvalid("name")
	c.ActingAs(&tm.admin).Delete(tm.base).AssertInvalid("name")
	c.AssertDatabaseHas("workspaces", db.Values{"id": tm.workspace.ID})
	c.ActingAs(&tm.admin).DeleteJSON(tm.base, map[string]any{"name": "Renamed"}).AssertRedirect("/")
	c.AssertDatabaseMissing("workspaces", db.Values{"id": tm.workspace.ID})
}

func TestAWorkspaceKeepsItsLastAdmin(t *testing.T) {
	tm := newTeam(t)
	c := tm.client
	settings := tm.base + "/settings/members/"
	last := "A workspace needs an admin. Make someone else admin first."

	c.ActingAs(&tm.creator).Patch(settings+id(tm.admin), url.Values{"role": {"member"}}).AssertValid()
	c.ActingAs(&tm.creator).Delete(tm.base+"/membership").AssertInvalidMessage("leave", last)

	ctx := c.Context()
	if err := actions.ChangeRole(ctx, tm.workspace, tm.creator.ID, models.Member); !errors.Is(err, actions.ErrLastAdmin) {
		t.Fatalf("demoting the last admin: %v", err)
	}
	if err := actions.RemoveMember(ctx, tm.workspace, tm.creator.ID); !errors.Is(err, actions.ErrLastAdmin) {
		t.Fatalf("removing the last admin: %v", err)
	}
	c.AssertDatabaseHas("user_workspace", db.Values{"workspace_id": tm.workspace.ID, "user_id": tm.creator.ID, "role": "admin"})

	c.ActingAs(&tm.creator).Patch(settings+id(tm.member), url.Values{"role": {"admin"}}).AssertValid()
	c.ActingAs(&tm.member).Patch(settings+id(tm.creator), url.Values{"role": {"member"}}).AssertValid()
	c.ActingAs(&tm.creator).Delete(tm.base + "/membership").AssertRedirect("/workspaces")
	c.ActingAs(&tm.member).Delete(tm.base+"/membership").AssertInvalidMessage("leave", last)
	c.AssertDatabaseHas("user_workspace", db.Values{"workspace_id": tm.workspace.ID, "user_id": tm.member.ID, "role": "admin"})
}

func TestTheSidebarListsOnlyProjectsTheUserCanOpen(t *testing.T) {
	tm := newTeam(t)
	if _, err := actions.CreateProject(tm.client.Context(), tm.workspace, &tm.creator, actions.StarterConfig("OPS", "Ops")); err != nil {
		t.Fatal(err)
	}
	tm.restrict(t)

	tm.client.ActingAs(&tm.member).Get(tm.base+"/OPS").AssertOK().AssertProp("projects", []map[string]any{{"key": "OPS", "name": "Ops", "icon": ""}})
}

func TestOnlyMaintainersSeeTheConfig(t *testing.T) {
	tm := newTeam(t)
	c := tm.client
	config := tm.at + "/config"
	source := url.Values{"source": {actions.StarterConfig("APP", "App")}}

	c.ActingAs(&tm.member).Get(tm.at).AssertProp("role", "editor")
	c.ActingAs(&tm.member).Get(config).AssertForbidden()
	c.ActingAs(&tm.member).Put(config, source).AssertForbidden()

	tm.restrict(t)
	c.ActingAs(&tm.creator).Put(tm.at+"/members/"+id(tm.member), url.Values{"role": {"viewer"}}).AssertValid()
	c.ActingAs(&tm.member).Get(tm.at).AssertProp("role", "viewer")
	c.ActingAs(&tm.member).Get(config).AssertForbidden()
	c.ActingAs(&tm.member).Put(config, source).AssertForbidden()
	c.AssertDatabaseMissing("project_configs", db.Values{"project_id": tm.project.ID, "version": 2})

	c.ActingAs(&tm.admin).Get(config).AssertOK().AssertInertia("ProjectConfigs/Edit")
	c.ActingAs(&tm.creator).Get(config).AssertOK().AssertProp("role", "maintainer")
}

func TestAdminsChangeTheirOwnRow(t *testing.T) {
	tm := newTeam(t)
	c := tm.client
	members := tm.base + "/settings/members/"
	last := "A workspace needs an admin. Make someone else admin first."

	c.ActingAs(&tm.admin).Patch(members+id(tm.admin), url.Values{"role": {"member"}}).AssertRedirect(tm.base)
	c.AssertDatabaseHas("user_workspace", db.Values{"workspace_id": tm.workspace.ID, "user_id": tm.admin.ID, "role": "member"})
	c.ActingAs(&tm.admin).Get(tm.base + "/settings").AssertForbidden()

	c.ActingAs(&tm.creator).Patch(members+id(tm.creator), url.Values{"role": {"member"}}).AssertInvalidMessage("role", last)
	c.ActingAs(&tm.creator).Delete(members+id(tm.creator)).AssertInvalidMessage("member", last)
	c.AssertDatabaseHas("user_workspace", db.Values{"workspace_id": tm.workspace.ID, "user_id": tm.creator.ID, "role": "admin"})

	c.ActingAs(&tm.creator).Patch(members+id(tm.admin), url.Values{"role": {"admin"}}).AssertValid()
	c.ActingAs(&tm.creator).Delete(members + id(tm.creator)).AssertRedirect("/workspaces")
	c.AssertDatabaseMissing("user_workspace", db.Values{"workspace_id": tm.workspace.ID, "user_id": tm.creator.ID})
	c.ActingAs(&tm.creator).Get(tm.base).AssertNotFound()
}

func TestARestrictedProjectOffersAndTakesOnlyPeopleWhoCanOpenIt(t *testing.T) {
	k := newKanban(t)
	c := k.client
	ctx := c.Context()
	workspace, err := model.Find[models.Workspace](ctx, k.project.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	member := c.Create(factories.User, named("Zed Member", "zmem"))
	if err := actions.AddMember(ctx, &workspace, member.ID, models.Member); err != nil {
		t.Fatal(err)
	}
	at := "/w/" + workspace.Slug + "/SHOP"
	as := c.ActingAs(k.user)
	assign := func(who models.User) error {
		project, err := model.Find[models.Project](ctx, k.project.ID)
		if err != nil {
			t.Fatal(err)
		}
		_, err = actions.CreateWorkItem(ctx, &project, k.user,
			actions.NewWorkItem{Type: "story", Title: "x", Fields: map[string]any{"assignee": who.ID}})
		return err
	}

	as.Get(at+"?q=zed").ReloadOnly("people").AssertProp("people.0.handle", "zmem")
	as.Patch(at+"/access", url.Values{"restricted": {"true"}}).AssertValid()
	as.Get(at + "?q=zed").ReloadOnly("people").AssertPropMissing("people.0")
	if got := problems(t, assign(member))["fields.assignee"]; got != "must be people who can open this project" {
		t.Fatalf("assigning someone without access: %q", got)
	}

	as.Put(at+"/members/"+id(member), url.Values{"role": {"viewer"}}).AssertValid()
	as.Get(at+"?q=zed").ReloadOnly("people").AssertProp("people.0.handle", "zmem")
	if err := assign(member); err != nil {
		t.Fatalf("assigning a viewer: %v", err)
	}
}
