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
			map[string]any{"id": b.user.ID, "name": b.user.Name, "handle": b.user.Handle},
			map[string]any{"id": b.ana.ID, "name": "Ana", "handle": b.ana.Handle},
		})
}

func TestHistoryNamesTheParentsAWorkItemMovedBetween(t *testing.T) {
	k := newKanban(t)
	ctx := k.client.Context()
	from := k.create(t, actions.NewWorkItem{Type: "story", Title: "Payment"})
	to := k.create(t, actions.NewWorkItem{Type: "story", Title: "Checkout"})
	item := k.create(t, actions.NewWorkItem{Type: "task", Title: "Task", ParentID: &from.ID})
	if err := actions.UpdateWorkItem(ctx, k.project, k.user, item, actions.WorkItemEdit{ParentID: &to.ID}); err != nil {
		t.Fatal(err)
	}
	k.client.ActingAs(k.user).Get(fmt.Sprintf("/w/shop/%s/items/%d", k.project.Key, item.Number)).AssertOK().
		AssertProp("history.items", []any{
			map[string]any{"id": from.ID, "key": from.Key(), "title": "Payment", "type": "story"},
			map[string]any{"id": to.ID, "key": to.Key(), "title": "Checkout", "type": "story"},
		})
}
