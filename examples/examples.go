// Package examples holds the example project configs from the README.
package examples

import "embed"

//go:embed *.lua
var Configs embed.FS
