package workflows

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
	"go.laravel.com/workflow"

	"app/events"
	"app/internal/gateway"
	"app/models"
)

var DefaultBackoffSeconds = []int{10, 60, 300}

type RetryWebhook struct {
	WebhookLogID   int64    `json:"webhook_log_id"`
	EndpointID     int64    `json:"endpoint_id"`
	EndpointSlug   string   `json:"endpoint_slug"`
	FailedTargets  []string `json:"failed_targets"`
	MaxRetries     int      `json:"max_retries"`
	InitialAttempt int      `json:"initial_attempt"`
	BackoffSeconds []int    `json:"backoff_seconds,omitempty"`
}

func (RetryWebhook) WorkflowName() string {
	return "pulsegate.retry_webhook"
}

type retryStepOutcome struct {
	RemainingTargets []string `json:"remaining_targets"`
	LastError        string   `json:"last_error"`
	AttemptNumber    int      `json:"attempt_number"`
}

func (w RetryWebhook) Handle(run *workflow.Run) error {
	pending := w.FailedTargets
	if len(pending) == 0 || w.MaxRetries <= 0 {
		return nil
	}

	schedule := w.BackoffSeconds
	if len(schedule) == 0 {
		schedule = DefaultBackoffSeconds
	}

	attemptNumber := w.InitialAttempt
	if attemptNumber <= 0 {
		attemptNumber = 1
	}

	lastErr := ""
	for retry := 1; retry <= w.MaxRetries; retry++ {
		delaySeconds := schedule[len(schedule)-1]
		if retry-1 < len(schedule) {
			delaySeconds = schedule[retry-1]
		}

		if err := run.Sleep(
			time.Duration(delaySeconds)*time.Second,
			workflow.Named(fmt.Sprintf("backoff-%d", retry)),
		); err != nil {
			return err
		}

		attemptNumber++
		currentTargets := pending
		currentAttempt := attemptNumber

		outcome, err := run.Step(
			fmt.Sprintf("deliver-retry-%d", retry),
			func(ctx context.Context) (retryStepOutcome, error) {
				return w.deliverRetry(ctx, currentTargets, currentAttempt)
			},
			workflow.Tries(1),
		)
		if err != nil {
			return err
		}

		pending = outcome.RemainingTargets
		lastErr = outcome.LastError

		if len(pending) == 0 {
			return run.Do("mark-delivered", func(ctx context.Context) error {
				return w.markFinalStatus(ctx, models.StatusDelivered, currentAttempt, "")
			})
		}
	}

	finalAttempt := attemptNumber
	finalErr := lastErr
	return run.Do("mark-failed", func(ctx context.Context) error {
		return w.markFinalStatus(ctx, models.StatusFailed, finalAttempt, finalErr)
	})
}

func (w RetryWebhook) deliverRetry(ctx context.Context, targets []string, attemptNumber int) (retryStepOutcome, error) {
	logRecord, err := model.Find[models.WebhookLog](ctx, w.WebhookLogID)
	if err != nil {
		return retryStepOutcome{}, fmt.Errorf("workflows: load webhook_log %d: %w", w.WebhookLogID, err)
	}

	endpoint, err := model.Find[models.Endpoint](ctx, w.EndpointID)
	if err != nil {
		return retryStepOutcome{}, fmt.Errorf("workflows: load endpoint %d: %w", w.EndpointID, err)
	}

	payloadBytes, err := json.Marshal(logRecord.Payload.V)
	if err != nil {
		return retryStepOutcome{}, fmt.Errorf("workflows: marshal payload: %w", err)
	}

	secret := ""
	if endpoint.Secret != nil {
		secret = *endpoint.Secret
	}

	results := gateway.DeliverTargets(ctx, nil, gateway.DeliveryOptions{
		WebhookLogID:  logRecord.ID,
		EndpointSlug:  endpoint.Slug,
		Event:         logRecord.Event,
		Payload:       payloadBytes,
		Targets:       targets,
		Secret:        secret,
		AttemptNumber: attemptNumber,
		TargetTimeout: gateway.DefaultTargetTimeout,
		MaxBodyBytes:  gateway.DefaultMaxBodyBytes,
	})

	if err := gateway.PersistAttempts(ctx, logRecord.ID, results); err != nil {
		return retryStepOutcome{}, err
	}

	var remaining []string
	var errs []string
	for _, r := range results {
		if !r.Succeeded {
			if r.ErrorMessage != nil {
				errs = append(errs, fmt.Sprintf("%s: %s", r.TargetURL, *r.ErrorMessage))
			}
			if r.Retryable {
				remaining = append(remaining, r.TargetURL)
			}
		}
	}

	combinedErr := strings.Join(errs, "; ")
	values := db.Values{"attempts": attemptNumber}
	if combinedErr != "" {
		values["last_error"] = combinedErr
	}
	if _, err := model.Query[models.WebhookLog]().
		WhereEq("id", logRecord.ID).
		Update(ctx, values); err != nil {
		return retryStepOutcome{}, fmt.Errorf("workflows: update attempt count: %w", err)
	}

	_ = event.Dispatch(ctx, events.WebhookUpdated{
		WebhookLogID: logRecord.ID,
		EndpointSlug: endpoint.Slug,
		Event:        logRecord.Event,
		Status:       string(models.StatusProcessing),
		Attempts:     attemptNumber,
		UpdatedAt:    date.Now(ctx),
	})

	return retryStepOutcome{
		RemainingTargets: remaining,
		LastError:        combinedErr,
		AttemptNumber:    attemptNumber,
	}, nil
}

func (w RetryWebhook) markFinalStatus(ctx context.Context, status models.WebhookStatus, attempts int, lastErr string) error {
	now := date.Now(ctx)
	values := db.Values{
		"status":   status,
		"attempts": attempts,
	}
	if status == models.StatusDelivered {
		values["delivered_at"] = now
		values["last_error"] = nil
	} else if lastErr != "" {
		values["last_error"] = lastErr
	}

	if _, err := model.Query[models.WebhookLog]().
		WhereEq("id", w.WebhookLogID).
		Update(ctx, values); err != nil {
		return fmt.Errorf("workflows: mark %s: %w", status, err)
	}

	logRecord, err := model.Find[models.WebhookLog](ctx, w.WebhookLogID)
	eventName := "webhook.received"
	if err == nil {
		eventName = logRecord.Event
	}

	_ = event.Dispatch(ctx, events.WebhookUpdated{
		WebhookLogID: w.WebhookLogID,
		EndpointSlug: w.EndpointSlug,
		Event:        eventName,
		Status:       string(status),
		Attempts:     attempts,
		UpdatedAt:    now,
	})

	return nil
}
