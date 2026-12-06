package models

import (
	"strconv"
	"time"

	"go.laravel.com/db"
	"uuid"
)

// Task is a task of a project. Fields holds the custom field values by
// name, in their stored form: strings, numbers, "YYYY-MM-DD" dates, lists
// of strings, and user and task ids (lists of them for multiple fields). A
// field with no value has no key.
type Task struct {
	ID              int64                   `json:"id"`
	ProjectID       int64                   `json:"project_id"`
	Number          int                     `json:"number"`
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

// Key is the task's key in its project, such as "APP-12".
func (t *Task) Key(project *Project) string {
	return project.Key + "-" + strconv.Itoa(t.Number)
}

type ChangeKind string

const (
	Created      ChangeKind = "create"
	Updated      ChangeKind = "update"
	Transitioned ChangeKind = "transition"
	Deleted      ChangeKind = "delete"
)

// TaskChange is one saved change to a task, in its history. Diff holds the
// attributes and fields that changed, as "title" or "fields.due", each with
// its old and new stored value.
type TaskChange struct {
	ID         int64                    `json:"id"`
	ProjectID  int64                    `json:"project_id"`
	TaskID     int64                    `json:"task_id"`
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
// made from if any, or "hook", with the hook's event and line.
type ChangeSource struct {
	Kind  string `json:"kind"`
	View  string `json:"view,omitempty"`
	Event string `json:"event,omitempty"`
	Line  int    `json:"line,omitempty"`
}
