package gateway

import (
	"math"
	"sync"
	"sync/atomic"
	"time"
)

const maxMetricHistory = 30

type MetricPoint struct {
	Timestamp    time.Time `json:"timestamp"`
	Received     int64     `json:"received"`
	Delivered    int64     `json:"delivered"`
	Failed       int64     `json:"failed"`
	InFlight     int64     `json:"in_flight"`
	QueueDepth   int       `json:"queue_depth"`
	AvgLatencyMs float64   `json:"avg_latency_ms"`
}

type TelemetrySnapshot struct {
	Received       int64         `json:"received"`
	Delivered      int64         `json:"delivered"`
	Failed         int64         `json:"failed"`
	Retried        int64         `json:"retried"`
	InFlight       int64         `json:"in_flight"`
	QueueDepth     int           `json:"queue_depth"`
	QueueCapacity  int           `json:"queue_capacity"`
	Workers        int           `json:"workers"`
	AvgLatencyMs   float64       `json:"avg_latency_ms"`
	LastLatencyMs  int64         `json:"last_latency_ms"`
	LastSnapshotAt *time.Time    `json:"last_snapshot_at"`
	History        []MetricPoint `json:"history"`
}

type Metrics struct {
	received       atomic.Int64
	delivered      atomic.Int64
	failed         atomic.Int64
	retried        atomic.Int64
	inFlight       atomic.Int64
	totalLatencyNs atomic.Int64
	latencySamples atomic.Int64

	mu             sync.RWMutex
	lastLatencyMs  int64
	lastSnapshotAt *time.Time
	history        []MetricPoint
}

func NewMetrics() *Metrics {
	return &Metrics{
		history: make([]MetricPoint, 0, maxMetricHistory),
	}
}

func (m *Metrics) IncReceived()  { m.received.Add(1) }
func (m *Metrics) IncDelivered() { m.delivered.Add(1) }
func (m *Metrics) IncFailed()    { m.failed.Add(1) }
func (m *Metrics) IncRetried()   { m.retried.Add(1) }
func (m *Metrics) IncInFlight()  { m.inFlight.Add(1) }
func (m *Metrics) DecInFlight()  { m.inFlight.Add(-1) }

func (m *Metrics) RecordLatency(d time.Duration) {
	if d < 0 {
		d = 0
	}
	m.totalLatencyNs.Add(d.Nanoseconds())
	m.latencySamples.Add(1)

	m.mu.Lock()
	m.lastLatencyMs = d.Milliseconds()
	m.mu.Unlock()
}

func (m *Metrics) avgLatencyMs() float64 {
	samples := m.latencySamples.Load()
	if samples == 0 {
		return 0
	}
	avgMs := float64(m.totalLatencyNs.Load()) / float64(samples) / float64(time.Millisecond)
	return math.Round(avgMs*100) / 100
}

func (m *Metrics) Snapshot(queueDepth, queueCapacity, workers int) TelemetrySnapshot {
	m.mu.RLock()
	lastLatency := m.lastLatencyMs
	var lastSnap *time.Time
	if m.lastSnapshotAt != nil {
		t := *m.lastSnapshotAt
		lastSnap = &t
	}
	history := make([]MetricPoint, len(m.history))
	copy(history, m.history)
	m.mu.RUnlock()

	return TelemetrySnapshot{
		Received:       m.received.Load(),
		Delivered:      m.delivered.Load(),
		Failed:         m.failed.Load(),
		Retried:        m.retried.Load(),
		InFlight:       m.inFlight.Load(),
		QueueDepth:     queueDepth,
		QueueCapacity:  queueCapacity,
		Workers:        workers,
		AvgLatencyMs:   m.avgLatencyMs(),
		LastLatencyMs:  lastLatency,
		LastSnapshotAt: lastSnap,
		History:        history,
	}
}

func (m *Metrics) RecordSnapshot(queueDepth, queueCapacity, workers int, at time.Time) TelemetrySnapshot {
	point := MetricPoint{
		Timestamp:    at,
		Received:     m.received.Load(),
		Delivered:    m.delivered.Load(),
		Failed:       m.failed.Load(),
		InFlight:     m.inFlight.Load(),
		QueueDepth:   queueDepth,
		AvgLatencyMs: m.avgLatencyMs(),
	}

	m.mu.Lock()
	t := at
	m.lastSnapshotAt = &t
	if len(m.history) >= maxMetricHistory {
		copy(m.history, m.history[1:])
		m.history[len(m.history)-1] = point
	} else {
		m.history = append(m.history, point)
	}
	m.mu.Unlock()

	return m.Snapshot(queueDepth, queueCapacity, workers)
}
