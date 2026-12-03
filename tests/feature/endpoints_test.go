package feature_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/database/factories"
	"app/models"
	"app/services"
	"app/tests"
)

func TestEndpointsCRUDAndSyntheticTestWebhook(t *testing.T) {
	client := tests.New(t)

	sinkServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer sinkServer.Close()

	created := client.PostJSON("/api/endpoints", map[string]any{
		"name":        "Orders Pipeline",
		"slug":        "orders-pipeline",
		"target_urls": []string{sinkServer.URL},
		"max_retries": 3,
		"is_active":   true,
	}).AssertStatus(http.StatusCreated).JSON[models.Endpoint]()

	endpointID := created.ID

	client.AssertDatabaseHas("endpoints", db.Values{
		"id":   endpointID,
		"slug": "orders-pipeline",
	})

	client.GetJSON("/api/endpoints").AssertOK()

	client.PostJSON(fmt.Sprintf("/api/endpoints/%d/test", endpointID), map[string]any{
		"event": "order.shipped",
	}).AssertStatus(http.StatusAccepted)

	drainCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := services.From(client.Context()).Gateway.Shutdown(drainCtx); err != nil {
		t.Fatalf("drain gateway: %v", err)
	}

	client.GetJSON("/api/logs").AssertOK()
	client.GetJSON("/api/metrics").AssertOK()

	client.PatchJSON(fmt.Sprintf("/api/endpoints/%d", endpointID), map[string]any{
		"is_active": false,
	}).AssertOK()

	client.AssertDatabaseHas("endpoints", db.Values{
		"id":        endpointID,
		"is_active": false,
	})

	client.DeleteJSON(fmt.Sprintf("/api/endpoints/%d", endpointID)).AssertNoContent()
	client.AssertDatabaseMissing("endpoints", db.Values{"id": endpointID})
}

func TestDashboardPageRendersAndTickSnapshotsMetrics(t *testing.T) {
	client := tests.New(t)
	_ = client.Create(factories.Endpoint, func(e *models.Endpoint) {
		e.Slug = "dashboard-demo"
	})

	if err := client.Tick("pulsegate-metrics"); err != nil {
		t.Fatalf("run pulsegate-metrics tick: %v", err)
	}

	snap := services.From(client.Context()).Gateway.Snapshot()
	if len(snap.History) == 0 {
		t.Fatalf("expected tick to record a telemetry snapshot in history")
	}

	client.Get("/").
		AssertOK().
		AssertInertia("Dashboard")
}
