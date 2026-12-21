package feature_test

import (
	"testing"

	"app/actions"
)

func TestThePaletteFindsWorkItemsByKeyOrTitle(t *testing.T) {
	b := newBarred(t)
	cart := b.create(t, actions.NewWorkItem{Type: "story", Title: "Cart"})
	for range 10 {
		b.create(t, actions.NewWorkItem{Type: "story", Title: "Checkout"})
	}
	page := b.base + "/views/list"
	b.client.ActingAs(b.user).Get(page).AssertOK().AssertPropMissing("found")

	b.client.ActingAs(b.user).Get(page+"?find=cart").ReloadOnly("found").
		AssertProp("found.find", "cart").
		AssertProp("found.items.0.key", cart.Key(b.project)).
		AssertProp("found.items.0.title", "Cart").
		AssertPropMissing("found.items.1").
		AssertPropMissing("items")

	// APP-1 is also in APP-10 and APP-11, which are newer; the exact key comes first.
	b.client.ActingAs(b.user).Get(page+"?find=app-1").ReloadOnly("found").
		AssertProp("found.items.0.key", "APP-1").
		AssertProp("found.items.1.key", "APP-11")

	b.client.ActingAs(b.user).Get(page + "?find=").ReloadOnly("found").
		AssertPropMissing("found.items.0")
}
