package models

import "time"

type DeliveryAttempt struct {
	ID            int64     `json:"id"`
	WebhookLogID  int64     `json:"webhook_log_id"`
	TargetURL     string    `json:"target_url" db:"target_url"`
	AttemptNumber int       `json:"attempt_number"`
	StatusCode    *int      `json:"status_code"`
	ResponseBody  *string   `json:"response_body"`
	ErrorMessage  *string   `json:"error_message"`
	LatencyMs     int64     `json:"latency_ms"`
	Succeeded     bool      `json:"succeeded"`
	AttemptedAt   time.Time `json:"attempted_at"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`

	WebhookLog *WebhookLog `json:"webhook_log,omitzero" model:"belongs_to"`
}
