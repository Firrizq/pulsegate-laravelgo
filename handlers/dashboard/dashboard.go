package dashboard

import (
	"context"
	"time"

	"go.laravel.com/broadcast"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/events"
	"app/models"
)

func Show(r *web.Request) *web.Response {
	cfg := config.From(r)
	reverbConn := cfg.Broadcasting.Connections["reverb"]
	reverbEnabled := cfg.Broadcasting.Connection == "reverb" && reverbConn.Key != ""

	channel := broadcast.Public(events.PulseGateChannel)

	endpointsProp := inertia.Lazy(func(ctx context.Context) ([]models.Endpoint, error) {
		return model.Query[models.Endpoint]().
			WithCount("webhook_logs").
			OrderByDesc("id").
			Get(ctx)
	}).LiveOn(channel, events.WebhookUpdated{}).Throttle(time.Second)

	logsProp := inertia.Lazy(func(ctx context.Context) ([]models.WebhookLog, error) {
		return model.Query[models.WebhookLog]().
			With("endpoint").
			WithQuery("delivery_attempts", func(aq *model.Builder[models.DeliveryAttempt]) *model.Builder[models.DeliveryAttempt] {
				return aq.OrderBy("attempt_number").OrderBy("id")
			}).
			OrderByDesc("id").
			Limit(30).
			Get(ctx)
	}).LiveOn(channel, events.WebhookUpdated{}).Throttle(time.Second)

	metricsProp := inertia.Lazy(func(ctx context.Context) (actions.TelemetryResponse, error) {
		return actions.CollectTelemetry(ctx)
	}).LiveOn(channel, events.WebhookUpdated{}, events.MetricsSnapshot{}).Throttle(time.Second)

	return inertia.Render("Dashboard", inertia.Props{
		"endpoints":     endpointsProp,
		"logs":          logsProp,
		"metrics":       metricsProp,
		"appUrl":        cfg.App.URL,
		"reverbEnabled": reverbEnabled,
	})
}
