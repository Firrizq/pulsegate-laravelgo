package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createEndpointsTable(ctx context.Context) error {
	return schema.Create(ctx, "endpoints", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("slug").Unique()
		table.JSONB("target_urls").Default("[]")
		table.String("secret").Nullable()
		table.Integer("max_retries").Default(3)
		table.Boolean("is_active").Default(true)
		table.Timestamps()
	})
}
