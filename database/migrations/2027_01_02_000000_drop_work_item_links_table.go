package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// dropWorkItemLinksTable removes the links work item fields with an inverse
// replaced before any release had them.
func dropWorkItemLinksTable(ctx context.Context) error {
	return schema.DropIfExists(ctx, "work_item_links")
}
