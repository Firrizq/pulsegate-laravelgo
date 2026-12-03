package feature_test

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/workflowtest"

	"app/database/factories"
	"app/models"
	"app/tests"
	"app/workflows"
)

func TestRetryWorkflowBacksOffAndDeliversWhenTargetRecovers(t *testing.T) {
	client := tests.New(t)

	var calls atomic.Int32
	flakyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":"temporary overload"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"recovered":true}`))
	}))
	defer flakyServer.Close()

	endpoint := client.Create(factories.Endpoint, func(e *models.Endpoint) {
		e.Slug = "flaky-payments"
		e.TargetURLs = db.NewJSON([]string{flakyServer.URL})
		e.MaxRetries = 3
	})

	logRecord := client.Create(factories.WebhookLog, func(l *models.WebhookLog) {
		l.EndpointID = endpoint.ID
		l.Status = models.StatusProcessing
		l.Attempts = 1
	})

	run := workflowtest.Start(client, workflows.RetryWebhook{
		WebhookLogID:   logRecord.ID,
		EndpointID:     endpoint.ID,
		EndpointSlug:   endpoint.Slug,
		FailedTargets:  []string{flakyServer.URL},
		MaxRetries:     3,
		InitialAttempt: 1,
		BackoffSeconds: []int{10, 60, 300},
	})

	run.AssertSleeping()

	// First backoff: 10s -> retry attempt #2 fails with 503...
	client.Travel(10 * time.Second)
	run.Advance().AssertSleeping()

	// Second backoff: 60s -> retry attempt #3 succeeds with 200...
	client.Travel(60 * time.Second)
	run.Advance().AssertCompleted()

	updated, err := model.Query[models.WebhookLog]().
		WithQuery("delivery_attempts", func(q *model.Builder[models.DeliveryAttempt]) *model.Builder[models.DeliveryAttempt] {
			return q.OrderBy("attempt_number")
		}).
		Find(client.Context(), logRecord.ID)
	if err != nil {
		t.Fatalf("reload webhook log: %v", err)
	}

	if updated.Status != models.StatusDelivered {
		t.Fatalf("expected status delivered after recovery, got %s", updated.Status)
	}
	if updated.Attempts != 3 {
		t.Fatalf("expected attempts=3, got %d", updated.Attempts)
	}
	if len(updated.DeliveryAttempts) != 2 {
		t.Fatalf("expected 2 retry delivery_attempts, got %d", len(updated.DeliveryAttempts))
	}
	if updated.DeliveryAttempts[0].AttemptNumber != 2 || updated.DeliveryAttempts[0].Succeeded {
		t.Fatalf("expected attempt #2 failure, got %+v", updated.DeliveryAttempts[0])
	}
	if updated.DeliveryAttempts[1].AttemptNumber != 3 || !updated.DeliveryAttempts[1].Succeeded {
		t.Fatalf("expected attempt #3 success, got %+v", updated.DeliveryAttempts[1])
	}
}

func TestRetryWorkflowMarksFailedAfterMaxRetriesExhausted(t *testing.T) {
	client := tests.New(t)

	downServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"persistent 500"}`))
	}))
	defer downServer.Close()

	endpoint := client.Create(factories.Endpoint, func(e *models.Endpoint) {
		e.Slug = "always-failing"
		e.TargetURLs = db.NewJSON([]string{downServer.URL})
		e.MaxRetries = 3
	})

	logRecord := client.Create(factories.WebhookLog, func(l *models.WebhookLog) {
		l.EndpointID = endpoint.ID
		l.Status = models.StatusProcessing
		l.Attempts = 1
	})

	run := workflowtest.Start(client, workflows.RetryWebhook{
		WebhookLogID:   logRecord.ID,
		EndpointID:     endpoint.ID,
		EndpointSlug:   endpoint.Slug,
		FailedTargets:  []string{downServer.URL},
		MaxRetries:     3,
		InitialAttempt: 1,
		BackoffSeconds: []int{10, 60, 300},
	})

	run.AssertSleeping()
	client.Travel(10 * time.Second)
	run.Advance().AssertSleeping()

	client.Travel(60 * time.Second)
	run.Advance().AssertSleeping()

	client.Travel(300 * time.Second)
	run.Advance().AssertCompleted()

	updated, err := model.Query[models.WebhookLog]().
		With("delivery_attempts").
		Find(client.Context(), logRecord.ID)
	if err != nil {
		t.Fatalf("reload webhook log: %v", err)
	}

	if updated.Status != models.StatusFailed {
		t.Fatalf("expected status failed after max retries, got %s", updated.Status)
	}
	if updated.Attempts != 4 {
		t.Fatalf("expected attempts=4 (1 initial + 3 retries), got %d", updated.Attempts)
	}
	if len(updated.DeliveryAttempts) != 3 {
		t.Fatalf("expected 3 retry delivery_attempts, got %d", len(updated.DeliveryAttempts))
	}
}
