package actions

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/engine"
	"app/models"
	"app/services"
)

// CreateProject creates a project in workspace from its config source. A
// config that doesn't load is an *engine.Error with its problems, and
// nothing is created.
func CreateProject(ctx context.Context, workspace *models.Workspace, by *models.User, source string) (*models.Project, error) {
	cfg, err := services.From(ctx).ConfigEngine.Load(ctx, source, nil)
	if err != nil {
		return nil, err
	}

	project := models.Project{WorkspaceID: workspace.ID}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if err := saveConfig(ctx, &project, by, source, cfg); err != nil {
			return err
		}
		if err := SetProjectRole(ctx, &project, by.ID, models.Maintainer); !errors.Is(err, ErrNotAMember) {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &project, nil
}

// SaveProjectConfig makes source the project's config, as a new version.
// A config that doesn't load is an *engine.Error with its problems, and the
// version in effect stays.
func SaveProjectConfig(ctx context.Context, project *models.Project, by *models.User, source string) error {
	return SaveProjectConfigOver(ctx, project, by, source, 0)
}

// ConfigChanged refuses a save made over a version that is no longer the
// one in effect.
type ConfigChanged struct {
	Over, Current int
}

func (e *ConfigChanged) Error() string {
	return fmt.Sprintf("the config changed since version %d: version %d is in effect now; read it again", e.Over, e.Current)
}

// SaveProjectConfigOver saves source only while version over is still the
// one in effect, so a save never silently replaces one made since it was
// read; over 0 saves regardless.
func SaveProjectConfigOver(ctx context.Context, project *models.Project, by *models.User, source string, over int) error {
	cfg, err := services.From(ctx).ConfigEngine.Load(ctx, source, nil)
	if err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := model.Query[models.Project]().WhereEq("id", project.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if over != 0 && locked.ConfigVersion != over {
			return &ConfigChanged{Over: over, Current: locked.ConfigVersion}
		}
		if err := saveConfig(ctx, &locked, by, source, cfg); err != nil {
			return err
		}
		*project = locked
		return nil
	})
}

// LoadedConfig is the project's config in effect, loaded once per version
// and shared by every caller.
func LoadedConfig(ctx context.Context, project *models.Project) (*engine.ProjectConfig, error) {
	return services.From(ctx).ConfigEngine.Config(ctx, engineKey(project), project.ConfigVersion, func(ctx context.Context) (string, error) {
		config, err := model.Query[models.ProjectConfig]().
			WhereEq("project_id", project.ID).
			WhereEq("version", project.ConfigVersion).
			First(ctx)
		if err != nil {
			return "", fmt.Errorf("project %d config version %d: %w", project.ID, project.ConfigVersion, err)
		}
		return config.Source, nil
	})
}

// Workers are the project's workers for its config in effect.
func Workers(ctx context.Context, project *models.Project) (*engine.Workers, error) {
	cfg, err := LoadedConfig(ctx, project)
	if err != nil {
		return nil, err
	}
	return services.From(ctx).ConfigEngine.Workers(engineKey(project), cfg), nil
}

func saveConfig(ctx context.Context, project *models.Project, by *models.User, source string, cfg *engine.ProjectConfig) error {
	project.Key = cfg.Project.Key
	project.Name = cfg.Project.Name
	project.Icon = cfg.Project.Icon.Name
	project.Color = cfg.Project.Icon.Color
	project.ConfigVersion++

	var err error
	if project.ID == 0 {
		err = model.Create(ctx, project)
	} else {
		err = model.Save(ctx, project)
	}
	if db.IsUniqueViolation(err) {
		return &engine.Error{Problems: []engine.Problem{{
			Path:    "key",
			Message: fmt.Sprintf("another project in this workspace has the key %q", project.Key),
		}}}
	}
	if err != nil {
		return err
	}

	version := models.ProjectConfig{
		ProjectID: project.ID,
		Version:   project.ConfigVersion,
		Source:    source,
		CreatedAt: date.Now(ctx),
	}
	if by != nil {
		version.CreatedBy = &by.ID
	}
	if err := model.Create(ctx, &version); err != nil {
		return err
	}
	if err := rekey(ctx, project, by, cfg.Project); err != nil {
		return err
	}
	return pairUp(ctx, project, by, cfg.Project)
}

func engineKey(project *models.Project) string {
	return strconv.FormatInt(project.ID, 10)
}

// StarterConfig is the config a new project starts with: one type and a
// workflow from To Do to Done.
func StarterConfig(key, name string) string {
	return fmt.Sprintf(`local h = require("hectic")

return h.project {
  key = %q,
  name = %q,
  types = { task = { label = "Task" } },
  workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = { { "todo", label = "To Do" }, { "doing", label = "Doing" }, { "done", label = "Done" } },
      transitions = { { from = "*", to = "*" } },
    },
  },
}
`, key, name)
}
