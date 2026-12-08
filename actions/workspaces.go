package actions

import (
	"context"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"

	"app/models"
)

// CreateWorkspace creates a workspace with its creator as its first admin.
func CreateWorkspace(ctx context.Context, creator *models.User, name string) (*models.Workspace, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (*models.Workspace, error) {
		slug, err := freeSlug(ctx, name)
		if err != nil {
			return nil, err
		}

		workspace := models.Workspace{Name: name, Slug: slug}
		if err := model.Create(ctx, &workspace); err != nil {
			return nil, err
		}

		err = model.AttachWith(ctx, &workspace, "users", map[int64]db.Values{creator.ID: {"role": models.Admin}})
		return &workspace, err
	})
}

func freeSlug(ctx context.Context, name string) (string, error) {
	base := str.Slug(name)
	if base == "" {
		base = "workspace"
	}

	slug := base
	for n := 2; ; n++ {
		taken, err := model.Query[models.Workspace]().WhereEq("slug", slug).Exists(ctx)
		if err != nil || !taken {
			return slug, err
		}
		slug = base + "-" + strconv.Itoa(n)
	}
}
