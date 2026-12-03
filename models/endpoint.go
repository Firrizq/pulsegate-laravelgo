package models

import (
	"time"

	"go.laravel.com/db"
)

type Endpoint struct {
	ID         int64             `json:"id"`
	Name       string            `json:"name"`
	Slug       string            `json:"slug"`
	TargetURLs db.JSON[[]string] `json:"target_urls" db:"target_urls"`
	Secret     *string           `json:"secret"`
	MaxRetries int               `json:"max_retries"`
	IsActive   bool              `json:"is_active"`
	CreatedAt  time.Time         `json:"created_at"`
	UpdatedAt  time.Time         `json:"updated_at"`

	WebhookLogsCount *int         `json:"webhook_logs_count,omitzero" model:"count"`
	WebhookLogs      []WebhookLog `json:"webhook_logs,omitzero" model:"has_many"`
}
