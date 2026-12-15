package mcpserver

import (
	"context"
	"errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.laravel.com/model"

	"app/actions"
	"app/engine"
	"app/models"
)

func addConfigTools(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_project_config",
		Description: "Get a project's configuration, the Lua source that defines its types, workflows, fields, hooks, jobs, commands and views, with the problems it has if it doesn't load. Needs the maintainer role.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, getProjectConfig)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "save_project_config",
		Description: "Save a project's configuration as a new version, which takes effect for everyone on the project at once. A config that doesn't load is refused with its problems by line, and the version in effect stays. Needs the maintainer role.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: new(true)},
	}, saveProjectConfig)
}

func getProjectConfig(ctx context.Context, _ *mcp.CallToolRequest, in projectIn) (*mcp.CallToolResult, result, error) {
	p, err := findProject(ctx, in.Workspace, in.Project, models.Maintainer, false)
	if err != nil {
		return nil, nil, err
	}
	config, err := model.Query[models.ProjectConfig]().
		WhereEq("project_id", p.project.ID).
		WhereEq("version", p.project.ConfigVersion).
		First(ctx)
	if err != nil {
		return nil, nil, err
	}
	out := result{"version": config.Version, "source": config.Source}
	_, err = actions.LoadedConfig(ctx, p.project)
	var problems *engine.Error
	if errors.As(err, &problems) {
		out["problems"] = problems.Error()
	} else if err != nil {
		return nil, nil, err
	}
	return nil, out, nil
}

type saveConfigIn struct {
	Workspace string `json:"workspace" jsonschema:"the workspace's slug"`
	Project   string `json:"project" jsonschema:"the project's key, such as APP"`
	Source    string `json:"source" jsonschema:"the whole Lua source of the new version"`
}

func saveProjectConfig(ctx context.Context, _ *mcp.CallToolRequest, in saveConfigIn) (*mcp.CallToolResult, result, error) {
	p, err := findProject(ctx, in.Workspace, in.Project, models.Maintainer, false)
	if err != nil {
		return nil, nil, err
	}
	err = actions.SaveProjectConfig(ctx, p.project, models.CurrentUser(ctx), in.Source)
	var problems *engine.Error
	if errors.As(err, &problems) {
		return nil, nil, errors.New("the config doesn't load, so it wasn't saved:\n" + problems.Error())
	}
	if err != nil {
		return nil, nil, err
	}
	return nil, result{"version": p.project.ConfigVersion}, nil
}
