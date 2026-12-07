package models

import "time"

// JobRun is when one of a project's scheduled jobs last ran, so each runs
// once per time it comes due. Job identifies the job within the config.
type JobRun struct {
	ID        int64     `json:"id"`
	ProjectID int64     `json:"project_id"`
	Job       string    `json:"job"`
	RanAt     time.Time `json:"ran_at"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
