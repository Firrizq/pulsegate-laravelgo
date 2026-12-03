package gateway

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"

	"app/events"
	"app/models"
)

var (
	ErrShuttingDown = errors.New("gateway: engine is shutting down")
	ErrQueueFull    = errors.New("gateway: dispatch buffer is full")
)

type RetryRequest struct {
	WebhookLogID   int64
	EndpointID     int64
	EndpointSlug   string
	FailedTargets  []string
	MaxRetries     int
	InitialAttempt int
}

type DispatchJob struct {
	Ctx          context.Context
	WebhookLogID int64
	EndpointID   int64
	EndpointSlug string
	Event        string
	Payload      []byte
	Targets      []string
	Secret       string
	MaxRetries   int
}

type Config struct {
	Workers       int
	BufferSize    int
	TargetTimeout time.Duration
	MaxBodyBytes  int64
	HTTPClient    *http.Client
	OnRetry       func(ctx context.Context, req RetryRequest) error
	ProcessFunc   func(ctx context.Context, job DispatchJob) error
}

type Engine struct {
	cfg        Config
	metrics    *Metrics
	httpClient *http.Client
	jobs       chan DispatchJob

	mu        sync.RWMutex
	started   bool
	closing   bool
	runCtx    context.Context
	runCancel context.CancelFunc
	wg        sync.WaitGroup
}

func NewEngine(cfg Config) *Engine {
	if cfg.Workers <= 0 {
		cfg.Workers = 8
	}
	if cfg.BufferSize <= 0 {
		cfg.BufferSize = 256
	}
	if cfg.TargetTimeout <= 0 {
		cfg.TargetTimeout = DefaultTargetTimeout
	}
	if cfg.MaxBodyBytes <= 0 {
		cfg.MaxBodyBytes = DefaultMaxBodyBytes
	}
	client := cfg.HTTPClient
	if client == nil {
		client = defaultHTTPClient()
	}

	return &Engine{
		cfg:        cfg,
		metrics:    NewMetrics(),
		httpClient: client,
		jobs:       make(chan DispatchJob, cfg.BufferSize),
	}
}

func (e *Engine) Start(parent context.Context) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.startLocked(parent)
}

func (e *Engine) startLocked(parent context.Context) {
	if e.started || e.closing {
		return
	}
	if parent == nil {
		parent = context.Background()
	}
	e.runCtx, e.runCancel = context.WithCancel(parent)
	e.started = true

	for range e.cfg.Workers {
		e.wg.Add(1)
		go e.worker()
	}
}

func (e *Engine) Enqueue(job DispatchJob) error {
	e.mu.Lock()
	if e.closing {
		e.mu.Unlock()
		return ErrShuttingDown
	}
	if !e.started {
		e.startLocked(context.Background())
	}

	select {
	case e.jobs <- job:
		e.metrics.IncReceived()
		e.mu.Unlock()
		return nil
	default:
		e.mu.Unlock()
		return ErrQueueFull
	}
}

func (e *Engine) Shutdown(ctx context.Context) error {
	e.mu.Lock()
	if e.closing {
		e.mu.Unlock()
		return nil
	}
	e.closing = true
	wasStarted := e.started
	if wasStarted {
		close(e.jobs)
	}
	cancel := e.runCancel
	e.mu.Unlock()

	if !wasStarted {
		e.httpClient.CloseIdleConnections()
		return nil
	}

	done := make(chan struct{})
	go func() {
		e.wg.Wait()
		close(done)
	}()

	var err error
	select {
	case <-done:
	case <-ctx.Done():
		if cancel != nil {
			cancel()
		}
		<-done
		err = ctx.Err()
	}

	if cancel != nil {
		cancel()
	}
	e.httpClient.CloseIdleConnections()
	return err
}

func (e *Engine) HTTPClient() *http.Client {
	return e.httpClient
}

func (e *Engine) Metrics() *Metrics {
	return e.metrics
}

func (e *Engine) Snapshot() TelemetrySnapshot {
	return e.metrics.Snapshot(len(e.jobs), cap(e.jobs), e.cfg.Workers)
}

func (e *Engine) TickSnapshot(ctx context.Context) TelemetrySnapshot {
	snap := e.metrics.RecordSnapshot(len(e.jobs), cap(e.jobs), e.cfg.Workers, time.Now().UTC())

	_ = event.Dispatch(ctx, events.MetricsSnapshot{
		Received:      snap.Received,
		Delivered:     snap.Delivered,
		Failed:        snap.Failed,
		Retried:       snap.Retried,
		InFlight:      snap.InFlight,
		QueueDepth:    snap.QueueDepth,
		QueueCapacity: snap.QueueCapacity,
		Workers:       snap.Workers,
		AvgLatencyMs:  snap.AvgLatencyMs,
		LastLatencyMs: snap.LastLatencyMs,
		RecordedAt:    time.Now().UTC(),
	})

	return snap
}

func (e *Engine) worker() {
	defer e.wg.Done()

	for job := range e.jobs {
		e.executeJob(job)
	}
}

func (e *Engine) executeJob(job DispatchJob) {
	e.metrics.IncInFlight()
	defer e.metrics.DecInFlight()

	ctx := job.Ctx
	if ctx == nil {
		ctx = e.runCtx
	} else {
		// Derive cancellation from engine shutdown while keeping the job's app/tx values...
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		stopCancel := context.AfterFunc(e.runCtx, cancel)
		defer func() {
			stopCancel()
			cancel()
		}()
	}

	if e.cfg.ProcessFunc != nil {
		if err := e.cfg.ProcessFunc(ctx, job); err != nil {
			e.metrics.IncFailed()
		} else {
			e.metrics.IncDelivered()
		}
		return
	}

	if err := e.processPersistedJob(ctx, job); err != nil {
		slog.ErrorContext(ctx, "PulseGate delivery failed", "webhook_log_id", job.WebhookLogID, "error", err)
	}
}

func (e *Engine) processPersistedJob(ctx context.Context, job DispatchJob) error {
	now := date.Now(ctx)

	_, err := model.Query[models.WebhookLog]().
		WhereEq("id", job.WebhookLogID).
		Update(ctx, db.Values{
			"status":   models.StatusProcessing,
			"attempts": 1,
		})
	if err != nil {
		return fmt.Errorf("gateway: mark processing: %w", err)
	}
	e.broadcastUpdate(ctx, job, models.StatusProcessing, 1, now)

	results := DeliverTargets(ctx, e.httpClient, DeliveryOptions{
		WebhookLogID:  job.WebhookLogID,
		EndpointSlug:  job.EndpointSlug,
		Event:         job.Event,
		Payload:       job.Payload,
		Targets:       job.Targets,
		Secret:        job.Secret,
		AttemptNumber: 1,
		TargetTimeout: e.cfg.TargetTimeout,
		MaxBodyBytes:  e.cfg.MaxBodyBytes,
	})

	for _, r := range results {
		e.metrics.RecordLatency(r.Duration)
	}

	if err := PersistAttempts(ctx, job.WebhookLogID, results); err != nil {
		return err
	}

	var retryableTargets []string
	var errMessages []string
	allSucceeded := true

	for _, r := range results {
		if !r.Succeeded {
			allSucceeded = false
			if r.ErrorMessage != nil {
				errMessages = append(errMessages, fmt.Sprintf("%s: %s", r.TargetURL, *r.ErrorMessage))
			}
			if r.Retryable {
				retryableTargets = append(retryableTargets, r.TargetURL)
			}
		}
	}

	if allSucceeded {
		deliveredAt := date.Now(ctx)
		_, err = model.Query[models.WebhookLog]().
			WhereEq("id", job.WebhookLogID).
			Update(ctx, db.Values{
				"status":       models.StatusDelivered,
				"attempts":     1,
				"last_error":   nil,
				"delivered_at": deliveredAt,
			})
		if err != nil {
			return fmt.Errorf("gateway: mark delivered: %w", err)
		}
		e.metrics.IncDelivered()
		e.broadcastUpdate(ctx, job, models.StatusDelivered, 1, deliveredAt)
		return nil
	}

	combinedErr := strings.Join(errMessages, "; ")

	if len(retryableTargets) > 0 && job.MaxRetries > 0 && e.cfg.OnRetry != nil {
		_, err = model.Query[models.WebhookLog]().
			WhereEq("id", job.WebhookLogID).
			Update(ctx, db.Values{
				"status":     models.StatusProcessing,
				"attempts":   1,
				"last_error": combinedErr,
			})
		if err != nil {
			return fmt.Errorf("gateway: update retry state: %w", err)
		}

		e.metrics.IncRetried()
		if retryErr := e.cfg.OnRetry(ctx, RetryRequest{
			WebhookLogID:   job.WebhookLogID,
			EndpointID:     job.EndpointID,
			EndpointSlug:   job.EndpointSlug,
			FailedTargets:  retryableTargets,
			MaxRetries:     job.MaxRetries,
			InitialAttempt: 1,
		}); retryErr != nil {
			slog.WarnContext(ctx, "PulseGate retry workflow failed to start; marking failed", "webhook_log_id", job.WebhookLogID, "error", retryErr)
		} else {
			e.broadcastUpdate(ctx, job, models.StatusProcessing, 1, date.Now(ctx))
			return nil
		}
	}

	_, err = model.Query[models.WebhookLog]().
		WhereEq("id", job.WebhookLogID).
		Update(ctx, db.Values{
			"status":     models.StatusFailed,
			"attempts":   1,
			"last_error": combinedErr,
		})
	if err != nil {
		return fmt.Errorf("gateway: mark failed: %w", err)
	}
	e.metrics.IncFailed()
	e.broadcastUpdate(ctx, job, models.StatusFailed, 1, date.Now(ctx))
	return nil
}

func (e *Engine) broadcastUpdate(ctx context.Context, job DispatchJob, status models.WebhookStatus, attempts int, at time.Time) {
	_ = event.Dispatch(ctx, events.WebhookUpdated{
		WebhookLogID: job.WebhookLogID,
		EndpointSlug: job.EndpointSlug,
		Event:        job.Event,
		Status:       string(status),
		Attempts:     attempts,
		UpdatedAt:    at,
	})
}
