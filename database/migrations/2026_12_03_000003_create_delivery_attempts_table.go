package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createDeliveryAttemptsTable(ctx context.Context) error {
	return schema.Create(ctx, "delivery_attempts", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("webhook_log_id").Constrained().CascadeOnDelete()
		table.String("target_url").Length(2048)
		table.Integer("attempt_number").Default(1)
		table.Integer("status_code").Nullable()
		table.Text("response_body").Nullable()
		table.Text("error_message").Nullable()
		table.BigInteger("latency_ms").Default(0)
		table.Boolean("succeeded").Default(false)
		table.Timestamp("attempted_at").UseCurrent()
		table.Timestamps()

		table.Index("webhook_log_id", "attempt_number")
	})
}
