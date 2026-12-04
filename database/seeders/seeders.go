package seeders

import (
	"context"
	"io/fs"

	laravel "go.laravel.com"

	"app/actions"
	"app/database/factories"
	"app/examples"
	"app/models"
)

var All = []laravel.Seeder{
	{Name: "database", Run: database},
}

func database(ctx context.Context) error {
	user, err := factories.User.Create(ctx, func(user *models.User) {
		user.Name = "Test User"
		user.Handle = "test"
		user.Email = "test@example.com"
	})
	if err != nil {
		return err
	}

	workspace, err := actions.CreateWorkspace(ctx, &user, "Examples")
	if err != nil {
		return err
	}

	files, err := fs.Glob(examples.Configs, "*.lua")
	if err != nil {
		return err
	}
	for _, file := range files {
		source, err := fs.ReadFile(examples.Configs, file)
		if err != nil {
			return err
		}
		if _, err := actions.CreateProject(ctx, workspace, &user, string(source)); err != nil {
			return err
		}
	}
	return nil
}
