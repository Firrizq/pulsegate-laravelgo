package actions

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"

	"app/events"
	"app/internal/gateway"
	"app/models"
	"app/services"
)

type StatusCounts struct {
	TotalLogs       int `json:"total_logs"`
	Queued          int `json:"queued"`
	Processing      int `json:"processing"`
	Delivered       int `json:"delivered"`
	Failed          int `json:"failed"`
	TotalAttempts   int `json:"total_attempts"`
	ActiveEndpoints int `json:"active_endpoints"`
	TotalEndpoints  int `json:"total_endpoints"`
}

type TelemetryResponse struct {
	Engine gateway.TelemetrySnapshot `json:"engine"`
	Counts StatusCounts              `json:"counts"`
}

func IngestWebhook(
	ctx context.Context,
	endpoint models.Endpoint,
	eventName string,
	payload map[string]any,
	payloadBytes []byte,
	headers map[string]string,
) (models.WebhookLog, error) {
	now := date.Now(ctx)
	if eventName == "" {
		eventName = "webhook.received"
	}
	if headers == nil {
		headers = map[string]string{}
	}

	logRecord := models.WebhookLog{
		EndpointID: endpoint.ID,
		Event:      eventName,
		Payload:    db.NewJSON(payload),
		Headers:    db.NewJSON(headers),
		Status:     models.StatusQueued,
		Attempts:   0,
		ReceivedAt: now,
	}
	if err := model.Create(ctx, &logRecord); err != nil {
		return models.WebhookLog{}, fmt.Errorf("actions: persist webhook_log: %w", err)
	}

	secret := ""
	if endpoint.Secret != nil {
		secret = *endpoint.Secret
	}

	job := gateway.DispatchJob{
		Ctx:          context.WithoutCancel(ctx),
		WebhookLogID: logRecord.ID,
		EndpointID:   endpoint.ID,
		EndpointSlug: endpoint.Slug,
		Event:        logRecord.Event,
		Payload:      payloadBytes,
		Targets:      append([]string(nil), endpoint.TargetURLs.V...),
		Secret:       secret,
		MaxRetries:   endpoint.MaxRetries,
	}

	if err := services.From(ctx).Gateway.Enqueue(job); err != nil {
		errMsg := err.Error()
		_, _ = model.Query[models.WebhookLog]().
			WhereEq("id", logRecord.ID).
			Update(ctx, db.Values{
				"status":     models.StatusFailed,
				"last_error": errMsg,
			})
		return logRecord, err
	}

	_ = event.Dispatch(ctx, events.WebhookUpdated{
		WebhookLogID: logRecord.ID,
		EndpointSlug: endpoint.Slug,
		Event:        logRecord.Event,
		Status:       string(models.StatusQueued),
		Attempts:     0,
		UpdatedAt:    now,
	})

	return logRecord, nil
}

func CollectTelemetry(ctx context.Context) (TelemetryResponse, error) {
	totalLogs, err := model.Query[models.WebhookLog]().Count(ctx)
	if err != nil {
		return TelemetryResponse{}, err
	}
	queued, err := model.Query[models.WebhookLog]().WhereEq("status", models.StatusQueued).Count(ctx)
	if err != nil {
		return TelemetryResponse{}, err
	}
	processing, err := model.Query[models.WebhookLog]().WhereEq("status", models.StatusProcessing).Count(ctx)
	if err != nil {
		return TelemetryResponse{}, err
	}
	delivered, err := model.Query[models.WebhookLog]().WhereEq("status", models.StatusDelivered).Count(ctx)
	if err != nil {
		return TelemetryResponse{}, err
	}
	failed, err := model.Query[models.WebhookLog]().WhereEq("status", models.StatusFailed).Count(ctx)
	if err != nil {
		return TelemetryResponse{}, err
	}
	totalAttempts, err := model.Query[models.DeliveryAttempt]().Count(ctx)
	if err != nil {
		return TelemetryResponse{}, err
	}
	totalEndpoints, err := model.Query[models.Endpoint]().Count(ctx)
	if err != nil {
		return TelemetryResponse{}, err
	}
	activeEndpoints, err := model.Query[models.Endpoint]().WhereEq("is_active", true).Count(ctx)
	if err != nil {
		return TelemetryResponse{}, err
	}

	return TelemetryResponse{
		Engine: services.From(ctx).Gateway.Snapshot(),
		Counts: StatusCounts{
			TotalLogs:       totalLogs,
			Queued:          queued,
			Processing:      processing,
			Delivered:       delivered,
			Failed:          failed,
			TotalAttempts:   totalAttempts,
			ActiveEndpoints: activeEndpoints,
			TotalEndpoints:  totalEndpoints,
		},
	}, nil
}
