package seeders

import (
	"context"
	"fmt"
	"io/fs"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/dev/mocksso"
	"app/examples"
	"app/models"
)

var All = []laravel.Seeder{
	{Name: "database", Run: database},
}

// database makes a workspace with the example projects, whose members are a
// test user (an admin, signing in with the password "password") and the mock
// SSO provider's people, and a few work items to look at.
func database(ctx context.Context) error {
	password, err := hash.Make(ctx, "password")
	if err != nil {
		return err
	}
	user, err := factories.User.Create(ctx, func(user *models.User) {
		user.Name = "Test User"
		user.Handle = "test"
		user.Email = "test@example.com"
		user.Password = &password
		user.IsAdmin = true
	})
	if err != nil {
		return err
	}

	workspace, err := actions.CreateWorkspace(ctx, &user, "Examples")
	if err != nil {
		return err
	}

	install, err := actions.LoadInstallSSO(ctx)
	if err != nil {
		return err
	}
	issuer := install.Issuer
	people := map[string]*models.User{"test": &user}
	for _, p := range mocksso.People {
		person := models.User{
			Name:            p.Name,
			Handle:          strings.Split(p.Email, "@")[0],
			Email:           p.Email,
			EmailVerifiedAt: new(date.Now(ctx)),
		}
		if err := model.Create(ctx, &person); err != nil {
			return err
		}
		if err := model.Create(ctx, &models.UserIdentity{UserID: person.ID, Issuer: issuer, Subject: p.Subject}); err != nil {
			return err
		}
		if err := model.AttachWith(ctx, workspace, "users", map[int64]db.Values{person.ID: {"role": models.Member}}); err != nil {
			return err
		}
		people[p.Subject] = &person
	}

	files, err := fs.Glob(examples.Configs, "*.lua")
	if err != nil {
		return err
	}
	projects := map[string]*models.Project{}
	for _, file := range files {
		source, err := fs.ReadFile(examples.Configs, file)
		if err != nil {
			return err
		}
		project, err := actions.CreateProject(ctx, workspace, &user, string(source))
		if err != nil {
			return err
		}
		projects[project.Key] = project
	}

	// Each demo seeds its sprints, cycles and releases, moves them to where
	// their dates put them (start), then seeds the work, and may go on from
	// there (then).
	demos := []struct {
		key   string
		boxes []demoWorkItem
		start func(*demo) error
		items []demoWorkItem
		then  func(*demo) error
	}{
		{key: "SHOP", items: shopDemo(ctx)},
		{key: "MOBILE", boxes: mobileSprints, start: mobileStart, items: mobileDemo()},
		{key: "CRM", boxes: crmCycles, items: crmDemo(), then: crmStart},
		{key: "LIB", boxes: libReleases, start: libStart, items: libDemo()},
		{key: "WEB", items: webDemo(ctx)},
	}
	for _, p := range demos {
		d := &demo{ctx: ctx, project: projects[p.key], people: people}
		if err := d.seed(p.boxes, nil); err != nil {
			return err
		}
		for _, step := range []func(*demo) error{p.start, func(d *demo) error { return d.seed(p.items, nil) }, p.then} {
			if step == nil {
				continue
			}
			if err := step(d); err != nil {
				return fmt.Errorf("%s: %w", p.key, err)
			}
		}
	}
	return nil
}
