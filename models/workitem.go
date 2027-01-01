package models

import (
	"strconv"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"
)

// WorkItem is a work item of a project. Fields holds the custom field values by
// name, in their stored form: strings, numbers, "YYYY-MM-DD" dates, lists
// of strings, and user and work item ids (lists of them for multiple fields). A
// field with no value has no key.
type WorkItem struct {
	model.Model

	ID        int64 `json:"id"`
	ProjectID int64 `json:"project_id"`
	Number    int   `json:"number"`
	// Prefix is its key's prefix: the project's key, or its type's own key.
	Prefix          string                  `json:"prefix"`
	Type            string                  `json:"type"`
	Status          string                  `json:"status"`
	Title           string                  `json:"title"`
	Description     *string                 `json:"description"`
	Tags            db.JSON[[]string]       `json:"tags"`
	ParentID        *int64                  `json:"parent_id"`
	Fields          db.JSON[map[string]any] `json:"fields"`
	CreatedBy       *int64                  `json:"created_by"`
	CreatedAt       time.Time               `json:"created_at"`
	UpdatedAt       time.Time               `json:"updated_at"`
	StatusChangedAt time.Time               `json:"status_changed_at"`
}

// Key is the work item's key in its project, such as "APP-12", or "SPRINT-4"
// for a type keyed on its own.
func (t *WorkItem) Key() string {
	return t.Prefix + "-" + strconv.Itoa(t.Number)
}

// WorkItemLink links two work items of a project: From blocks To. A link that
// reads the same from both is kept with the lower id as From.
type WorkItemLink struct {
	model.Model

	ID        int64     `json:"id"`
	ProjectID int64     `json:"project_id"`
	Kind      string    `json:"kind"`
	FromID    int64     `json:"from_id"`
	ToID      int64     `json:"to_id"`
	CreatedAt time.Time `json:"created_at"`
}

type ChangeKind string

const (
	Created      ChangeKind = "create"
	Updated      ChangeKind = "update"
	Transitioned ChangeKind = "transition"
	Deleted      ChangeKind = "delete"
)

// WorkItemChange is one saved change to a work item, in its history. Diff holds the
// attributes and fields that changed, as "title" or "fields.due", each with
// its old and new stored value.
type WorkItemChange struct {
	model.Model

	ID         int64                    `json:"id"`
	ProjectID  int64                    `json:"project_id"`
	WorkItemID int64                    `json:"work_item_id"`
	ChainID    uuid.UUID                `json:"chain_id"`
	Depth      int                      `json:"depth"`
	Kind       ChangeKind               `json:"kind"`
	FromStatus *string                  `json:"from_status"`
	ToStatus   *string                  `json:"to_status"`
	Transition *string                  `json:"transition"`
	Diff       db.JSON[map[string]Diff] `json:"diff"`
	Snapshot   *db.JSON[map[string]any] `json:"snapshot"`
	Comment    *string                  `json:"comment"`
	ActorID    *int64                   `json:"actor_id"`
	Source     db.JSON[ChangeSource]    `json:"source"`
	Error      *db.JSON[map[string]any] `json:"error"`
	CreatedAt  time.Time                `json:"created_at"`
}

type Diff struct {
	Old any `json:"old"`
	New any `json:"new"`
}

// ChangeSource is where a change came from: "user", with the view it was
// made from if any, or a "hook", "job" or "command", with its name.
type ChangeSource struct {
	Kind  string `json:"kind"`
	Name  string `json:"name,omitempty"`
	View  string `json:"view,omitempty"`
	Event string `json:"event,omitempty"`
	// App is the connected app a person made the change through.
	App string `json:"app,omitempty"`
}
