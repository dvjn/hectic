package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Project is a project of a workspace. Key, Name, Icon and Color are copied
// from its config, whose versions are its ProjectConfigs; ConfigVersion is the one in
// effect.
type Project struct {
	model.Model

	ID            int64  `json:"id"`
	WorkspaceID   int64  `json:"workspace_id"`
	Key           string `json:"key"`
	Name          string `json:"name"`
	Icon          string `json:"icon"`
	Color         string `json:"color"`
	ConfigVersion int    `json:"config_version"`
	// NextNumbers is the number the next work item numbered under each key
	// gets, for every key the project has numbered under. A key keeps its
	// counter after it goes out of use, so its numbers are never given twice.
	NextNumbers db.JSON[map[string]int] `json:"next_numbers" db:",default"`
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
	model.Model

	ID        int64     `json:"id"`
	ProjectID int64     `json:"project_id"`
	Version   int       `json:"version"`
	Source    string    `json:"source"`
	CreatedBy *int64    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}
