// Package mcpserver serves the MCP endpoint: tools an agent calls as the
// person whose access token it holds.
package mcpserver

import (
	"context"
	"net/http"
	"runtime/debug"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/models"
)

// Handler answers MCP over Streamable HTTP, statelessly: each request
// stands alone, so any server of the install can answer it.
func Handler() http.Handler {
	version := "dev"
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		version = info.Main.Version
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "hectic", Version: version}, nil)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_workspaces",
		Description: "List the workspaces you belong to.",
	}, listWorkspaces)

	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
	})
}

type workspace struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type workspaces struct {
	Workspaces []workspace `json:"workspaces"`
}

func listWorkspaces(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, workspaces, error) {
	user := models.CurrentUser(ctx)
	found, err := models.WorkspacesOf(user.ID).OrderBy("name").Get(ctx)
	if err != nil {
		return nil, workspaces{}, err
	}
	out := workspaces{Workspaces: make([]workspace, len(found))}
	for i, w := range found {
		out.Workspaces[i] = workspace{Name: w.Name, Slug: w.Slug}
	}
	return nil, out, nil
}
