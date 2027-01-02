// Package mcpserver serves the MCP endpoint: tools an agent calls as the
// person whose access token it holds, with that person's roles.
package mcpserver

import (
	"context"
	"net/http"
	"runtime/debug"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/actions"
	"app/models"
)

const instructions = `Hectic tracks work items in projects, inside workspaces. Start with list_workspaces and list_projects, then get_project to learn a project's types, statuses, transitions, fields and commands: every project defines its own. Work items have keys such as APP-12. Fields that point to people take handles ("@ada"); fields that point to work items take keys. Changes are made as you, with your roles, and the project's rules apply: a refused change says what to fix. A project is configured in Lua: to write a config, read read_config_docs, try it with check_project_config, then create_project, or edit_project_config for a change to an existing one.`

// Handler answers MCP over Streamable HTTP, statelessly: each request
// stands alone, so any server of the install can answer it. Changes made
// through it are marked with the name of the app that holds the token.
func Handler() http.Handler {
	version := "dev"
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		version = info.Main.Version
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "hectic", Version: version}, &mcp.ServerOptions{Instructions: instructions})
	addReadTools(server)
	addWriteTools(server)
	addConfigTools(server)
	addProjectTools(server)

	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		app, err := actions.AppForAccessToken(r.Context(), token)
		if err != nil {
			http.Error(w, "the app couldn't be found", http.StatusInternalServerError)
			return
		}
		h.ServeHTTP(w, r.WithContext(actions.FromApp(r.Context(), app)))
	})
}

type none struct{}

type result = map[string]any

func listWorkspaces(ctx context.Context, _ *mcp.CallToolRequest, _ none) (*mcp.CallToolResult, result, error) {
	found, err := models.WorkspacesOf(models.CurrentUser(ctx).ID).OrderBy("name").Get(ctx)
	if err != nil {
		return nil, nil, err
	}
	list := make([]result, len(found))
	for i, w := range found {
		list[i] = result{"name": w.Name, "slug": w.Slug}
	}
	return nil, result{"workspaces": list}, nil
}
