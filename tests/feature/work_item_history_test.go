package feature_test

import (
	"fmt"
	"testing"

	"app/actions"
)

func TestHistoryNamesThePeopleItsChangesMention(t *testing.T) {
	b := newBarred(t)
	item := b.create(t, actions.NewWorkItem{Type: "story", Title: "Story", Fields: map[string]any{"owner": b.user.ID}})
	if err := actions.UpdateWorkItem(b.client.Context(), b.project, nil, item, actions.WorkItemEdit{Fields: map[string]any{"owner": b.ana.ID}}); err != nil {
		t.Fatal(err)
	}
	b.client.ActingAs(b.user).Get(fmt.Sprintf("%s/items/%d", b.base, item.Number)).AssertOK().
		AssertProp("history.people", []any{
			map[string]any{"id": b.user.ID, "name": b.user.Name},
			map[string]any{"id": b.ana.ID, "name": "Ana"},
		})
}
