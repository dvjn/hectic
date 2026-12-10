package domainclaims

import (
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/scope"
	"app/models"
)

const takenMessage = "Another workspace has verified this domain."

type Claim struct {
	Domain string `json:"domain"`
}

func (f *Claim) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Domain, rule.Required, rule.Max(253)))
}

// Store claims an email domain for the workspace, to verify with a TXT record.
func Store(r *web.Request) *web.Response {
	workspace, err := manage(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Claim]()
	if err != nil {
		return web.Fail(err)
	}
	_, err = actions.ClaimDomain(r, workspace, form.Domain)
	switch {
	case errors.Is(err, actions.ErrInvalidDomain):
		return web.Invalid("domain", "Enter a domain like example.com.")
	case errors.Is(err, actions.ErrDomainClaimed):
		return web.Invalid("domain", "Already added.")
	case errors.Is(err, actions.ErrDomainTaken):
		return web.Invalid("domain", takenMessage)
	case err != nil:
		return web.Fail(err)
	}
	return web.Back()
}

// Verify looks the claim's TXT record up now.
func Verify(r *web.Request) *web.Response {
	_, claim, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	err = actions.VerifyDomain(r, claim)
	switch {
	case errors.Is(err, actions.ErrRecordNotFound):
		return web.Invalid("verify", "TXT record not found. DNS changes can take a while.")
	case errors.Is(err, actions.ErrDomainTaken):
		return web.Invalid("verify", takenMessage)
	case err != nil:
		return web.Invalid("verify", "DNS lookup failed. Try again.")
	}
	return web.Back()
}

func Destroy(r *web.Request) *web.Response {
	_, claim, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, claim); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}

func manage(r *web.Request) (*models.Workspace, error) {
	workspace, err := scope.Workspace(r)
	if err != nil {
		return nil, err
	}
	return workspace, auth.Authorize(r, models.ManageWorkspace(r, workspace))
}

func find(r *web.Request) (*models.Workspace, *models.DomainClaim, error) {
	workspace, err := manage(r)
	if err != nil {
		return nil, nil, err
	}
	claim, err := model.Query[models.DomainClaim]().WhereEq("workspace_id", workspace.ID).Find(r, r.PathValue("claim"))
	if err != nil {
		return nil, nil, err
	}
	return workspace, &claim, nil
}
