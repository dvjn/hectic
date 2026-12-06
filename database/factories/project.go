package factories

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/factory"
	"go.laravel.com/model"

	"app/actions"
	"app/models"
)

// Project makes a project in a workspace of its own, with the smallest
// config that loads as its first version.
var Project = factory.New(func(fake *factory.Faker) models.Project {
	return models.Project{
		Key:           projectKey(fake.Unique().Number(0, 1_000_000)),
		Name:          fake.Company(),
		ConfigVersion: 1,
	}
}).For("workspace", Workspace).AfterCreating(func(ctx context.Context, project *models.Project) error {
	return model.Create(ctx, &models.ProjectConfig{
		ProjectID: project.ID,
		Version:   project.ConfigVersion,
		Source:    MinimalConfig(project.Key, project.Name),
		CreatedAt: date.Now(ctx),
	})
})

// MinimalConfig is the config new projects start with.
func MinimalConfig(key, name string) string {
	return actions.StarterConfig(key, name)
}

func projectKey(n int) string {
	key := []byte{'P'}
	for {
		key = append(key, byte('A'+n%26))
		n /= 26
		if n == 0 {
			return string(key)
		}
	}
}
