package identityproviders

import (
	"database/sql"
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/scope"
	"app/models"
)

type Provider struct {
	Issuer       string               `json:"issuer"`
	ClientID     string               `json:"client_id"`
	ClientSecret string               `json:"client_secret"`
	JoinRole     models.WorkspaceRole `json:"join_role"`
	RequireSSO   bool                 `json:"require_sso"`
	Enabled      bool                 `json:"enabled"`
}

// Rules are for a provider that's on: turning it off saves nothing else.
func (f *Provider) Rules() validation.Rules {
	if !f.Enabled {
		return validation.For(f)
	}
	return validation.For(f,
		rule.Field(&f.Issuer, rule.Required, rule.URL, rule.Max(255)),
		rule.Field(&f.ClientID, rule.Required, rule.Max(255)),
		rule.Field(&f.JoinRole, rule.Required, rule.In(models.Admin, models.Member)),
	)
}

// Edit shows the workspace's single sign-on: its provider, without the
// secret, and its domain claims with the records that verify them.
func Edit(r *web.Request) *web.Response {
	workspace, err := manage(r)
	if err != nil {
		return web.Fail(err)
	}
	var provider any
	p, err := model.Query[models.IdentityProvider]().WhereEq("workspace_id", workspace.ID).First(r)
	if err == nil {
		provider = map[string]any{"issuer": p.Issuer, "client_id": p.ClientID, "join_role": p.JoinRole, "require_sso": p.RequireSSO, "enabled": p.Enabled}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return web.Fail(err)
	}
	claims, err := model.Query[models.DomainClaim]().WhereEq("workspace_id", workspace.ID).OrderBy("domain").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	domains := make([]map[string]any, len(claims))
	for i, c := range claims {
		domains[i] = map[string]any{
			"id": c.ID, "domain": c.Domain, "verified": c.VerifiedAt != nil, "failing": c.FailingSince != nil,
			"record": actions.ChallengeName(&c), "value": actions.ChallengeValue(&c),
		}
	}
	return inertia.Render("Workspaces/SSO", inertia.Props{
		"provider": provider,
		"domains":  domains,
		"callback": config.From(r).App.URL + "/auth/oidc/callback",
	})
}

// Update sets the workspace's single sign-on provider. A blank secret keeps
// the one saved before. Switched off, the provider keeps its settings but
// signs no one in.
func Update(r *web.Request) *web.Response {
	workspace, err := manage(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Provider]()
	if err != nil {
		return web.Fail(err)
	}
	if !form.Enabled {
		_, err := db.Table("identity_providers").WhereEq("workspace_id", workspace.ID).Update(r, db.Values{"enabled": false})
		if err != nil {
			return web.Fail(err)
		}
		return web.Back()
	}
	existing, err := model.Query[models.IdentityProvider]().WhereEq("workspace_id", workspace.ID).First(r)
	if errors.Is(err, sql.ErrNoRows) {
		if form.ClientSecret == "" {
			return web.Invalid("client_secret", "The client secret field is required.")
		}
		err = model.Create(r, &models.IdentityProvider{
			WorkspaceID: workspace.ID, Issuer: form.Issuer, ClientID: form.ClientID,
			ClientSecret: crypt.NewEncrypted(form.ClientSecret), JoinRole: form.JoinRole, RequireSSO: form.RequireSSO, Enabled: true,
		})
		if err != nil {
			return web.Fail(err)
		}
		return web.Back()
	}
	if err != nil {
		return web.Fail(err)
	}
	values := db.Values{"issuer": form.Issuer, "client_id": form.ClientID, "join_role": form.JoinRole, "require_sso": form.RequireSSO, "enabled": true}
	if form.ClientSecret != "" {
		values["client_secret"] = form.ClientSecret
	}
	if err := model.Update(r, &existing, values); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}

func manage(r *web.Request) (*models.Workspace, error) {
	workspace, err := scope.Workspace(r)
	if err != nil {
		return nil, err
	}
	return workspace, auth.Authorize(r, models.ManageWorkspace(workspace))
}
