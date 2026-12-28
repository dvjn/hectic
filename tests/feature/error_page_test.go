package feature_test

import (
	"net/http"
	"net/url"
	"testing"

	"go.laravel.com/webtest"

	"app/actions"
	"app/database/factories"
	"app/tests"
)

func TestAMissingPageKeepsTheSidebarOfItsPath(t *testing.T) {
	tm := newTeam(t)
	as := tm.client.ActingAs(&tm.member)

	inProject := func(res *webtest.Response) *webtest.Response {
		return res.AssertNotFound().AssertInertia("Error").
			AssertProp("workspace.slug", tm.workspace.Slug).AssertProp("current", "APP").AssertProp("role", "editor")
	}
	inProject(as.Get(tm.at+"/items/APP-9")).AssertProp("missing", "APP-9")
	inProject(as.Get(tm.at+"/views/nope")).AssertProp("missing", "View nope")
	inProject(as.Get(tm.at + "/no/such/page")).AssertPropMissing("missing")

	for _, path := range []string{tm.base + "/NOPE", tm.base + "/settings/nope", "/account/nope", "/nope"} {
		as.Get(path).AssertNotFound().AssertInertia("Error").
			AssertProp("workspace.slug", tm.workspace.Slug).AssertProp("current", "")
	}
	as.Get(tm.base+"/settings").AssertForbidden().AssertInertia("Error").AssertProp("workspace.slug", tm.workspace.Slug)
}

func TestAMissingPageHidesWhatSomeoneCantOpen(t *testing.T) {
	tm := newTeam(t)
	tm.restrict(t)

	for _, path := range []string{tm.at, tm.at + "/items/APP-1", tm.base + "/NOPE"} {
		tm.client.ActingAs(&tm.member).Get(path).AssertNotFound().
			AssertProp("current", "").AssertProp("projects", []any{}).AssertPropMissing("role").AssertPropMissing("missing")
	}
	for _, path := range []string{tm.base, tm.at, "/w/nope"} {
		tm.client.ActingAs(&tm.outsider).Get(path).AssertNotFound().AssertInertia("Error").AssertPropMissing("workspace")
	}
}

func TestAMissingPageForAGuestHasNoSidebar(t *testing.T) {
	client := tests.New(t)
	client.Create(factories.User)
	client.Get("/nope").AssertNotFound().AssertInertia("Error").AssertPropMissing("workspace").AssertPropMissing("user")
}

func TestAnOldKeyLeadsToTheKeyNow(t *testing.T) {
	r := newRekeyed(t, keyedConfig(`key = "SPRINT"`))
	kept := r.create(t, actions.NewWorkItem{Type: "sprint"})
	gone := r.create(t, actions.NewWorkItem{Type: "sprint"})
	r.save(t, keyedConfig(`key = "SP"`))
	if err := actions.DeleteWorkItem(r.client.Context(), r.project, r.user, gone); err != nil {
		t.Fatal(err)
	}

	as := r.client.ActingAs(r.user)
	as.WithoutRedirects().Get(r.page+"APP/items/SPRINT-1?view=list").AssertStatus(http.StatusMovedPermanently).
		AssertHeader("Location", r.page+"APP/items/"+r.keyOf(t, kept)+"?view=list").AssertHeader("Cache-Control", "no-store")
	as.Patch(r.page+"APP/items/SPRINT-1", url.Values{"title": {"Late"}}).AssertNotFound()
	as.Get(r.page+"APP/items/SPRINT-2").AssertNotFound().AssertProp("missing", "SPRINT-2")
}
