// Command mocksso runs the development-only OIDC issuer.
package main

import (
	"cmp"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"

	"app/dev/mocksso"
)

func main() {
	cfg := mocksso.Config{
		Issuer:       os.Getenv("OIDC_ISSUER"),
		ClientID:     os.Getenv("OIDC_CLIENT_ID"),
		ClientSecret: os.Getenv("OIDC_CLIENT_SECRET"),
		RedirectURI:  os.Getenv("OIDC_REDIRECT_URI"),
	}
	handler, err := mocksso.Handler(cfg)
	if err != nil {
		log.Fatal(err)
	}

	addr := net.JoinHostPort(cmp.Or(os.Getenv("MOCK_SSO_HOST"), "127.0.0.1"), cmp.Or(os.Getenv("MOCK_SSO_PORT"), issuerPort(cfg.Issuer)))
	log.Printf("Mock SSO provider %s listening on %s", cfg.Issuer, addr)
	log.Fatal(http.ListenAndServe(addr, handler))
}

func issuerPort(issuer string) string {
	u, _ := url.Parse(issuer)
	if port := u.Port(); port != "" {
		return port
	}
	if u.Scheme == "https" {
		return "443"
	}

	return "80"
}
