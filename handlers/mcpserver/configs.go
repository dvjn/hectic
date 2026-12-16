package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"strings"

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
		Name:        "edit_project_config",
		Description: "Change part of a project's configuration: replace text in the version you read, and save the result as a new version, which takes effect for everyone on the project at once. Prefer it to save_project_config for small changes. Each old text must appear exactly once. Nothing is saved when a replacement doesn't match, the result doesn't load, or the config changed since that version. Needs the maintainer role.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: new(true)},
	}, editProjectConfig)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "save_project_config",
		Description: "Save a project's whole configuration as a new version, which takes effect for everyone on the project at once. A config that doesn't load is refused with its problems by line, and so is a save over a version that is no longer in effect; the version in effect stays. Needs the maintainer role.",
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
	Version   int    `json:"version" jsonschema:"the version get_project_config returned, which this one replaces"`
	Source    string `json:"source" jsonschema:"the whole Lua source of the new version"`
}

func saveProjectConfig(ctx context.Context, _ *mcp.CallToolRequest, in saveConfigIn) (*mcp.CallToolResult, result, error) {
	p, err := findProject(ctx, in.Workspace, in.Project, models.Maintainer, false)
	if err != nil {
		return nil, nil, err
	}
	return p.saveConfig(ctx, in.Source, in.Version)
}

type configEdit struct {
	Old string `json:"old" jsonschema:"text in the config, appearing exactly once"`
	New string `json:"new" jsonschema:"what replaces it; empty removes it"`
}

type editConfigIn struct {
	Workspace string       `json:"workspace" jsonschema:"the workspace's slug"`
	Project   string       `json:"project" jsonschema:"the project's key, such as APP"`
	Version   int          `json:"version" jsonschema:"the version get_project_config returned, which the edits apply to"`
	Edits     []configEdit `json:"edits" jsonschema:"replacements, applied in order"`
}

func editProjectConfig(ctx context.Context, _ *mcp.CallToolRequest, in editConfigIn) (*mcp.CallToolResult, result, error) {
	p, err := findProject(ctx, in.Workspace, in.Project, models.Maintainer, false)
	if err != nil {
		return nil, nil, err
	}
	if len(in.Edits) == 0 {
		return nil, nil, errors.New("pass at least one edit")
	}
	if in.Version != p.project.ConfigVersion {
		return nil, nil, &actions.ConfigChanged{Over: in.Version, Current: p.project.ConfigVersion}
	}
	config, err := model.Query[models.ProjectConfig]().
		WhereEq("project_id", p.project.ID).
		WhereEq("version", in.Version).
		First(ctx)
	if err != nil {
		return nil, nil, err
	}
	source := config.Source
	for i, e := range in.Edits {
		switch n := strings.Count(source, e.Old); {
		case e.Old == "":
			return nil, nil, fmt.Errorf("edit %d: old is empty", i+1)
		case n == 0:
			return nil, nil, fmt.Errorf("edit %d: its old text isn't in the config; nothing was saved", i+1)
		case n > 1:
			return nil, nil, fmt.Errorf("edit %d: its old text appears %d times; include more of the lines around it. Nothing was saved", i+1, n)
		}
		source = strings.Replace(source, e.Old, e.New, 1)
	}
	return p.saveConfig(ctx, source, in.Version)
}

func (p *place) saveConfig(ctx context.Context, source string, over int) (*mcp.CallToolResult, result, error) {
	if over <= 0 {
		return nil, nil, errors.New("pass the version get_project_config returned")
	}
	err := actions.SaveProjectConfigOver(ctx, p.project, models.CurrentUser(ctx), source, over)
	var problems *engine.Error
	if errors.As(err, &problems) {
		return nil, nil, errors.New("the config doesn't load, so it wasn't saved:\n" + problems.Error())
	}
	if err != nil {
		return nil, nil, err
	}
	return nil, result{"version": p.project.ConfigVersion}, nil
}
