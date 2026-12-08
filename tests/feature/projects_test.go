package feature_test

import (
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/engine"
	"app/examples"
	"app/models"
	"app/tests"
)

func TestProjectsAreCreatedFromTheExampleConfigs(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)
	workspace := client.Create(factories.Workspace)

	var keys []string
	files, _ := fs.Glob(examples.Configs, "*.lua")
	for _, file := range files {
		source, _ := fs.ReadFile(examples.Configs, file)
		project, err := actions.CreateProject(ctx, &workspace, &user, string(source))
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		if project.ConfigVersion != 1 || project.WorkspaceID != workspace.ID {
			t.Fatalf("%s: %+v", file, project)
		}
		client.AssertDatabaseHas("project_configs", db.Values{"project_id": project.ID, "version": 1, "created_by": user.ID})
		keys = append(keys, project.Key)
	}

	slices.Sort(keys)
	if strings.Join(keys, " ") != "CRM LIB MOBILE SHOP WEB" {
		t.Fatalf("keys %v", keys)
	}
}

func TestTheSeederLoadsTheExampleProjects(t *testing.T) {
	client := tests.New(t)

	client.Seed("database")

	client.AssertDatabaseHas("users", db.Values{"handle": "test"})
	client.AssertDatabaseCount("projects", 5)
	client.AssertDatabaseHas("projects", db.Values{"key": "SHOP", "config_version": 1})
	// Sprints, cycles and releases are work items of their own types, keyed and named on their own.
	client.AssertDatabaseHas("work_items", db.Values{"title": "Sprint 1", "prefix": "SPRINT", "number": 1, "status": "done"})
	client.AssertDatabaseHas("work_items", db.Values{"title": "Sprint 2", "prefix": "SPRINT", "number": 2, "status": "active"})
	client.AssertDatabaseHas("work_items", db.Values{"title": "2.1", "prefix": "REL", "status": "shipped"})
	client.AssertDatabaseHas("work_items", db.Values{"title": "2.2", "prefix": "REL", "status": "open"})
	client.AssertDatabaseHas("work_items", db.Values{"title": "Cycle 1", "prefix": "CYCLE", "status": "running"})
	// The CRM cycle started, so the pitch bet on it is being built, scopes and all.
	client.AssertDatabaseHas("work_items", db.Values{"title": "Shared Inbox for Sales Emails", "status": "building"})
	client.AssertDatabaseHas("work_items", db.Values{"title": "Threading by Contact", "status": "downhill"})
	client.AssertDatabaseHas("work_items", db.Values{"title": "Content Freeze", "status": "reached"})
}

func TestABrokenConfigCreatesNothing(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	workspace := client.Create(factories.Workspace)

	_, err := actions.CreateProject(client.Context(), &workspace, &user, "local h = require(\"hectic\")\n\nreturn h.project { key = \"APP\", name = \"App\" }")

	problems := configProblems(t, err)
	if !slices.ContainsFunc(problems, func(p engine.Problem) bool { return p.Path == "types" && p.Line == 3 }) {
		t.Fatalf("problems %v", problems)
	}
	client.AssertDatabaseEmpty("projects")
	client.AssertDatabaseEmpty("project_configs")
}

func TestSavingAConfigAddsAVersion(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)
	project := client.Create(factories.Project)

	err := actions.SaveProjectConfig(ctx, &project, &user, factories.MinimalConfig("OPS", "Operations"))
	if err != nil {
		t.Fatal(err)
	}

	if project.ConfigVersion != 2 || project.Key != "OPS" || project.Name != "Operations" {
		t.Fatalf("project %+v", project)
	}
	client.AssertDatabaseHas("projects", db.Values{"id": project.ID, "key": "OPS", "config_version": 2})
	client.AssertDatabaseCount("project_configs", 2)
}

func TestABrokenConfigKeepsTheVersionInEffect(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)
	project := client.Create(factories.Project)
	key := project.Key

	err := actions.SaveProjectConfig(ctx, &project, &user, factories.MinimalConfig("OPS", "Operations")+"\nlocal x = nil + 1")

	configProblems(t, err)
	if project.ConfigVersion != 1 || project.Key != key {
		t.Fatalf("project %+v", project)
	}
	client.AssertDatabaseHas("projects", db.Values{"id": project.ID, "key": key, "config_version": 1})
	client.AssertDatabaseCount("project_configs", 1)
}

func TestProjectKeysAreUniqueInAWorkspace(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)
	workspace := client.Create(factories.Workspace)
	other := client.Create(factories.Workspace)

	if _, err := actions.CreateProject(ctx, &workspace, &user, factories.MinimalConfig("APP", "App")); err != nil {
		t.Fatal(err)
	}
	_, err := actions.CreateProject(ctx, &workspace, &user, factories.MinimalConfig("APP", "Another App"))
	problems := configProblems(t, err)
	if problems[0].Path != "key" || !strings.Contains(problems[0].Message, `"APP"`) {
		t.Fatalf("problems %v", problems)
	}

	if _, err := actions.CreateProject(ctx, &other, &user, factories.MinimalConfig("APP", "App")); err != nil {
		t.Fatalf("another workspace may use the key: %v", err)
	}
	client.AssertDatabaseCount("projects", 2)
}

func TestTheLoadedConfigIsSharedUntilANewVersion(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)
	project := client.Create(factories.Project)

	first, err := actions.LoadedConfig(ctx, &project)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := actions.LoadedConfig(ctx, &project)
	if again != first || first.Project.Key != project.Key {
		t.Fatal("one version must load once")
	}
	workers, err := actions.Workers(ctx, &project)
	if err != nil {
		t.Fatal(err)
	}

	if err := actions.SaveProjectConfig(ctx, &project, &user, factories.MinimalConfig("OPS", "Operations")); err != nil {
		t.Fatal(err)
	}
	second, _ := actions.LoadedConfig(ctx, &project)
	if second == first || second.Project.Key != "OPS" {
		t.Fatal("a new version must load")
	}
	if fresh, _ := actions.Workers(ctx, &project); fresh == workers {
		t.Fatal("a new version must get new workers")
	}
}

func TestCreatingAWorkspaceMakesItsCreatorAnAdmin(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)

	first, err := actions.CreateWorkspace(ctx, &user, "Acme Labs")
	if err != nil {
		t.Fatal(err)
	}
	second, _ := actions.CreateWorkspace(ctx, &user, "Acme Labs")

	if first.Slug != "acme-labs" || second.Slug != "acme-labs-2" {
		t.Fatalf("slugs %q %q", first.Slug, second.Slug)
	}
	client.AssertDatabaseHas("user_workspace", db.Values{"workspace_id": first.ID, "user_id": user.ID, "role": "admin"})
}

func TestHandlesAreCleanedAndFree(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	client.Create(factories.User, func(u *models.User) { u.Handle = "ana" })

	cases := []struct {
		candidates []string
		want       string
	}{
		{[]string{"Priya.Shah", "priya@example.test"}, "priya_shah"},
		{[]string{"", "jordan.lee@example.test"}, "jordan_lee"},
		{[]string{"Ana"}, "ana2"},
		{[]string{"x", "?"}, "user"},
	}
	for _, c := range cases {
		got, err := actions.FreeHandle(ctx, c.candidates...)
		if err != nil || got != c.want {
			t.Errorf("FreeHandle(%q) = %q, %v; want %q", c.candidates, got, err, c.want)
		}
	}
}

func TestFactoryProjectsLoad(t *testing.T) {
	client := tests.New(t)
	project := client.Create(factories.Project)

	cfg, err := actions.LoadedConfig(client.Context(), &project)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Project.Key != project.Key {
		t.Fatalf("key %q, want %q", cfg.Project.Key, project.Key)
	}

	stored, err := model.Query[models.ProjectConfig]().WhereEq("project_id", project.ID).First(client.Context())
	if err != nil || stored.Version != 1 {
		t.Fatalf("config %+v %v", stored, err)
	}
}

func configProblems(t *testing.T, err error) []engine.Problem {
	t.Helper()
	var problems *engine.Error
	if !errors.As(err, &problems) || len(problems.Problems) == 0 {
		t.Fatalf("want config problems, got %v", err)
	}
	return problems.Problems
}

func TestAConfigThatNoLongerLoadsCanBeFixed(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)
	workspace, err := actions.CreateWorkspace(ctx, &user, "Ops")
	if err != nil {
		t.Fatal(err)
	}
	project, err := actions.CreateProject(ctx, workspace, &user, factories.MinimalConfig("OPS", "Operations"))
	if err != nil {
		t.Fatal(err)
	}
	// A version the engine no longer accepts, as after an upgrade removes a key.
	broken := models.ProjectConfig{ProjectID: project.ID, Version: 2, Source: "local x = nil + 1"}
	if err := model.Create(ctx, &broken); err != nil {
		t.Fatal(err)
	}
	if err := model.Update(ctx, project, db.Values{"config_version": 2}); err != nil {
		t.Fatal(err)
	}

	config := "/w/" + workspace.Slug + "/OPS/config"
	client.ActingAs(&user).Get(config).AssertOK().
		AssertProp("broken", true).AssertProp("source", "local x = nil + 1").AssertProp("problems.0.line", float64(1))
	client.ActingAs(&user).Get("/w/"+workspace.Slug+"/OPS/access").AssertOK().AssertProp("views", []any{})
}

func TestProjectSettingsPagesKeepTheProjectsViewsInTheSidebar(t *testing.T) {
	tm := newTeam(t)

	for _, page := range []string{"/config", "/access"} {
		tm.client.ActingAs(&tm.creator).Get(tm.at+page).AssertOK().AssertProp("views.0.name", "board")
	}
}
