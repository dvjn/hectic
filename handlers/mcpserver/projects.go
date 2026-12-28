package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/actions"
	"app/docs"
	"app/engine"
	"app/examples"
	"app/handlers/scope"
	"app/models"
	"app/services"
)

func addProjectTools(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "create_project",
		Description: "Create a project in a workspace, from a whole config or, given only a key and name, from the starter config. You maintain the projects you create. Any member of the workspace can create one. Check a config first with check_project_config.",
	}, createProject)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "check_project_config",
		Description: "Load a config without saving it: its problems by line, or the project it defines, described as get_project does. Use it before create_project or save_project_config.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, checkProjectConfig)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "read_config_docs",
		Description: "Read how project configs are written: without a page, the overview and the list of pages and example configs; with one, that page or example.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, readConfigDocs)
}

var projectKey = regexp.MustCompile(`^[A-Za-z]{2,10}$`)

type createProjectIn struct {
	Workspace string `json:"workspace" jsonschema:"the workspace's slug"`
	Source    string `json:"source,omitempty" jsonschema:"the whole Lua config, whose h.project sets the key and name"`
	Key       string `json:"key,omitempty" jsonschema:"without source: the key, 2 to 10 letters, such as APP"`
	Name      string `json:"name,omitempty" jsonschema:"without source: the project's name"`
}

func createProject(ctx context.Context, _ *mcp.CallToolRequest, in createProjectIn) (*mcp.CallToolResult, result, error) {
	workspace, err := findWorkspace(ctx, in.Workspace)
	if err != nil {
		return nil, nil, err
	}
	source := in.Source
	if source == "" {
		name := strings.TrimSpace(in.Name)
		if !projectKey.MatchString(in.Key) || name == "" || len(name) > 80 {
			return nil, nil, errors.New("without source, pass a key of 2 to 10 letters and a name of at most 80 characters")
		}
		source = actions.StarterConfig(strings.ToUpper(in.Key), name)
	}
	project, err := actions.CreateProject(ctx, workspace, models.CurrentUser(ctx), source)
	var problems *engine.Error
	if errors.As(err, &problems) {
		return nil, nil, errors.New("the config doesn't load, so the project wasn't created:\n" + problems.Error())
	}
	if err != nil {
		return nil, nil, err
	}
	return nil, result{"key": project.Key, "name": project.Name, "version": project.ConfigVersion}, nil
}

type checkConfigIn struct {
	Workspace string `json:"workspace" jsonschema:"the workspace's slug"`
	Source    string `json:"source" jsonschema:"the whole Lua config"`
}

func checkProjectConfig(ctx context.Context, _ *mcp.CallToolRequest, in checkConfigIn) (*mcp.CallToolResult, result, error) {
	if _, err := findWorkspace(ctx, in.Workspace); err != nil {
		return nil, nil, err
	}
	cfg, err := services.From(ctx).ConfigEngine.Load(ctx, in.Source, nil)
	var problems *engine.Error
	if errors.As(err, &problems) {
		return nil, result{"loads": false, "problems": problems.Error()}, nil
	}
	if err != nil {
		return nil, nil, err
	}
	out := scope.Schema(cfg.Project)
	out["views"] = views(cfg.Project)
	out["filters"] = filters(cfg.Project)
	out["automations"] = automations(cfg.Project)
	return nil, result{"loads": true, "project": out}, nil
}

type docsIn struct {
	Page string `json:"page,omitempty" jsonschema:"a page such as fields, or an example such as examples/scrum"`
}

func readConfigDocs(_ context.Context, _ *mcp.CallToolRequest, in docsIn) (*mcp.CallToolResult, result, error) {
	if in.Page == "" {
		overview, err := fs.ReadFile(docs.Projects, "projects/README.md")
		if err != nil {
			return nil, nil, err
		}
		return nil, result{"page": string(overview), "pages": pageNames(docs.Projects, "projects/*.md", ".md", ""), "examples": pageNames(examples.Configs, "*.lua", ".lua", "examples/")}, nil
	}

	var page []byte
	var err error
	if name, ok := strings.CutPrefix(in.Page, "examples/"); ok {
		page, err = fs.ReadFile(examples.Configs, strings.TrimSuffix(name, ".lua")+".lua")
	} else {
		page, err = fs.ReadFile(docs.Projects, "projects/"+strings.TrimSuffix(in.Page, ".md")+".md")
	}
	if err != nil {
		return nil, nil, fmt.Errorf("no page %q; read_config_docs without a page lists them", in.Page)
	}
	return nil, result{"page": string(page)}, nil
}

func pageNames(files fs.FS, glob, ext, prefix string) []string {
	matches, _ := fs.Glob(files, glob)
	names := []string{}
	for _, m := range matches {
		name := strings.TrimSuffix(m[strings.LastIndex(m, "/")+1:], ext)
		if name != "README" {
			names = append(names, prefix+name)
		}
	}
	return names
}
