package gateway_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"app/internal/gateway"
)

func TestWorkerPoolProcessesBurstConcurrently(t *testing.T) {
	const (
		workers   = 6
		totalJobs = 40
	)

	var (
		processed atomic.Int64
		active    atomic.Int64
		maxActive atomic.Int64
	)

	engine := gateway.NewEngine(gateway.Config{
		Workers:    workers,
		BufferSize: totalJobs,
		ProcessFunc: func(ctx context.Context, job gateway.DispatchJob) error {
			cur := active.Add(1)
			for {
				prev := maxActive.Load()
				if cur <= prev || maxActive.CompareAndSwap(prev, cur) {
					break
				}
			}
			time.Sleep(10 * time.Millisecond)
			active.Add(-1)
			processed.Add(1)
			return nil
		},
	})

	engine.Start(context.Background())

	for i := range totalJobs {
		if err := engine.Enqueue(gateway.DispatchJob{WebhookLogID: int64(i + 1)}); err != nil {
			t.Fatalf("enqueue job %d: %v", i, err)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := engine.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}

	if got := processed.Load(); got != totalJobs {
		t.Fatalf("expected %d processed jobs, got %d", totalJobs, got)
	}
	if peak := maxActive.Load(); peak > workers {
		t.Fatalf("expected max active <= %d workers, got %d", workers, peak)
	}
	if peak := maxActive.Load(); peak < 2 {
		t.Fatalf("expected concurrent worker execution, peak concurrency was %d", peak)
	}

	snap := engine.Snapshot()
	if snap.Received != totalJobs || snap.Delivered != totalJobs || snap.Failed != 0 || snap.InFlight != 0 {
		t.Fatalf("unexpected telemetry snapshot: %+v", snap)
	}
}

func TestFanOutRunsConcurrentlyAndHonorsPerTargetTimeout(t *testing.T) {
	var sigHeader atomic.Value

	fastServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sigHeader.Store(r.Header.Get("X-PulseGate-Signature"))
		time.Sleep(40 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer fastServer.Close()

	largeBodyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(40 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(strings.Repeat("A", 512)))
	}))
	defer largeBodyServer.Close()

	slowServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer slowServer.Close()

	started := time.Now()
	results := gateway.DeliverTargets(context.Background(), nil, gateway.DeliveryOptions{
		WebhookLogID:  99,
		EndpointSlug:  "payments",
		Event:         "payment.succeeded",
		Payload:       []byte(`{"event":"payment.succeeded"}`),
		Targets:       []string{fastServer.URL, largeBodyServer.URL, slowServer.URL},
		Secret:        "whsec_test",
		AttemptNumber: 1,
		TargetTimeout: 150 * time.Millisecond,
		MaxBodyBytes:  64,
	})
	elapsed := time.Since(started)

	if elapsed > 600*time.Millisecond {
		t.Fatalf("expected concurrent fan-out with 150ms timeout, took %v", elapsed)
	}
	if len(results) != 3 {
		t.Fatalf("expected 3 results, got %d", len(results))
	}

	if !results[0].Succeeded || results[0].StatusCode == nil || *results[0].StatusCode != 200 {
		t.Fatalf("expected fast target to succeed, got %+v", results[0])
	}
	sig, _ := sigHeader.Load().(string)
	if !strings.HasPrefix(sig, "sha256=") || len(sig) < 20 {
		t.Fatalf("expected HMAC sha256 signature header, got %q", sig)
	}

	if !results[1].Succeeded || results[1].ResponseBody == nil || !strings.HasSuffix(*results[1].ResponseBody, "... [truncated]") {
		t.Fatalf("expected truncated body for large target, got %+v", results[1])
	}

	if results[2].Succeeded || !results[2].Retryable || results[2].ErrorMessage == nil {
		t.Fatalf("expected slow target to time out as retryable failure, got %+v", results[2])
	}
}

func TestMetricsThreadSafetyUnderRace(t *testing.T) {
	m := gateway.NewMetrics()
	var wg sync.WaitGroup

	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 100 {
				m.IncReceived()
				m.IncInFlight()
				m.RecordLatency(12 * time.Millisecond)
				m.IncDelivered()
				m.DecInFlight()
				_ = m.Snapshot(2, 64, 8)
			}
		}()
	}

	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 25 {
				_ = m.RecordSnapshot(1, 64, 8, time.Now().UTC())
			}
		}()
	}

	wg.Wait()

	snap := m.Snapshot(0, 64, 8)
	if snap.Received != 800 || snap.Delivered != 800 || snap.InFlight != 0 {
		t.Fatalf("unexpected concurrent metrics totals: %+v", snap)
	}
	if snap.AvgLatencyMs < 11.9 || snap.AvgLatencyMs > 12.1 {
		t.Fatalf("expected avg latency ~12ms, got %v", snap.AvgLatencyMs)
	}
	if len(snap.History) == 0 || len(snap.History) > 30 {
		t.Fatalf("expected bounded history ring buffer, got len %d", len(snap.History))
	}
}

func TestGracefulShutdownDrainsAndRejectsNewJobs(t *testing.T) {
	var completed atomic.Int64

	engine := gateway.NewEngine(gateway.Config{
		Workers:    2,
		BufferSize: 16,
		ProcessFunc: func(ctx context.Context, job gateway.DispatchJob) error {
			time.Sleep(25 * time.Millisecond)
			completed.Add(1)
			return nil
		},
	})
	engine.Start(context.Background())

	for i := range 6 {
		if err := engine.Enqueue(gateway.DispatchJob{WebhookLogID: int64(i + 1)}); err != nil {
			t.Fatalf("enqueue %d: %v", i, err)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := engine.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}

	if got := completed.Load(); got != 6 {
		t.Fatalf("expected all 6 queued jobs to drain, got %d", got)
	}

	if err := engine.Enqueue(gateway.DispatchJob{WebhookLogID: 99}); !errors.Is(err, gateway.ErrShuttingDown) {
		t.Fatalf("expected ErrShuttingDown after shutdown, got %v", err)
	}
}
