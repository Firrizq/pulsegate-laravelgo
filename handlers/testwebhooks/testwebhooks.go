package testwebhooks

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/internal/gateway"
	"app/models"
)

type TriggerInput struct {
	Event   string         `json:"event"`
	Payload map[string]any `json:"payload"`
}

func Store(r *web.Request) *web.Response {
	endpoint, err := model.FromRoute[models.Endpoint](r, "endpoint")
	if err != nil {
		return web.Fail(err)
	}
	if !endpoint.IsActive {
		if r.ExpectsJSON() {
			return web.JSON(map[string]any{
				"error":    "endpoint is inactive",
				"endpoint": endpoint.Slug,
			}).WithStatus(http.StatusUnprocessableEntity)
		}
		inertia.Flash(r, "toast", "Endpoint is inactive — enable it before sending test webhooks.")
		return web.Back()
	}

	input, _ := r.Bind[TriggerInput]()
	eventName := strings.TrimSpace(input.Event)
	if eventName == "" {
		eventName = "payment.succeeded"
	}

	payload := input.Payload
	if len(payload) == 0 {
		now := date.Now(r)
		payload = map[string]any{
			"event":        eventName,
			"id":           fmt.Sprintf("evt_%d", now.UnixNano()%1_000_000_000),
			"endpoint":     endpoint.Slug,
			"amount_cents": 12900,
			"currency":     "USD",
			"synthetic":    true,
			"created_at":   now.UTC().Format("2006-01-02T15:04:05Z07:00"),
		}
	}

	rawBytes, err := json.Marshal(payload)
	if err != nil {
		return web.Fail(err)
	}

	logRecord, err := actions.IngestWebhook(r, endpoint, eventName, payload, rawBytes, map[string]string{
		"Content-Type":      "application/json",
		"User-Agent":        "PulseGate-Synthetic/1.0",
		"X-PulseGate-Event": eventName,
	})
	if err != nil {
		if errors.Is(err, gateway.ErrShuttingDown) || errors.Is(err, gateway.ErrQueueFull) {
			return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusServiceUnavailable)
		}
		return web.Fail(err)
	}

	if r.ExpectsJSON() {
		return web.JSON(map[string]any{
			"log_id":   logRecord.ID,
			"endpoint": endpoint.Slug,
			"status":   logRecord.Status,
			"event":    logRecord.Event,
		}).WithStatus(http.StatusAccepted)
	}

	inertia.Flash(r, "toast", fmt.Sprintf("Queued test webhook #%d for /hook/%s.", logRecord.ID, endpoint.Slug))
	return web.Back()
}
