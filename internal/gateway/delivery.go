package gateway

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"go.laravel.com/model"

	"app/models"
)

const (
	DefaultTargetTimeout = 5 * time.Second
	DefaultMaxBodyBytes  = 2048
)

type DeliveryOptions struct {
	WebhookLogID  int64
	EndpointSlug  string
	Event         string
	Payload       []byte
	Targets       []string
	Secret        string
	AttemptNumber int
	TargetTimeout time.Duration
	MaxBodyBytes  int64
}

type DeliveryResult struct {
	TargetURL     string
	AttemptNumber int
	StatusCode    *int
	ResponseBody  *string
	ErrorMessage  *string
	LatencyMs     int64
	Duration      time.Duration
	Succeeded     bool
	Retryable     bool
	AttemptedAt   time.Time
}

func DeliverTargets(ctx context.Context, client *http.Client, opts DeliveryOptions) []DeliveryResult {
	if client == nil {
		client = defaultHTTPClient()
	}
	timeout := opts.TargetTimeout
	if timeout <= 0 {
		timeout = DefaultTargetTimeout
	}
	maxBody := opts.MaxBodyBytes
	if maxBody <= 0 {
		maxBody = DefaultMaxBodyBytes
	}
	attemptNum := opts.AttemptNumber
	if attemptNum <= 0 {
		attemptNum = 1
	}

	results := make([]DeliveryResult, len(opts.Targets))
	var wg sync.WaitGroup

	for i, target := range opts.Targets {
		wg.Add(1)
		go func(idx int, url string) {
			defer wg.Done()
			results[idx] = deliverSingle(ctx, client, url, opts, attemptNum, timeout, maxBody)
		}(i, target)
	}

	wg.Wait()
	return results
}

func deliverSingle(
	ctx context.Context,
	client *http.Client,
	targetURL string,
	opts DeliveryOptions,
	attemptNum int,
	timeout time.Duration,
	maxBody int64,
) DeliveryResult {
	targetCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	started := time.Now()
	result := DeliveryResult{
		TargetURL:     targetURL,
		AttemptNumber: attemptNum,
		AttemptedAt:   started.UTC(),
	}

	req, err := http.NewRequestWithContext(targetCtx, http.MethodPost, targetURL, bytes.NewReader(opts.Payload))
	if err != nil {
		result.Duration = time.Since(started)
		result.LatencyMs = result.Duration.Milliseconds()
		result.ErrorMessage = new(err.Error())
		result.Retryable = false
		return result
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "PulseGate/1.0")
	req.Header.Set("X-PulseGate-Log-ID", strconv.FormatInt(opts.WebhookLogID, 10))
	req.Header.Set("X-PulseGate-Endpoint", opts.EndpointSlug)
	req.Header.Set("X-PulseGate-Event", opts.Event)
	req.Header.Set("X-PulseGate-Attempt", strconv.Itoa(attemptNum))
	if opts.Secret != "" {
		req.Header.Set("X-PulseGate-Signature", signPayload(opts.Secret, opts.Payload))
	}

	resp, err := client.Do(req)
	result.Duration = time.Since(started)
	result.LatencyMs = result.Duration.Milliseconds()
	if err != nil {
		result.ErrorMessage = new(err.Error())
		result.Retryable = true
		return result
	}
	defer resp.Body.Close()

	bodyText := readTruncatedBody(resp.Body, maxBody)
	statusCode := resp.StatusCode
	result.StatusCode = &statusCode
	if bodyText != "" {
		result.ResponseBody = &bodyText
	}

	if statusCode >= 200 && statusCode < 300 {
		result.Succeeded = true
		return result
	}

	result.ErrorMessage = new(fmt.Sprintf("target responded with HTTP %d", statusCode))
	result.Retryable = statusCode >= 500 || statusCode == http.StatusTooManyRequests || statusCode == http.StatusRequestTimeout
	return result
}

func PersistAttempts(ctx context.Context, webhookLogID int64, results []DeliveryResult) error {
	for _, r := range results {
		attempt := models.DeliveryAttempt{
			WebhookLogID:  webhookLogID,
			TargetURL:     r.TargetURL,
			AttemptNumber: r.AttemptNumber,
			StatusCode:    r.StatusCode,
			ResponseBody:  r.ResponseBody,
			ErrorMessage:  r.ErrorMessage,
			LatencyMs:     r.LatencyMs,
			Succeeded:     r.Succeeded,
			AttemptedAt:   r.AttemptedAt,
		}
		if err := model.Create(ctx, &attempt); err != nil {
			return fmt.Errorf("gateway: record delivery attempt for %s: %w", r.TargetURL, err)
		}
	}

	return nil
}

func signPayload(secret string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func readTruncatedBody(r io.Reader, limit int64) string {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil || len(data) == 0 {
		return ""
	}
	if int64(len(data)) > limit {
		return string(data[:limit]) + "... [truncated]"
	}
	return string(data)
}

func defaultHTTPClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			MaxIdleConns:        100,
			MaxIdleConnsPerHost: 20,
			IdleConnTimeout:     60 * time.Second,
		},
	}
}
