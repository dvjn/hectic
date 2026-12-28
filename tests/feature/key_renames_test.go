package feature_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

// rekeyed is a project made from keyedConfig, and the keys of its work items
// as they are now, by title.
type rekeyed struct {
	kanban
	page string
}

func newRekeyed(t *testing.T, config string) rekeyed {
	t.Helper()
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)
	workspace, err := actions.CreateWorkspace(ctx, &user, "Team")
	if err != nil {
		t.Fatal(err)
	}
	project, err := actions.CreateProject(ctx, workspace, &user, config)
	if err != nil {
		t.Fatal(err)
	}
	return rekeyed{kanban{client: client, project: project, user: &user}, fmt.Sprintf("/w/%s/", workspace.Slug)}
}

func (r rekeyed) save(t *testing.T, config string) {
	t.Helper()
	if err := actions.SaveProjectConfig(r.client.Context(), r.project, r.user, config); err != nil {
		t.Fatal(err)
	}
}

func (r rekeyed) keyOf(t *testing.T, items ...*models.WorkItem) string {
	t.Helper()
	var out []string
	for _, it := range items {
		fresh, err := model.Find[models.WorkItem](r.client.Context(), it.ID)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, fresh.Key())
	}
	return strings.Join(out, " ")
}

func withProjectKey(config, key string) string {
	return strings.Replace(config, `key = "APP"`, `key = "`+key+`"`, 1)
}

func TestARenamedProjectKeyKeepsNumbers(t *testing.T) {
	r := newRekeyed(t, keyedConfig(`key = "SPRINT"`))
	a := r.create(t, actions.NewWorkItem{Type: "story", Title: "A"})
	b := r.create(t, actions.NewWorkItem{Type: "story", Title: "B"})
	sprint := r.create(t, actions.NewWorkItem{Type: "sprint"})

	r.save(t, withProjectKey(keyedConfig(`key = "SPRINT"`), "APX"))
	if got := r.keyOf(t, a, b, sprint); got != "APX-1 APX-2 SPRINT-1" {
		t.Fatalf("keys = %s", got)
	}
	if c := r.create(t, actions.NewWorkItem{Type: "story", Title: "C"}); c.Key() != "APX-3" {
		t.Fatalf("next = %s", c.Key())
	}
	r.client.ActingAs(r.user).Get(r.page+"APX/items/APX-2").AssertOK().AssertProp("item.title", "B")
	r.client.ActingAs(r.user).Get(r.page + "APX/items/APP-2").AssertRedirect(r.page + "APX/items/APX-2")

	change, err := model.Query[models.WorkItemChange]().WhereEq("work_item_id", b.ID).OrderByDesc("id").First(r.client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if d := change.Diff.V["key"]; d.Old != "APP-2" || d.New != "APX-2" || change.Source.V.Kind != "config" || *change.ActorID != r.user.ID {
		t.Fatalf("history = %+v", change)
	}
}

func TestARenamedTypeKeyKeepsNumbers(t *testing.T) {
	r := newRekeyed(t, keyedConfig(`key = "SPRINT"`))
	first := r.create(t, actions.NewWorkItem{Type: "sprint"})
	second := r.create(t, actions.NewWorkItem{Type: "sprint"})

	r.save(t, keyedConfig(`key = "SP"`))
	if got := r.keyOf(t, first, second); got != "SP-1 SP-2" {
		t.Fatalf("keys = %s", got)
	}
	if third := r.create(t, actions.NewWorkItem{Type: "sprint"}); third.Key() != "SP-3" {
		t.Fatalf("next = %s", third.Key())
	}
}

func TestAWorkItemGetsAnEarlierKeyBack(t *testing.T) {
	r := newRekeyed(t, keyedConfig(`key = "SPRINT"`))
	first := r.create(t, actions.NewWorkItem{Type: "sprint"})
	gone := r.create(t, actions.NewWorkItem{Type: "sprint"})
	r.save(t, keyedConfig(`key = "SP"`))
	later := r.create(t, actions.NewWorkItem{Type: "sprint"})
	if err := actions.DeleteWorkItem(r.client.Context(), r.project, r.user, gone); err != nil {
		t.Fatal(err)
	}

	r.save(t, keyedConfig(`key = "SPRINT"`))
	if got := r.keyOf(t, first, later); got != "SPRINT-1 SPRINT-3" {
		t.Fatalf("back = %s", got)
	}
	if next := r.create(t, actions.NewWorkItem{Type: "sprint"}); next.Key() != "SPRINT-4" {
		t.Fatalf("next = %s", next.Key())
	}

	r.save(t, keyedConfig(`key = "SP"`))
	if got := r.keyOf(t, first, later); got != "SP-1 SP-3" {
		t.Fatalf("again = %s", got)
	}
}

func TestAKeyMergedIntoAnotherTakesFreshNumbers(t *testing.T) {
	r := newRekeyed(t, keyedConfig(`key = "SPRINT"`))
	story := r.create(t, actions.NewWorkItem{Type: "story", Title: "A"})
	first := r.create(t, actions.NewWorkItem{Type: "sprint"})
	second := r.create(t, actions.NewWorkItem{Type: "sprint"})

	r.save(t, keyedConfig(``))
	if got := r.keyOf(t, story, first, second); got != "APP-1 APP-2 APP-3" {
		t.Fatalf("keys = %s", got)
	}
	if next := r.create(t, actions.NewWorkItem{Type: "story", Title: "B"}); next.Key() != "APP-4" {
		t.Fatalf("next = %s", next.Key())
	}

	r.save(t, keyedConfig(`key = "SPRINT"`))
	if got := r.keyOf(t, story, first, second); got != "APP-1 SPRINT-1 SPRINT-2" {
		t.Fatalf("split again = %s", got)
	}
}

func TestATypeSplitOffKeepsItsNumbers(t *testing.T) {
	r := newRekeyed(t, keyedConfig(``))
	story := r.create(t, actions.NewWorkItem{Type: "story", Title: "A"})
	sprint := r.create(t, actions.NewWorkItem{Type: "sprint"})
	other := r.create(t, actions.NewWorkItem{Type: "story", Title: "B"})

	r.save(t, keyedConfig(`key = "SPRINT"`))
	if got := r.keyOf(t, story, sprint, other); got != "APP-1 SPRINT-2 APP-3" {
		t.Fatalf("keys = %s", got)
	}
	got := []string{
		r.create(t, actions.NewWorkItem{Type: "sprint"}).Key(),
		r.create(t, actions.NewWorkItem{Type: "story", Title: "C"}).Key(),
	}
	if !slices.Equal(got, []string{"SPRINT-4", "APP-4"}) {
		t.Fatalf("next = %v", got)
	}
}

func TestSwappedKeysTakeFreshNumbers(t *testing.T) {
	r := newRekeyed(t, keyedConfig(`key = "SPRINT"`, `key = "COOL"`))
	sprint := r.create(t, actions.NewWorkItem{Type: "sprint"})
	cool := r.create(t, actions.NewWorkItem{Type: "cooldown", Title: "Rest"})

	r.save(t, keyedConfig(`key = "COOL"`, `key = "SPRINT"`))
	if got := r.keyOf(t, sprint, cool); got != "COOL-2 SPRINT-2" {
		t.Fatalf("keys = %s", got)
	}

	r.save(t, keyedConfig(`key = "SPRINT"`, `key = "COOL"`))
	if got := r.keyOf(t, sprint, cool); got != "SPRINT-1 COOL-1" {
		t.Fatalf("swapped back = %s", got)
	}
}
