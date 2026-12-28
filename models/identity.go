package models

import (
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/model"
)

// IdentityProvider is a workspace's own OpenID Connect provider. People whose
// email is on one of the workspace's verified domains sign in through it.
type IdentityProvider struct {
	model.Model

	ID           int64                   `json:"id"`
	WorkspaceID  int64                   `json:"workspace_id"`
	Issuer       string                  `json:"issuer"`
	ClientID     string                  `json:"client_id"`
	ClientSecret crypt.Encrypted[string] `json:"-"`
	// JoinRole is the workspace role of someone the provider signs in who
	// isn't a member yet.
	JoinRole WorkspaceRole `json:"join_role"`
	// RequireSSO keeps members out of the workspace until they've signed in
	// through the provider in this session.
	RequireSSO bool `json:"require_sso" db:"require_sso"`
	// Enabled is false while the workspace has turned the provider off: it
	// then signs no one in, and RequireSSO doesn't apply.
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// UserIdentity is an account as an OpenID Connect provider knows it.
type UserIdentity struct {
	model.Model

	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Issuer    string    `json:"issuer"`
	Subject   string    `json:"subject"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
