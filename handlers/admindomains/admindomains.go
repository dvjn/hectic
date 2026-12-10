package admindomains

import (
	"errors"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/scope"
	"app/models"
)

// Index lists workspaces' domain claims, a page at a time, narrowed by ?q=,
// for an instance admin to verify or revoke by hand.
func Index(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageAccounts()); err != nil {
		return web.Fail(err)
	}
	if err := scope.Outside(r); err != nil {
		return web.Fail(err)
	}
	type claim struct {
		ID           int64      `json:"id"`
		Domain       string     `json:"domain"`
		Workspace    string     `json:"workspace"`
		VerifiedAt   *time.Time `json:"verified_at"`
		FailingSince *time.Time `json:"failing_since"`
	}
	search := scope.Search(r)
	claims, err := scope.Matching(db.Table("domain_claims as c"), search, "c.domain", "w.name").
		Join("workspaces as w", "w.id", "=", "c.workspace_id").
		Select("c.id", "c.domain", "w.name as workspace", "c.verified_at", "c.failing_since").
		OrderBy("c.domain").
		OrderBy("c.id").
		Paginate[claim](r, r.Page(scope.PageSize))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Domains", inertia.Props{"claims": scope.Page(claims, search), "q": search})
}

func Verify(r *web.Request) *web.Response {
	claim, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.VerifyDomainByHand(r, claim); errors.Is(err, actions.ErrDomainTaken) {
		return web.Invalid("verify", "Another workspace has verified this domain.")
	} else if err != nil {
		return web.Fail(err)
	}
	return web.Back()
}

func Revoke(r *web.Request) *web.Response {
	claim, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.RevokeDomain(r, claim); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}

func find(r *web.Request) (*models.DomainClaim, error) {
	if err := auth.Authorize(r, models.ManageAccounts()); err != nil {
		return nil, err
	}
	claim, err := model.FromRoute[models.DomainClaim](r, "claim")
	return &claim, err
}
