// Package mocksso is a development-only OIDC issuer: anyone who can reach it
// can sign in as any test person.
package mocksso

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

type Person struct {
	Subject  string
	Name     string
	Email    string
	Username string
}

var People = []Person{
	{Subject: "alex", Name: "Alex Morgan", Email: "alex@example.test"},
	{Subject: "priya", Name: "Priya Shah", Email: "priya@example.test", Username: "Priya.Shah"},
	{Subject: "jordan", Name: "Jordan Lee", Email: "jordan@example.test"},
}

type Config struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	RedirectURI  string
}

const (
	lifetime = 5 * time.Minute
	keyID    = "mock-sso"
)

type authorization struct {
	state         string
	nonce         string
	codeChallenge string
}

// A pending entry is either a person pick in progress (person is nil) or an
// authorization code waiting for exchange.
type pending struct {
	authorization authorization
	person        *Person
	expires       time.Time
}

type server struct {
	Config
	base string
	key  *rsa.PrivateKey

	mu      sync.Mutex
	pending map[string]pending
}

// Handler serves the issuer under the issuer URL's path.
func Handler(cfg Config) (http.Handler, error) {
	cfg.Issuer = strings.TrimRight(cfg.Issuer, "/")
	issuer, err := httpURL("issuer", cfg.Issuer)
	if err != nil {
		return nil, err
	}
	if _, err := httpURL("redirect URI", cfg.RedirectURI); err != nil {
		return nil, err
	}
	if cfg.ClientID == "" || cfg.ClientSecret == "" {
		return nil, errors.New("client ID and secret must be set")
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}

	s := &server{Config: cfg, base: strings.TrimRight(issuer.Path, "/"), key: key, pending: map[string]pending{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+s.base+"/.well-known/openid-configuration", s.discovery)
	mux.HandleFunc("GET "+s.base+"/jwks", s.jwks)
	mux.HandleFunc("GET "+s.base+"/authorize", s.pick)
	mux.HandleFunc("POST "+s.base+"/authorize", s.choose)
	mux.HandleFunc("POST "+s.base+"/token", s.exchange)
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		send(w, http.StatusNotFound, map[string]string{"error": "not_found"})
	})

	return http.MaxBytesHandler(mux, 16<<10), nil
}

func (s *server) discovery(w http.ResponseWriter, _ *http.Request) {
	send(w, http.StatusOK, map[string]any{
		"issuer":                                s.Issuer,
		"authorization_endpoint":                s.Issuer + "/authorize",
		"token_endpoint":                        s.Issuer + "/token",
		"jwks_uri":                              s.Issuer + "/jwks",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_basic"},
		"code_challenge_methods_supported":      []string{"S256"},
		"scopes_supported":                      []string{"openid", "profile", "email"},
	})
}

func (s *server) jwks(w http.ResponseWriter, _ *http.Request) {
	public := s.key.PublicKey
	send(w, http.StatusOK, map[string]any{"keys": []map[string]string{{
		"kty": "RSA",
		"kid": keyID,
		"alg": "RS256",
		"use": "sig",
		"n":   b64(public.N.Bytes()),
		"e":   b64(bigEndian(public.E)),
	}}})
}

func (s *server) pick(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query()
	challenge, err := base64.RawURLEncoding.DecodeString(params.Get("code_challenge"))
	valid := params.Get("client_id") == s.ClientID &&
		params.Get("redirect_uri") == s.RedirectURI &&
		params.Get("response_type") == "code" &&
		slices.Contains(strings.Fields(params.Get("scope")), "openid") &&
		params.Get("state") != "" &&
		params.Get("nonce") != "" &&
		params.Get("code_challenge_method") == "S256" &&
		err == nil && len(challenge) == sha256.Size
	if !valid {
		send(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
		return
	}

	requestID := s.store(pending{authorization: authorization{
		state:         params.Get("state"),
		nonce:         params.Get("nonce"),
		codeChallenge: params.Get("code_challenge"),
	}})
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := pickPage.Execute(w, map[string]any{"Action": s.base + "/authorize", "RequestID": requestID, "People": People, "Issuer": s.Issuer, "ClientID": s.ClientID}); err != nil {
		log.Print(err)
	}
}

func (s *server) choose(w http.ResponseWriter, r *http.Request) {
	idx := slices.IndexFunc(People, func(p Person) bool { return p.Subject == r.PostFormValue("person") })
	request, ok := s.take(r.PostFormValue("request_id"))
	if idx < 0 || !ok || request.person != nil {
		send(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
		return
	}

	callback, _ := url.Parse(s.RedirectURI)
	query := callback.Query()
	query.Set("state", request.authorization.state)
	query.Set("code", s.store(pending{authorization: request.authorization, person: &People[idx]}))
	callback.RawQuery = query.Encode()
	http.Redirect(w, r, callback.String(), http.StatusSeeOther)
}

func (s *server) exchange(w http.ResponseWriter, r *http.Request) {
	// Client credentials in Basic auth are form-encoded first (RFC 6749, section 2.3.1).
	expected := "Basic " + base64.StdEncoding.EncodeToString([]byte(url.QueryEscape(s.ClientID)+":"+url.QueryEscape(s.ClientSecret)))
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte(expected)) != 1 {
		send(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	if r.PostFormValue("grant_type") != "authorization_code" {
		send(w, http.StatusBadRequest, map[string]string{"error": "unsupported_grant_type"})
		return
	}

	grant, ok := s.take(r.PostFormValue("code"))
	challenge := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
	if !ok || grant.person == nil ||
		r.PostFormValue("redirect_uri") != s.RedirectURI ||
		b64(challenge[:]) != grant.authorization.codeChallenge {
		send(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant"})
		return
	}

	now := time.Now().Unix()
	claims := map[string]any{
		"iss":            s.Issuer,
		"sub":            grant.person.Subject,
		"aud":            s.ClientID,
		"iat":            now,
		"exp":            now + 300,
		"nonce":          grant.authorization.nonce,
		"name":           grant.person.Name,
		"email":          grant.person.Email,
		"email_verified": true,
	}
	if grant.person.Username != "" {
		claims["preferred_username"] = grant.person.Username
	}
	idToken, err := s.jwt(claims)
	if err != nil {
		send(w, http.StatusInternalServerError, map[string]string{"error": "server_error"})
		return
	}
	send(w, http.StatusOK, map[string]any{"token_type": "Bearer", "access_token": rand.Text(), "expires_in": 300, "id_token": idToken})
}

func (s *server) jwt(claims map[string]any) (string, error) {
	header, _ := json.Marshal(map[string]string{"typ": "JWT", "alg": "RS256", "kid": keyID})
	payload, _ := json.Marshal(claims)
	input := b64(header) + "." + b64(payload)
	digest := sha256.Sum256([]byte(input))
	signature, err := rsa.SignPKCS1v15(nil, s.key, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}

	return input + "." + b64(signature), nil
}

func (s *server) store(entry pending) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	for id, existing := range s.pending {
		if !existing.expires.After(now) {
			delete(s.pending, id)
		}
	}
	id := rand.Text()
	entry.expires = now.Add(lifetime)
	s.pending[id] = entry

	return id
}

func (s *server) take(id string) (pending, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.pending[id]
	delete(s.pending, id)

	return entry, ok && entry.expires.After(time.Now())
}

func send(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func b64(data []byte) string {
	return base64.RawURLEncoding.EncodeToString(data)
}

func bigEndian(n int) []byte {
	var out []byte
	for ; n > 0; n >>= 8 {
		out = append([]byte{byte(n)}, out...)
	}

	return out
}

func httpURL(name, value string) (*url.URL, error) {
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("%s must be an HTTP(S) URL without credentials, query or fragment", name)
	}

	return u, nil
}

var pickPage = template.Must(template.New("pick").Parse(`<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Mock SSO Provider</title>
<style>
:root { color-scheme: light dark; --line: color-mix(in srgb, currentColor 15%, transparent) }
* { box-sizing: border-box }
body { font: 15px/1.5 system-ui, sans-serif; margin: 0; min-height: 100vh; display: grid; place-items: center; padding: 1rem }
main { width: 100%; max-width: 22rem; border: 1px solid var(--line); border-radius: .75rem; padding: 1.5rem }
h1 { font-size: 1.125rem; margin: 0 }
p { margin: .25rem 0 1.25rem; opacity: .7; font-size: .875rem }
form { display: grid; gap: .5rem }
.person { display: flex; gap: .75rem; align-items: center; border: 1px solid var(--line); border-radius: .5rem; padding: .625rem .75rem; cursor: pointer }
.person:has(:checked) { border-color: currentColor }
.person span { display: grid }
.person small { opacity: .6 }
button { font: inherit; font-weight: 600; margin-top: .5rem; padding: .625rem; border: 0; border-radius: .5rem; background: CanvasText; color: Canvas; cursor: pointer }
</style>
<main>
<h1>Mock SSO Provider</h1>
<p>Development only. Issuer <code>{{.Issuer}}</code>, client <code>{{.ClientID}}</code>. Choose who to sign in as.</p>
<form method="post" action="{{.Action}}">
<input type="hidden" name="request_id" value="{{.RequestID}}">
{{range .People}}<label class="person">
<input type="radio" name="person" value="{{.Subject}}" required>
<span><strong>{{.Name}}</strong><small>{{.Email}}</small></span>
</label>
{{end}}<button type="submit">Sign in</button>
</form>
</main>
</html>
`))
