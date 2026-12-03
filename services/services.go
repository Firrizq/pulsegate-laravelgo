package services

import (
	"context"
	"fmt"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/workflow"

	"app/internal/gateway"
	"app/workflows"
)

type Services struct {
	Gateway *gateway.Engine
}

func New(env *config.Env, app *laravel.App) Services {
	workers := env.Int("PULSEGATE_WORKERS", 8)
	bufferSize := env.Int("PULSEGATE_BUFFER_SIZE", 256)
	timeoutSeconds := env.Int("PULSEGATE_TARGET_TIMEOUT_SECONDS", 5)

	engine := gateway.NewEngine(gateway.Config{
		Workers:       workers,
		BufferSize:    bufferSize,
		TargetTimeout: time.Duration(timeoutSeconds) * time.Second,
		MaxBodyBytes:  gateway.DefaultMaxBodyBytes,
		OnRetry: func(ctx context.Context, req gateway.RetryRequest) error {
			key := fmt.Sprintf("pulsegate.retry.%d", req.WebhookLogID)
			_, err := workflow.StartOnce(ctx, key, workflows.RetryWebhook{
				WebhookLogID:   req.WebhookLogID,
				EndpointID:     req.EndpointID,
				EndpointSlug:   req.EndpointSlug,
				FailedTargets:  req.FailedTargets,
				MaxRetries:     req.MaxRetries,
				InitialAttempt: req.InitialAttempt,
				BackoffSeconds: workflows.DefaultBackoffSeconds,
			})
			return err
		},
	})

	return Services{
		Gateway: engine,
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
