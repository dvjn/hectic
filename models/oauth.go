package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// OAuthClient is an app that connects to the MCP endpoint: one that
// registered itself, or one whose ClientID is the https URL of its metadata
// document, kept until MetadataExpiresAt.
type OAuthClient struct {
	model.Model

	ID                int64             `json:"id"`
	ClientID          string            `json:"client_id"`
	Name              string            `json:"name"`
	RedirectURIs      db.JSON[[]string] `json:"redirect_uris" db:"redirect_uris"`
	Logo              *string           `json:"logo"`
	MetadataExpiresAt *time.Time        `json:"metadata_expires_at"`
	CreatedAt         time.Time         `json:"created_at"`
	UpdatedAt         time.Time         `json:"updated_at"`
}

func (OAuthClient) TableName() string { return "oauth_clients" }

// OAuthGrant is one person's consent for one client. Revoking it ends every
// code and token issued under it.
type OAuthGrant struct {
	model.Model

	ID            int64      `json:"id"`
	UserID        int64      `json:"user_id"`
	OAuthClientID int64      `json:"oauth_client_id" db:"oauth_client_id"`
	LastUsedAt    *time.Time `json:"last_used_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`

	Client *OAuthClient `json:"client,omitzero" model:"belongs_to,foreign_key=oauth_client_id"`
}

func (OAuthGrant) TableName() string { return "oauth_grants" }

// OAuthCode is an authorization code, until it's exchanged for tokens.
type OAuthCode struct {
	model.Model

	ID            int64     `json:"id"`
	OAuthGrantID  int64     `json:"oauth_grant_id" db:"oauth_grant_id"`
	CodeHash      string    `json:"-"`
	RedirectURI   string    `json:"redirect_uri" db:"redirect_uri"`
	CodeChallenge string    `json:"-"`
	ExpiresAt     time.Time `json:"expires_at"`
	CreatedAt     time.Time `json:"created_at" db:",default"`
}

func (OAuthCode) TableName() string { return "oauth_codes" }

const (
	AccessToken  = "access"
	RefreshToken = "refresh"
)

// OAuthToken is an access or refresh token of a grant.
type OAuthToken struct {
	model.Model

	ID           int64     `json:"id"`
	OAuthGrantID int64     `json:"oauth_grant_id" db:"oauth_grant_id"`
	Kind         string    `json:"kind"`
	TokenHash    string    `json:"-"`
	ExpiresAt    time.Time `json:"expires_at"`
	CreatedAt    time.Time `json:"created_at" db:",default"`
}

func (OAuthToken) TableName() string { return "oauth_tokens" }
