package sink

import (
	"net/http"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/web"
)

type SinkQuery struct {
	DelayMs int `json:"delay_ms"`
}

func Store(r *web.Request) *web.Response {
	mode := strings.ToLower(strings.TrimSpace(r.PathValue("mode")))
	if mode == "" {
		mode = "ok"
	}

	query := SinkQuery{}
	_ = r.QueryInto(&query)

	switch mode {
	case "fail":
		return web.JSON(map[string]any{
			"sink":   mode,
			"error":  "simulated downstream 503 failure",
			"event":  r.Header.Get("X-PulseGate-Event"),
			"log_id": r.Header.Get("X-PulseGate-Log-ID"),
		}).WithStatus(http.StatusServiceUnavailable)

	case "slow":
		delay := 1500 * time.Millisecond
		if query.DelayMs > 0 && query.DelayMs <= 10000 {
			delay = time.Duration(query.DelayMs) * time.Millisecond
		}
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-r.Done():
			return web.JSON(map[string]any{"error": "request canceled"}).WithStatus(http.StatusGatewayTimeout)
		case <-timer.C:
		}
	}

	return web.JSON(map[string]any{
		"ok":          true,
		"sink":        mode,
		"event":       r.Header.Get("X-PulseGate-Event"),
		"log_id":      r.Header.Get("X-PulseGate-Log-ID"),
		"attempt":     r.Header.Get("X-PulseGate-Attempt"),
		"received_at": date.Now(r).UTC().Format(time.RFC3339),
	})
}
