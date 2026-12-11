package main

import (
	laravel "go.laravel.com"
	// The container image has no CA certificates of its own: this bundle is
	// used when the system has none.
	_ "golang.org/x/crypto/x509roots/fallback"

	"app/bootstrap"
)

func main() {
	options := bootstrap.Options()
	options.Env = bootstrap.Env()
	laravel.Run(options)
}
