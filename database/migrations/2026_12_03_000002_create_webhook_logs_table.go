package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createWebhookLogsTable(ctx context.Context) error {
	return schema.Create(ctx, "webhook_logs", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("endpoint_id").Constrained().CascadeOnDelete()
		table.String("event").Default("webhook.received")
		table.JSONB("payload")
		table.JSONB("headers").Default("{}")
		table.String("status").Default("queued")
		table.Integer("attempts").Default(0)
		table.Text("last_error").Nullable()
		table.Timestamp("received_at").UseCurrent()
		table.Timestamp("delivered_at").Nullable()
		table.Timestamps()

		table.Index("endpoint_id", "created_at")
		table.Index("status", "created_at")
	})
}
