package actions

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/models"
)

var handleJunk = regexp.MustCompile(`[^a-z0-9_-]+`)

// FreeHandle turns the first usable of the candidates (a username, an email
// address) into a handle no user has yet: lowercase letters, digits, _ and -,
// with a number added on a clash.
func FreeHandle(ctx context.Context, candidates ...string) (string, error) {
	base := "user"
	for _, c := range candidates {
		if h := cleanHandle(c); len(h) >= 2 {
			base = h
			break
		}
	}

	handle := base
	for n := 2; ; n++ {
		taken, err := model.Query[models.User]().WhereEq("handle", handle).Exists(ctx)
		if err != nil || !taken {
			return handle, err
		}
		suffix := strconv.Itoa(n)
		handle = base[:min(len(base), 32-len(suffix))] + suffix
	}
}

func cleanHandle(s string) string {
	s, _, _ = strings.Cut(s, "@")
	s = handleJunk.ReplaceAllString(strings.ToLower(s), "_")
	s = strings.Trim(s, "_-")
	return s[:min(len(s), 32)]
}

// CreateUser makes an account that signs in with a password.
func CreateUser(ctx context.Context, name, email, password string, admin bool) (*models.User, error) {
	hashed, err := hash.Make(ctx, password)
	if err != nil {
		return nil, err
	}
	handle, err := FreeHandle(ctx, name, email)
	if err != nil {
		return nil, err
	}
	first, err := FirstAccount(ctx)
	if err != nil {
		return nil, err
	}

	now := date.Now(ctx)
	user := models.User{
		Name:            name,
		Handle:          handle,
		Email:           email,
		EmailVerifiedAt: &now,
		Password:        &hashed,
		IsAdmin:         admin || first,
	}
	return &user, model.Create(ctx, &user)
}

// FirstAccount reports whether the install has no accounts yet: the first
// one, however it's made, becomes an instance admin.
func FirstAccount(ctx context.Context) (bool, error) {
	anyone, err := model.Query[models.User]().Exists(ctx)
	return !anyone, err
}

// NamingProject is a project whose config names a handle.
type NamingProject struct {
	Workspace string `db:"workspace" json:"workspace"`
	Slug      string `db:"slug" json:"slug"`
	Key       string `db:"key" json:"key"`
	Name      string `db:"name" json:"name"`
	// Maintains is whether the user may change its config.
	Maintains bool `db:"maintains" json:"maintains"`
}

// ProjectsNaming are the projects the user can open whose config in effect
// names handle as a quoted string, as its queries, defaults and functions do.
func ProjectsNaming(ctx context.Context, user *models.User, handle string) ([]NamingProject, error) {
	return db.Select[NamingProject](ctx, `
		select w.name as workspace, w.slug, p.key, p.name,
			(m.role = 'admin' or coalesce(pu.role = 'maintainer', false)) as maintains
		from projects p
		join workspaces w on w.id = p.workspace_id
		join user_workspace m on m.workspace_id = p.workspace_id and m.user_id = ?
		left join project_user pu on pu.project_id = p.id and pu.user_id = m.user_id
		join project_configs c on c.project_id = p.id and c.version = p.config_version
		where (not p.restricted or m.role = 'admin' or pu.user_id is not null)
			and (strpos(c.source, '"' || ? || '"') > 0 or strpos(c.source, '''' || ? || '''') > 0)
		order by w.name, p.name, p.id`, user.ID, handle, handle)
}
