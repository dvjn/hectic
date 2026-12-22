package scope

import (
	"errors"
	"slices"

	"go.laravel.com/web"

	"app/actions"
	"app/engine"
	"app/models"
)

// OrderedView is the project's view named name when people order its work
// items by hand, or nil.
func (s *Project) OrderedView(name string) *engine.View {
	views := Views(s.Config.Project)
	i := slices.IndexFunc(views, func(v *engine.View) bool { return v.Name == name })
	if i < 0 || !views[i].Ordered() {
		return nil
	}
	return views[i]
}

// PlaceDropped puts a work item that a drop just moved or edited where it was
// dropped in the view, when the drop named a place. A work item the change took
// out of the view, or a place no longer in it, keeps the rank it had.
func (s *Project) PlaceDropped(r *web.Request, item *models.WorkItem, view string, place actions.Place) error {
	v := s.OrderedView(view)
	if v == nil || place == (actions.Place{}) {
		return nil
	}
	err := actions.PlaceWorkItem(r, s.Project, models.CurrentUser(r), v.Name, v.Query, item, place)
	if invalid := (*actions.Invalid)(nil); errors.As(err, &invalid) {
		return nil
	}
	return err
}
