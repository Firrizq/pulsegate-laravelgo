package hooks

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/internal/gateway"
	"app/models"
)

const maxHookBodyBytes = 2 << 20

type AcceptedResponse struct {
	LogID    int64                `json:"log_id"`
	Endpoint string               `json:"endpoint"`
	Status   models.WebhookStatus `json:"status"`
	Event    string               `json:"event"`
}

func Store(r *web.Request) *web.Response {
	slug := strings.TrimSpace(r.PathValue("slug"))
	if slug == "" {
		return web.JSON(map[string]any{"error": "missing endpoint slug"}).WithStatus(http.StatusNotFound)
	}

	endpoint, err := model.Query[models.Endpoint]().WhereEq("slug", slug).First(r)
	if err != nil {
		if db.IsNotFound(err) {
			return web.JSON(map[string]any{
				"error":    "endpoint not found",
				"endpoint": slug,
			}).WithStatus(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	if !endpoint.IsActive {
		return web.JSON(map[string]any{
			"error":    "endpoint is inactive",
			"endpoint": endpoint.Slug,
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	payload, rawBytes, err := decodePayload(r.Body)
	if err != nil {
		return web.JSON(map[string]any{
			"error":  "invalid JSON payload",
			"detail": err.Error(),
		}).WithStatus(http.StatusBadRequest)
	}

	eventName := resolveEventName(r, payload)
	headers := captureHeaders(r.Header)

	logRecord, err := actions.IngestWebhook(r, endpoint, eventName, payload, rawBytes, headers)
	if err != nil {
		if errors.Is(err, gateway.ErrShuttingDown) || errors.Is(err, gateway.ErrQueueFull) {
			return web.JSON(map[string]any{
				"error":  err.Error(),
				"log_id": logRecord.ID,
			}).WithStatus(http.StatusServiceUnavailable)
		}
		return web.Fail(err)
	}

	return web.JSON(AcceptedResponse{
		LogID:    logRecord.ID,
		Endpoint: endpoint.Slug,
		Status:   logRecord.Status,
		Event:    logRecord.Event,
	}).WithStatus(http.StatusAccepted)
}

func decodePayload(body io.Reader) (map[string]any, []byte, error) {
	if body == nil {
		return nil, nil, errors.New("request body is empty")
	}

	var buf bytes.Buffer
	tee := io.TeeReader(io.LimitReader(body, maxHookBodyBytes+1), &buf)
	dec := json.NewDecoder(tee)
	dec.UseNumber()

	var payload map[string]any
	if err := dec.Decode(&payload); err != nil {
		return nil, nil, err
	}
	if payload == nil {
		return nil, nil, errors.New("JSON body must be an object")
	}
	if int64(buf.Len()) > maxHookBodyBytes {
		return nil, nil, errors.New("payload exceeds 2 MiB limit")
	}

	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return nil, nil, errors.New("unexpected trailing tokens after JSON object")
	}

	return payload, bytes.TrimSpace(buf.Bytes()), nil
}

func resolveEventName(r *web.Request, payload map[string]any) string {
	if h := strings.TrimSpace(r.Header.Get("X-PulseGate-Event")); h != "" {
		return h
	}
	if v, ok := payload["event"].(string); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	if v, ok := payload["type"].(string); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return "webhook.received"
}

func captureHeaders(h http.Header) map[string]string {
	captured := make(map[string]string)
	for key, values := range h {
		lower := strings.ToLower(key)
		if lower == "content-type" || lower == "user-agent" || strings.HasPrefix(lower, "x-") {
			if len(values) > 0 {
				captured[key] = values[0]
			}
		}
	}
	return captured
}
