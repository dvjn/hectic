// Package docs holds the project config docs, which the MCP endpoint serves
// to agents that write configs.
package docs

import "embed"

//go:embed projects/*.md
var Projects embed.FS
