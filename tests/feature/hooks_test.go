package feature_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/broadcasttest"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/factories"
	"app/events"
	"app/handlers/hooks"
	"app/models"
	"app/services"
	"app/tests"
)

func TestHookReturns404ForUnknownSlug(t *testing.T) {
	client := tests.New(t)

	client.PostJSON("/hook/does-not-exist", map[string]any{"event": "test"}).
		AssertNotFound()
}

func TestHookReturns422ForInactiveEndpoint(t *testing.T) {
	client := tests.New(t)
	endpoint := client.Create(factories.Endpoint.State(factories.Inactive), func(e *models.Endpoint) {
		e.Slug = "paused-hook"
	})

	client.PostJSON("/hook/"+endpoint.Slug, map[string]any{"event": "order.created"}).
		AssertStatus(http.StatusUnprocessableEntity)
}

func TestHookReturns400ForMalformedJSON(t *testing.T) {
	client := tests.New(t)
	endpoint := client.Create(factories.Endpoint, func(e *models.Endpoint) {
		e.Slug = "bad-json-hook"
	})

	client.PostBody("/hook/"+endpoint.Slug, "application/json", []byte(`{"broken": `)).
		AssertStatus(http.StatusBadRequest)
}

func TestHookAcceptsValidPayloadAndFansOutToMultipleTargets(t *testing.T) {
	client := tests.New(t)
	broadcasts := broadcasttest.New(client)

	var hitsA, hitsB atomic.Int32

	targetA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hitsA.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"receiver":"A"}`))
	}))
	defer targetA.Close()

	targetB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hitsB.Add(1)
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"receiver":"B"}`))
	}))
	defer targetB.Close()

	endpoint := client.Create(factories.Endpoint, func(e *models.Endpoint) {
		e.Slug = "payments-fanout"
		e.TargetURLs = db.NewJSON([]string{targetA.URL, targetB.URL})
		e.MaxRetries = 2
	})

	res := client.PostJSON("/hook/"+endpoint.Slug, map[string]any{
		"event":  "invoice.paid",
		"amount": 5000,
	}).AssertStatus(http.StatusAccepted)

	body := res.JSON[hooks.AcceptedResponse]()
	if body.Endpoint != endpoint.Slug {
		t.Fatalf("expected endpoint %q, got %v", endpoint.Slug, body.Endpoint)
	}
	if body.Status != models.StatusQueued {
		t.Fatalf("expected initial status queued, got %v", body.Status)
	}
	if body.Event != "invoice.paid" {
		t.Fatalf("expected event invoice.paid, got %v", body.Event)
	}

	logID := body.LogID

	// Drain worker pool cleanly so fan-out finishes before assertions...
	drainCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := services.From(client.Context()).Gateway.Shutdown(drainCtx); err != nil {
		t.Fatalf("drain gateway: %v", err)
	}

	if hitsA.Load() != 1 || hitsB.Load() != 1 {
		t.Fatalf("expected both targets to receive 1 POST, got A=%d B=%d", hitsA.Load(), hitsB.Load())
	}

	updated, err := model.Query[models.WebhookLog]().
		With("delivery_attempts").
		Find(client.Context(), logID)
	if err != nil {
		t.Fatalf("load webhook log: %v", err)
	}
	if updated.Status != models.StatusDelivered {
		t.Fatalf("expected webhook status delivered, got %s (err=%v)", updated.Status, updated.LastError)
	}
	if len(updated.DeliveryAttempts) != 2 {
		t.Fatalf("expected 2 delivery_attempts, got %d", len(updated.DeliveryAttempts))
	}

	broadcasts.AssertBroadcasted(func(e events.WebhookUpdated, _ broadcasttest.Broadcast) bool {
		return e.WebhookLogID == logID && e.Status == string(models.StatusDelivered)
	})
}
