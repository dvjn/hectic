package actions

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif" // Logos may be GIF, JPEG, PNG or WebP...
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"app/models"
	"app/services"
	"app/support/publicnet"
)

// A client may name itself by an https URL instead of registering: the URL
// serves its metadata, as client ID metadata documents describe
// (draft-ietf-oauth-client-id-metadata-document). It's fetched when someone
// authorizes the client, so the name, logo and redirect URIs shown are what
// the client's own domain publishes.
const (
	maxMetadataBytes   = 5 << 10
	metadataDefaultTTL = 10 * time.Minute
	metadataMaxTTL     = 24 * time.Hour

	maxLogoBytes  = 1 << 20
	maxLogoPixels = 4096 * 4096
	logoSize      = 96
)

var ErrUnknownOAuthClient = errors.New("the app asking for access isn't registered")

// ClientMetadataError is why a client's metadata document can't be used.
type ClientMetadataError struct{ Err error }

func (e *ClientMetadataError) Error() string { return e.Err.Error() }

// ClientMetadata is what a client says about itself, by registering or in
// its metadata document.
type ClientMetadata struct {
	ClientID                string   `json:"client_id"`
	RedirectURIs            []string `json:"redirect_uris"`
	ClientName              string   `json:"client_name"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	LogoURI                 string   `json:"logo_uri"`
}

// IsMetadataClient tells a client ID that is a metadata document URL from
// one the install issued, which never starts with https://.
func IsMetadataClient(clientID string) bool { return strings.HasPrefix(clientID, "https://") }

// FindOAuthClient finds a client: one that registered, or one named by its
// metadata URL, fetched again once what was kept of it expires. A document
// that can't be fetched or used is never kept, and the request fails rather
// than trusting an older copy.
func FindOAuthClient(ctx context.Context, clientID string) (*models.OAuthClient, error) {
	client, err := model.Query[models.OAuthClient]().WhereEq("client_id", clientID).First(ctx)
	switch {
	case err == nil && !IsMetadataClient(clientID):
		return &client, nil
	case err == nil && client.MetadataExpiresAt != nil && date.Now(ctx).Before(*client.MetadataExpiresAt):
		return &client, nil
	case err != nil && !db.IsNotFound(err):
		return nil, err
	case err != nil && !IsMetadataClient(clientID):
		return nil, ErrUnknownOAuthClient
	}

	fetched, ttl, err := fetchClientMetadata(ctx, clientID)
	if err != nil {
		return nil, &ClientMetadataError{err}
	}
	logo := fetchLogo(ctx, fetched.LogoURI)
	expires := date.Now(ctx).Add(ttl)
	saved, err := db.SelectOne[models.OAuthClient](ctx, `
		insert into oauth_clients (client_id, name, redirect_uris, logo, metadata_expires_at, created_at, updated_at)
		values (?, ?, ?, ?, ?, ?, ?)
		on conflict (client_id) do update
		set name = excluded.name, redirect_uris = excluded.redirect_uris, logo = excluded.logo,
			metadata_expires_at = excluded.metadata_expires_at, updated_at = excluded.updated_at
		returning *`,
		clientID, fetched.ClientName, db.NewJSON(fetched.RedirectURIs), logo, expires, date.Now(ctx), date.Now(ctx))
	if err != nil {
		return nil, fmt.Errorf("save oauth client metadata: %w", err)
	}
	return &saved, nil
}

// check accepts a public client's metadata and returns the name to show
// for it, or the OAuth error saying why not.
func (m ClientMetadata) check(defaultName string) (string, *OAuthProblem) {
	if m.TokenEndpointAuthMethod != "" && m.TokenEndpointAuthMethod != "none" {
		return "", oauthProblem("invalid_client_metadata", "clients are public: token_endpoint_auth_method must be none")
	}
	// Clients list the grant and response types they use with every server;
	// it's enough that the ones offered here are among them...
	if len(m.GrantTypes) > 0 && !slices.Contains(m.GrantTypes, "authorization_code") {
		return "", oauthProblem("invalid_client_metadata", "grant_types must include authorization_code")
	}
	if len(m.ResponseTypes) > 0 && !slices.Contains(m.ResponseTypes, "code") {
		return "", oauthProblem("invalid_client_metadata", "response_types must include code")
	}
	if len(m.RedirectURIs) == 0 || len(m.RedirectURIs) > maxRedirectURIs {
		return "", oauthProblem("invalid_redirect_uri", "register between 1 and 10 redirect_uris")
	}
	for _, uri := range m.RedirectURIs {
		if err := CheckRedirectURI(uri); err != nil {
			return "", oauthProblem("invalid_redirect_uri", err.Error())
		}
	}
	name := strings.TrimSpace(m.ClientName)
	if name == "" {
		name = defaultName
	}
	if len([]rune(name)) > maxClientName {
		name = string([]rune(name)[:maxClientName])
	}
	return name, nil
}

// fetchClientMetadata reads and checks a client's metadata document, and
// says how long it may be kept.
func fetchClientMetadata(ctx context.Context, clientID string) (ClientMetadata, time.Duration, error) {
	u, err := checkClientIDURL(clientID)
	if err != nil {
		return ClientMetadata{}, 0, err
	}
	res, err := services.From(ctx).ClientMetadata.Accept("application/json").Stream(ctx, http.MethodGet, clientID)
	if errors.Is(err, publicnet.ErrBlocked) {
		return ClientMetadata{}, 0, fmt.Errorf("%s isn't a public address", u.Host)
	}
	if err != nil {
		return ClientMetadata{}, 0, fmt.Errorf("%s couldn't be reached", u.Host)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return ClientMetadata{}, 0, fmt.Errorf("%s answered %d instead of the app's metadata", u.Host, res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxMetadataBytes+1))
	if err != nil {
		return ClientMetadata{}, 0, fmt.Errorf("%s couldn't be read", u.Host)
	}
	if len(body) > maxMetadataBytes {
		return ClientMetadata{}, 0, errors.New("the app's metadata is over 5 KB")
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		return ClientMetadata{}, 0, errors.New("the app's metadata isn't a JSON object")
	}
	for _, secret := range []string{"client_secret", "client_secret_expires_at"} {
		if _, ok := fields[secret]; ok {
			return ClientMetadata{}, 0, errors.New("the app's metadata can't hold a client secret")
		}
	}
	var m ClientMetadata
	if err := json.Unmarshal(body, &m); err != nil {
		return ClientMetadata{}, 0, errors.New("the app's metadata has a field of the wrong type")
	}
	if m.ClientID != clientID {
		return ClientMetadata{}, 0, errors.New("the app's metadata names another client_id")
	}
	name, p := m.check(u.Hostname())
	if p != nil {
		return ClientMetadata{}, 0, errors.New("the app's metadata is invalid: " + p.Description)
	}
	m.ClientName = name
	return m, cacheTTL(res.Header.Get("Cache-Control")), nil
}

// checkClientIDURL accepts a metadata document URL as the draft requires:
// https, a path without dot segments, and no credentials or fragment.
func checkClientIDURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, errors.New("the client ID must be an https URL")
	}
	if u.User != nil || u.Fragment != "" || strings.Contains(raw, "#") {
		return nil, errors.New("the client ID URL can't have credentials or a fragment")
	}
	if u.Path == "" || u.Path == "/" {
		return nil, errors.New("the client ID URL needs a path")
	}
	for segment := range strings.SplitSeq(u.Path, "/") {
		if segment == "." || segment == ".." {
			return nil, errors.New("the client ID URL can't have . or .. in its path")
		}
	}
	return u, nil
}

// cacheTTL is how long Cache-Control lets a document be kept, within a day.
func cacheTTL(header string) time.Duration {
	ttl := metadataDefaultTTL
	for directive := range strings.SplitSeq(header, ",") {
		key, value, _ := strings.Cut(strings.TrimSpace(strings.ToLower(directive)), "=")
		switch key {
		case "no-store", "no-cache":
			return 0
		case "max-age":
			seconds, err := strconv.Atoi(strings.Trim(value, `"`))
			if err != nil || seconds < 0 {
				return 0
			}
			ttl = time.Duration(seconds) * time.Second
		}
	}
	return min(ttl, metadataMaxTTL)
}

// fetchLogo returns a client's logo redrawn as a small PNG data URL, so the
// consent page never shows the bytes a client's server sent. A logo is a
// courtesy: any problem just leaves it out.
func fetchLogo(ctx context.Context, raw string) *string {
	u, err := url.Parse(raw)
	if raw == "" || err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return nil
	}
	res, err := services.From(ctx).ClientMetadata.Accept("image/png, image/webp, image/jpeg, image/gif").Stream(ctx, http.MethodGet, raw)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxLogoBytes+1))
	if err != nil || len(body) > maxLogoBytes {
		return nil
	}
	return redrawLogo(body)
}

// redrawLogo scales an image to fit a square, centred on transparency. Its
// size is read before it's decoded, so a small file can't claim a huge
// image.
func redrawLogo(data []byte) *string {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 || config.Width*config.Height > maxLogoPixels {
		return nil
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	b := src.Bounds()
	width, height := logoSize, logoSize
	if b.Dx() > b.Dy() {
		height = max(1, logoSize*b.Dy()/b.Dx())
	} else {
		width = max(1, logoSize*b.Dx()/b.Dy())
	}
	dst := image.NewNRGBA(image.Rect(0, 0, logoSize, logoSize))
	at := image.Rect((logoSize-width)/2, (logoSize-height)/2, (logoSize+width)/2, (logoSize+height)/2)
	draw.CatmullRom.Scale(dst, at, src, b, draw.Over, nil)
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil
	}
	logo := "data:image/png;base64," + base64.StdEncoding.EncodeToString(out.Bytes())
	return &logo
}
