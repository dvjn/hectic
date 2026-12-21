// Package workitemdates moves a work item to another day on a calendar.
package workitemdates

import (
	"slices"

	"go.laravel.com/date"
	"go.laravel.com/web"

	"app/actions"
	"app/engine"
	"app/handlers/scope"
	"app/models"
)

// Day is the day a work item was dropped on, in the calendar view it was
// dropped in.
type Day struct {
	View string `json:"view"`
	Date string `json:"date"`
}

// Update moves the work item's first day on the calendar to the day: its
// start and end shift by as many days, so a span keeps its length, and a
// work item with neither gets its start, or its end on a calendar with no
// start field. The change goes through hooks, guards and requires like any
// other update. Calendars by a timestamp are read-only.
func Update(r *web.Request) *web.Response {
	s, err := scope.Find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := s.Allow(r, models.Editor); err != nil {
		return web.Fail(err)
	}
	item, err := s.WorkItem(r)
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[Day]()
	if err != nil {
		return web.Fail(err)
	}

	views := scope.Views(s.Config.Project)
	i := slices.IndexFunc(views, func(v *engine.View) bool { return v.Name == in.View })
	if i < 0 || views[i].Layout != engine.CalendarLayout {
		return scope.Fail(&actions.Invalid{Problems: map[string]string{"view": "Isn't a calendar: drop work items on a calendar's days."}})
	}
	view := views[i]
	if view.Starts != "" && s.Config.Project.Field(view.Starts) == nil {
		return scope.Fail(&actions.Invalid{Problems: map[string]string{"date": "This calendar shows " + view.Starts + ", which Hectic sets: its work items can't be moved."}})
	}
	day, err := date.Parse(in.Date)
	if err != nil {
		return scope.Fail(&actions.Invalid{Problems: map[string]string{"date": "Must be a date such as 2026-12-31."}})
	}

	err = actions.UpdateWorkItem(actions.FromView(r, view.Name), s.Project, models.CurrentUser(r), item,
		actions.WorkItemEdit{Fields: moved(item, view, day)})
	if err != nil {
		return scope.Fail(err)
	}
	return web.Back()
}

// moved is the work item's dates with its first day moved to day: its start,
// or its end when it has no start, and whichever of the two it has shifted
// by as many days.
func moved(item *models.WorkItem, view *engine.View, day date.Date) map[string]any {
	keys := []string{}
	for _, key := range []string{view.Starts, view.Ends} {
		if key != "" {
			keys = append(keys, key)
		}
	}
	set := map[string]date.Date{}
	for _, key := range keys {
		if d, err := date.Parse(stringOf(item.Fields.V[key])); err == nil {
			set[key] = d
		}
	}
	fields := map[string]any{}
	if len(set) == 0 {
		fields[keys[0]] = day
		return fields
	}
	first, ok := set[view.Starts]
	if !ok {
		first = set[view.Ends]
	}
	for key, d := range set {
		fields[key] = d.AddDays(first.DaysUntil(day))
	}
	return fields
}

func stringOf(v any) string {
	s, _ := v.(string)
	return s
}
