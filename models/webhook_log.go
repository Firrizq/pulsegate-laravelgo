package models

import (
	"time"

	"go.laravel.com/db"
)

type WebhookStatus string

const (
	StatusQueued     WebhookStatus = "queued"
	StatusProcessing WebhookStatus = "processing"
	StatusDelivered  WebhookStatus = "delivered"
	StatusFailed     WebhookStatus = "failed"
)

type WebhookLog struct {
	ID          int64                      `json:"id"`
	EndpointID  int64                      `json:"endpoint_id"`
	Event       string                     `json:"event"`
	Payload     db.JSON[map[string]any]    `json:"payload"`
	Headers     db.JSON[map[string]string] `json:"headers"`
	Status      WebhookStatus              `json:"status"`
	Attempts    int                        `json:"attempts"`
	LastError   *string                    `json:"last_error"`
	ReceivedAt  time.Time                  `json:"received_at"`
	DeliveredAt *time.Time                 `json:"delivered_at"`
	CreatedAt   time.Time                  `json:"created_at"`
	UpdatedAt   time.Time                  `json:"updated_at"`

	Endpoint         *Endpoint         `json:"endpoint,omitzero" model:"belongs_to"`
	DeliveryAttempts []DeliveryAttempt `json:"delivery_attempts,omitzero" model:"has_many"`
}
