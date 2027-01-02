package feature_test

import (
	"testing"

	"app/actions"
)

func TestALinkPreviewsItsWorkItem(t *testing.T) {
	b := newBarred(t)
	item := b.create(t, actions.NewWorkItem{Type: "story", Title: "Cart", Fields: map[string]any{"owner": b.ana.ID}})
	page := b.base + "/views/list"
	b.client.ActingAs(b.user).Get(page).AssertOK().AssertPropMissing("preview")

	b.client.ActingAs(b.user).Get(page+"?preview="+item.Key()).ReloadOnly("preview").
		AssertProp("preview", map[string]any{
			"key": item.Key(), "title": "Cart", "type": "Story", "status": "To Do",
			"people": []any{map[string]any{"field": "Owner", "names": []any{"Ana"}}},
		}).
		AssertPropMissing("items")

	for _, key := range []string{"APP-99", "nonsense"} {
		b.client.ActingAs(b.user).Get(page+"?preview="+key).ReloadOnly("preview").AssertProp("preview", nil)
	}
}
