package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/tests"
)

func TestTheWelcomePageRenders(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"OIDC_ISSUER": ""}))

	client.Get("/").AssertOK().AssertInertia("Welcome").AssertProp("oidcEnabled", false)
}
