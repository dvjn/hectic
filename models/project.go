package models

import (
	"time"

	"go.laravel.com/db"
)

// Project is a project of a workspace. Key and Name are copied from its
// config, whose versions are its ProjectConfigs; ConfigVersion is the one in
// effect.
type Project struct {
	ID            int64  `json:"id"`
	WorkspaceID   int64  `json:"workspace_id"`
	Key           string `json:"key"`
	Name          string `json:"name"`
	ConfigVersion int    `json:"config_version"`
	// NextWorkItemNumber is the number the project's next work item gets.
	NextWorkItemNumber int `json:"next_work_item_number" db:",default"`
	// NextTypeNumbers is the number the next work item of each type with a key of
	// its own gets, by that key.
	NextTypeNumbers db.JSON[map[string]int] `json:"next_type_numbers" db:",default"`
	// Restricted projects are open only to their members and the workspace's
	// admins.
	Restricted bool      `json:"restricted"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`

	Workspace *Workspace      `json:"workspace,omitzero" model:"belongs_to"`
	Configs   []ProjectConfig `json:"configs,omitzero" model:"has_many"`
}

// ProjectConfig is one saved version of a project's Lua config. Only configs
// that load are saved, and they are never changed.
type ProjectConfig struct {
	ID        int64     `json:"id"`
	ProjectID int64     `json:"project_id"`
	Version   int       `json:"version"`
	Source    string    `json:"source"`
	CreatedBy *int64    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}
