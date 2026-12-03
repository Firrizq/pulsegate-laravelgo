package events

import (
	"time"

	"go.laravel.com/broadcast"
)

const PulseGateChannel = "pulsegate"

type WebhookUpdated struct {
	WebhookLogID int64     `json:"webhook_log_id"`
	EndpointSlug string    `json:"endpoint_slug"`
	Event        string    `json:"event"`
	Status       string    `json:"status"`
	Attempts     int       `json:"attempts"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (WebhookUpdated) BroadcastOn() []broadcast.Channel {
	return []broadcast.Channel{broadcast.Public(PulseGateChannel)}
}

func (WebhookUpdated) BroadcastNow() bool {
	return true
}

type MetricsSnapshot struct {
	Received      int64     `json:"received"`
	Delivered     int64     `json:"delivered"`
	Failed        int64     `json:"failed"`
	Retried       int64     `json:"retried"`
	InFlight      int64     `json:"in_flight"`
	QueueDepth    int       `json:"queue_depth"`
	QueueCapacity int       `json:"queue_capacity"`
	Workers       int       `json:"workers"`
	AvgLatencyMs  float64   `json:"avg_latency_ms"`
	LastLatencyMs int64     `json:"last_latency_ms"`
	RecordedAt    time.Time `json:"recorded_at"`
}

func (MetricsSnapshot) BroadcastOn() []broadcast.Channel {
	return []broadcast.Channel{broadcast.Public(PulseGateChannel)}
}

func (MetricsSnapshot) BroadcastNow() bool {
	return true
}
