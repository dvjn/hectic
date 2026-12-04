package models

import "time"

type Workspace struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Users    []User    `json:"users,omitzero" model:"belongs_to_many"`
	Projects []Project `json:"projects,omitzero" model:"has_many"`
}

type WorkspaceRole string

const (
	Owner  WorkspaceRole = "owner"
	Member WorkspaceRole = "member"
)
