package feature_test

import (
	"testing"

	"app/actions"
)

func TestQuickFiltersAreInTheBar(t *testing.T) {
	b := newBarred(t)
	b.client.ActingAs(b.user).Get(b.base+"/views/list").AssertOK().
		AssertProp("bar.filters", []any{
			map[string]any{"name": "mine", "label": "Mine", "icon": ""},
			map[string]any{"name": "urgent", "label": "Urgent", "icon": ""},
		}).
		AssertProp("bar.on", []any{})
}

func TestAViewOffersOnlyTheQuickFiltersItNames(t *testing.T) {
	b := newBarred(t)
	b.create(t, actions.NewWorkItem{Type: "story", Title: "Ana urgent", Fields: map[string]any{"priority": "high", "owner": b.ana.ID}})
	b.create(t, actions.NewWorkItem{Type: "story", Title: "Low", Fields: map[string]any{"priority": "low"}})

	res := b.client.ActingAs(b.user).Get(b.base+"/views/urgent?filters=mine,urgent").AssertOK().
		AssertProp("bar.filters", []any{map[string]any{"name": "urgent", "label": "Urgent", "icon": ""}}).
		AssertProp("bar.on", []any{"urgent"})
	if got := len(res.Prop[[]any]("items")); got != 1 {
		t.Fatalf("urgent, with mine ignored = %d", got)
	}
	res = b.client.ActingAs(b.user).Get(b.base+"/views/bare?filters=urgent").AssertOK().
		AssertProp("bar.filters", []any{}).
		AssertProp("bar.on", []any{})
	if got := len(res.Prop[[]any]("items")); got != 2 {
		t.Fatalf("a view with none = %d", got)
	}
}

func TestQuickFiltersThatAreOnAllMatch(t *testing.T) {
	b := newBarred(t)
	b.create(t, actions.NewWorkItem{Type: "story", Title: "Mine urgent", Fields: map[string]any{"priority": "high", "owner": b.user.ID}})
	b.create(t, actions.NewWorkItem{Type: "story", Title: "Mine low", Fields: map[string]any{"priority": "low", "owner": b.user.ID}})
	b.create(t, actions.NewWorkItem{Type: "story", Title: "Ana urgent", Fields: map[string]any{"priority": "high", "owner": b.ana.ID}})
	b.move(t, b.create(t, actions.NewWorkItem{Type: "story", Title: "Mine urgent done", Fields: map[string]any{"priority": "high", "owner": b.user.ID}}), "done")

	if got := b.listed(t, "?filters=mine"); got != "[Mine low Mine urgent Mine urgent done]" {
		t.Fatalf("mine = %s", got)
	}
	if got := b.listed(t, "?filters=urgent"); got != "[Ana urgent Mine urgent]" {
		t.Fatalf("urgent = %s", got)
	}
	if got := b.listed(t, "?filters=mine,urgent"); got != "[Mine urgent]" {
		t.Fatalf("mine and urgent = %s", got)
	}
	if got := b.listed(t, "?filters=urgent&q=ana"); got != "[Ana urgent]" {
		t.Fatalf("urgent with text = %s", got)
	}
	if got := b.listed(t, "?filters=mine&priority=low"); got != "[Mine low]" {
		t.Fatalf("mine with a field = %s", got)
	}
	b.client.ActingAs(b.user).Get(b.base+"/views/list?filters=urgent,mine,urgent").AssertOK().
		AssertProp("bar.on", []any{"urgent", "mine"})
}

func TestUnknownQuickFiltersAreIgnored(t *testing.T) {
	b := newBarred(t)
	b.create(t, actions.NewWorkItem{Type: "story", Title: "A"})
	if got := b.listed(t, "?filters=nope,"); got != "[A]" {
		t.Fatalf("unknown = %s", got)
	}
	b.client.ActingAs(b.user).Get(b.base+"/views/list?filters=nope").AssertOK().AssertProp("bar.on", []any{})
}

func TestQuickFiltersNarrowABoardsCounts(t *testing.T) {
	b := newBarred(t)
	b.create(t, actions.NewWorkItem{Type: "story", Title: "Urgent", Fields: map[string]any{"priority": "high"}})
	b.create(t, actions.NewWorkItem{Type: "story", Title: "Low", Fields: map[string]any{"priority": "low"}})
	res := b.client.ActingAs(b.user).Get(b.base + "/views/board?filters=urgent").AssertOK()
	if got := len(res.Prop[[]any]("items")); got != 1 {
		t.Fatalf("board items = %d", got)
	}
}
