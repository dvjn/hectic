package scope

import (
	"context"
	"net/url"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/pagination"
	"go.laravel.com/web"

	"app/models"
)

// PageSize is how many rows a list page shows at a time.
const PageSize = 50

// pickSize is how many people a picker offers at a time.
const pickSize = 20

// Search is the text a list page is narrowed by, from ?q=.
func Search(r *web.Request) string {
	return strings.TrimSpace(r.URL.Query().Get("q"))
}

// Matching narrows a query to the rows where one of the columns contains the
// text; no text matches every row.
func Matching(q *db.Query, text string, columns ...string) *db.Query {
	if text == "" {
		return q
	}
	return q.WhereGroup(func(q *db.Query) *db.Query {
		for _, column := range columns {
			q = q.OrWhereRaw(column+" ilike ?", containing(text))
		}
		return q
	})
}

func containing(text string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(text) + "%"
}

// Page is one page of a list, whose links to the other pages keep the search.
func Page[T any](p *pagination.Paginator[T], search string) *pagination.Paginator[T] {
	return p.Appends(url.Values{"q": {search}})
}

// People is what a user field's picker offers as someone types, loaded only
// when the picker asks for it in a partial reload: the workspace's members
// whose name or handle contains ?q=.
func People(r *web.Request, workspace *models.Workspace) *inertia.Prop {
	return people(r, "exists (select 1 from user_workspace w where w.user_id = u.id and w.workspace_id = ?)", workspace.ID)
}

// ProjectPeople is People for a picker in a project: only those who can open
// it, so a restricted project offers no one it would hide from.
func ProjectPeople(r *web.Request, s *Project) *inertia.Prop {
	where, args := models.OpensProject("u.id", s.Project)
	return people(r, where, args...)
}

func people(r *web.Request, where string, args ...any) *inertia.Prop {
	return inertia.Optional(func(ctx context.Context) ([]map[string]any, error) {
		people, err := Matching(db.Table("users as u"), Search(r), "u.name", "u.handle").
			WhereRaw(where, args...).
			Select("u.id", "u.handle", "u.name").
			OrderBy("u.name").
			OrderBy("u.id").
			Limit(pickSize).
			Get[models.User](ctx)
		if err != nil {
			return nil, err
		}
		out := make([]map[string]any, len(people))
		for i, u := range people {
			out[i] = userProps(u)
		}
		return out, nil
	})
}

// Handles are the workspace's members with these handles, for a page to show
// a picker's current people by.
func Handles(ctx context.Context, workspace *models.Workspace, handles []string) ([]map[string]any, error) {
	out := []map[string]any{}
	if len(handles) == 0 {
		return out, nil
	}
	people, err := db.Table("users as u").
		Join("user_workspace as w", "w.user_id", "=", "u.id").
		WhereEq("w.workspace_id", workspace.ID).
		WhereIn("u.handle", handles).
		Select("u.id", "u.handle", "u.name").
		Get[models.User](ctx)
	if err != nil {
		return nil, err
	}
	for _, u := range people {
		out = append(out, userProps(u))
	}
	return out, nil
}
