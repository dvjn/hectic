package actions

import (
	"context"
	"fmt"
	"slices"

	"app/engine"
	"app/models"
)

// RunCommand runs one of the project's commands on a work item, as actor: the
// changes it makes are actor's, each in its own chain. input is the value
// for the command's input field, in the forms storeField reads.
func RunCommand(ctx context.Context, project *models.Project, actor *models.User, item *models.WorkItem, name string, input any) error {
	cfg, err := LoadedConfig(ctx, project)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(cfg.Project.Commands, func(c *engine.Command) bool { return c.Name == name })
	if i < 0 {
		return invalid("command", fmt.Sprintf("no command named %q", name))
	}
	cmd := cfg.Project.Commands[i]
	if cmd.Types != nil && !slices.Contains(cmd.Types, item.Type) {
		return invalid("command", fmt.Sprintf("%s isn't offered for a %s", cmd.Name, item.Type))
	}

	var value any
	if f := cmd.Input; f != nil {
		stored, err := storeField(ctx, project, f, input)
		if err != nil {
			return invalid("input", err.Error())
		}
		if stored == nil && f.Required {
			return invalid("input", "is required")
		}
		if value, err = inputLuaValue(ctx, project, f, stored); err != nil {
			return err
		}
	}

	source := models.ChangeSource{Kind: "command", Name: cmd.Name}
	ctx = sourceCtx(ctx, source)
	r := &hooks{project: project, cfg: cfg, chain: &chain{source: source, actor: actor}}
	v, err := r.value(ctx, item)
	if err != nil {
		return err
	}
	if _, err := r.call(ctx, cmd.Run, true, v, value); err != nil {
		return invalid("change", err.Error())
	}
	return nil
}

// inputLuaValue is a stored value as functions see it: users and work items as
// values rather than ids.
func inputLuaValue(ctx context.Context, project *models.Project, f *engine.Field, stored any) (any, error) {
	if stored == nil {
		return nil, nil
	}
	var users, items []int64
	switch f.Kind {
	case engine.UserKind:
		users = storedIDs(stored)
	case engine.WorkItemKind:
		items = storedIDs(stored)
	}
	r, err := loadRefs(ctx, project, users, items)
	if err != nil {
		return nil, err
	}
	v, _ := fieldValue(f, normalized(map[string]any{"v": stored})["v"], r)
	return v, nil
}
