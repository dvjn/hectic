package commands

import (
	"context"

	"go.laravel.com/schedule"

	"app/actions"
)

// Schedule runs the projects' scheduled jobs as they come due, h.timed's
// among them: on one scheduler each minute, when several run. Once a day it
// rechecks the workspaces' verified domains.
func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Call("automations", actions.RunSchedule).EveryMinute().WithoutOverlapping().OnOneRunner()
	s.Call("domains", actions.RecheckDomains).Daily().WithoutOverlapping().OnOneRunner()
}
