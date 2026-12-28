package models

import (
	"time"

	"go.laravel.com/model"
)

// DomainClaim is a workspace's claim to an email domain. It counts once
// VerifiedAt is set, after the workspace publishes the claim's token in DNS.
// FailingSince is when a recheck first found the record gone.
type DomainClaim struct {
	model.Model

	ID           int64      `json:"id"`
	WorkspaceID  int64      `json:"workspace_id"`
	Domain       string     `json:"domain"`
	Token        string     `json:"token"`
	VerifiedAt   *time.Time `json:"verified_at"`
	FailingSince *time.Time `json:"failing_since"`
	CheckedAt    *time.Time `json:"checked_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`

	Workspace *Workspace `json:"workspace,omitzero" model:"belongs_to"`
}
