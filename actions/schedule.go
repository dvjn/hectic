package actions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/engine"
	"app/models"
)

// RunSchedule runs every project's scheduled jobs that have come due. Each
// runs once, however late.
func RunSchedule(ctx context.Context) error {
	projects, err := model.Query[models.Project]().OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for i := range projects {
		if err := runProjectSchedule(ctx, &projects[i]); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", projects[i].Key, err))
		}
	}
	return errors.Join(errs...)
}

func runProjectSchedule(ctx context.Context, project *models.Project) error {
	cfg, err := LoadedConfig(ctx, project)
	if err != nil {
		// A config that doesn't load runs nothing until it's fixed.
		return nil
	}
	return runJobs(ctx, project, cfg)
}

// sourceCtx is for changes made by a job, a command or time passing: each
// starts its own chain, from source.
func sourceCtx(ctx context.Context, source models.ChangeSource) context.Context {
	return context.WithValue(ctx, chainKey{}, &chain{source: source})
}

// runJobs runs each of the project's jobs whose time has come since it last
// ran. A job seen for the first time starts counting from now.
func runJobs(ctx context.Context, project *models.Project, cfg *engine.ProjectConfig) error {
	now := date.Now(ctx)
	var errs []error
	for _, job := range cfg.Project.Jobs {
		key := string(job.Fn)
		run, err := model.Query[models.JobRun]().WhereEq("project_id", project.ID).WhereEq("job", key).First(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			run = models.JobRun{ProjectID: project.ID, Job: key, RanAt: now}
			if err := model.Create(ctx, &run); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if job.When.Next(run.RanAt).After(now) {
			continue
		}
		// Claimed only if no other scheduler moved ran_at since it was read,
		// so a job comes due once however many schedulers run.
		claimed, err := db.Table("job_runs").WhereEq("id", run.ID).WhereEq("ran_at", run.RanAt).Update(ctx, db.Values{"ran_at": now})
		if err != nil {
			return err
		}
		if claimed == 0 {
			continue
		}
		if err := RunJob(ctx, project, cfg, job); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", job.Name, err))
		}
	}
	return errors.Join(errs...)
}

// RunJob runs a scheduled job now. Each change it makes starts its own
// chain, with no actor.
func RunJob(ctx context.Context, project *models.Project, cfg *engine.ProjectConfig, job *engine.Job) error {
	source := models.ChangeSource{Kind: "job", Name: job.Name}
	ctx = sourceCtx(ctx, source)
	r := &hooks{project: project, cfg: cfg, chain: &chain{source: source}}
	_, err := r.call(ctx, job.Fn, true)
	return err
}
