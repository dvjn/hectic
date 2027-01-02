package feature_test

import (
	"strings"
	"testing"

	"app/actions"
)

func TestALinkPreviewsItsWorkItem(t *testing.T) {
	b := newBarred(t)
	item := b.create(t, actions.NewWorkItem{Type: "story", Title: "Cart"})
	page := b.base + "/views/list"
	b.client.ActingAs(b.user).Get(page).AssertOK().AssertPropMissing("preview")

	b.client.ActingAs(b.user).Get(page+"?preview="+item.Key()).ReloadOnly("preview").
		AssertProp("preview.key", item.Key()).
		AssertProp("preview.title", "Cart").
		AssertProp("preview.type", "story").
		AssertProp("preview.status", "todo").
		AssertProp("preview.description", nil).
		AssertProp("preview.fields", map[string]any{}).
		AssertPropMissing("items")

	long := "Keeps what's in it.\n\n- for **30** days\n" + strings.Repeat("é", 400)
	described := b.create(t, actions.NewWorkItem{Type: "story", Title: "Saved cart", Description: long})
	start := "Keeps what's in it. - for **30** days "
	b.client.ActingAs(b.user).Get(page+"?preview="+described.Key()).ReloadOnly("preview").
		AssertProp("preview.description", start+strings.Repeat("é", 300-len(start)))

	for _, key := range []string{"APP-99", "nonsense"} {
		b.client.ActingAs(b.user).Get(page+"?preview="+key).ReloadOnly("preview").AssertProp("preview", nil)
	}
}
