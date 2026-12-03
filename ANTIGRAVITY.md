# PulseGate — Laravel Go Real-Time Webhook & Background Worker Monitor

## Project Overview
PulseGate is a real-time webhook ingestion gateway, multi-destination fan-out dispatcher, durable retry orchestrator, and live worker/traffic monitoring dashboard built with **Laravel Go** (`go.laravel.com`), **Go 1.27+**, **PostgreSQL** (`pulsegate` database via `DATABASE_URL` in `.env`), and **Inertia + Reverb** (with a clean, minimalist dark/pastel fintech-inspired UI with rounded corners and glassmorphism).

The goal of this project is to exercise **idiomatic Go concurrency and systems primitives** alongside **Laravel Go framework capabilities**:
- **Go Concurrency & Primitives:** Goroutines, buffered channels, worker pools, `sync.WaitGroup`, `context.Context` (`context.WithTimeout`, cancellation), `sync/atomic` and `sync.RWMutex` metrics counters, streaming JSON decoding (`json.NewDecoder`), Server-Sent Events (SSE) or live telemetry streams, graceful shutdown (`SIGINT`/`SIGTERM`), and single-binary compilation.
- **Laravel Go Features:** Routing, typed request validation, route/model resolution, database migrations (`go run . migrate`), background ticks/scheduling, queued jobs / durable workflows, event broadcasting via Reverb, and Inertia server/client integration.

## Environment & Local Setup
- **OS & Workspace:** Windows (`amd64`), project root at `C:\Users\firri\VSCode\LaravelGo\pulsegate`
- **Go Version:** `go1.27.4 windows/amd64`
- **Database:** Native PostgreSQL running locally on `127.0.0.1:5432`, database name `pulsegate`, configured via `DATABASE_URL` in `.env` (do not use PHP-style `DB_CONNECTION` / `DB_HOST` keys unless the Laravel Go starter expects them; preserve existing `.env` keys).
- **GUI Inspector:** TablePlus connected to `pulsegate`.

## Domain Model & Database Schema
Design migrations compatible with the existing Laravel Go project conventions for these core tables (plus any supporting workflow/queue/reverb tables already scaffolded by Laravel Go):

1. `endpoints`
   - `id` (primary key)
   - `slug` (unique string, e.g., `stripe-events`, `order-lifecycle`)
   - `target_urls` (JSON array of destination HTTP/HTTPS URLs for fan-out delivery)
   - `max_retries` (integer, default `3`)
   - `is_active` (boolean, default `true`)
   - `created_at`, `updated_at`

2. `webhook_logs`
   - `id` (primary key)
   - `endpoint_id` (foreign key referencing `endpoints.id`, cascade on delete)
   - `event_type` (nullable string)
   - `payload` (text / JSON payload)
   - `status` (string, default `queued` — values: `queued`, `processing`, `delivered`, `failed`)
   - `created_at`, `updated_at`

3. `delivery_attempts`
   - `id` (primary key)
   - `webhook_log_id` (foreign key referencing `webhook_logs.id`, cascade on delete)
   - `target_url` (string)
   - `attempt_number` (integer, default `1`)
   - `http_status` (nullable integer)
   - `response_body` (nullable text)
   - `attempted_at` (timestamp)

## Core Functional Requirements

### Phase 1: Ingestion Endpoint & Persistence
- Expose `POST /hook/{slug}` to ingest incoming webhooks.
- Stream-decode incoming JSON safely (`json.NewDecoder`) with size/validation checks so malformed or oversized payloads return clear HTTP error responses (`422` / `400`).
- Look up the active endpoint by `slug` (`404` if missing, `400`/`422` if inactive).
- Insert a `webhook_logs` record with status `queued`, enqueue the dispatch job into the in-memory worker pool channel, and return `202 Accepted` quickly with the log ID and endpoint slug.
- Provide endpoints/routes to inspect endpoints, recent `webhook_logs`, and `delivery_attempts` (and allow creating/toggling test endpoints via API or UI).

### Phase 2: Worker Pool, Fan-Out & Thread-Safe Telemetry
- Implement a configurable worker pool backed by a buffered channel (`make(chan DispatchJob, ...)`), `sync.WaitGroup`, and `context.Context`.
- On each incoming job, fan out HTTP POST deliveries across all `target_urls` concurrently (`task.Run` / goroutines with `sync.WaitGroup`), enforcing a per-target `context.WithTimeout` (e.g., 5 seconds) so a slow destination does not block other targets or workers.
- Record every attempt in `delivery_attempts` (attempt number, target URL, HTTP status, truncated response body, timestamp) and update `webhook_logs.status` (`processing` -> `delivered` when all targets succeed with 2xx, or `failed` / retrying when errors or non-2xx responses occur).
- Track real-time counters (`total_received`, `total_delivered`, `total_failed`, `active_workers`, `queue_depth`, rolling latency) using `sync/atomic` / `sync.RWMutex`, and flush periodic snapshots using a background ticker (`laravel.Tick` / `time.Ticker`).
- Implement clean graceful shutdown handling `SIGINT` and `SIGTERM` so in-flight deliveries finish or cancel cleanly without panics or leaked goroutines.

### Phase 3: Retry Backoff & Durable Workflow / Queue Integration
- Support automatic retry with exponential backoff (e.g., 10s, 60s, 300s) up to `max_retries` when a destination returns `5xx`, times out, or fails network delivery.
- Wire retry scheduling cleanly with Laravel Go's durable workflow / queue primitives (`go.laravel.com/workflow` or queue/worker mechanisms supported by the installed `go.laravel.com` version) and ensure fallbacks compile cleanly.

### Phase 4: Real-Time Dashboard (Inertia + Reverb) & Single Binary Build
- Build a clean, responsive dashboard page rendered via Inertia (React/Vue as configured in the starter) using a minimalist dark/pastel fintech-inspired aesthetic: soft elevated cards, subtle borders, crisp tabular numbers, rounded corners, and clean status badges.
- Display live throughput counters, worker pool status, endpoint management/test-fire controls, and recent `webhook_logs` + `delivery_attempts` updates via Reverb event broadcasting / Inertia live props (with sensible polling fallback if Reverb is not yet started).
- Ensure both `go run . serve` (and frontend dev/build assets) and a single-binary production `go build` compile cleanly with zero errors.

## Engineering & Coding Standards
- Inspect the actual generated Laravel Go files (`go.mod`, `main.go`, `routes/`, `handlers/`, `models/`, `database/`, frontend files) first and adapt to the exact APIs and package signatures present in the installed `go.laravel.com` modules rather than guessing non-existent methods.
- Keep Go code modular, idiomatic, well-structured, and free of data races (`go test -race ./...` must pass where tests are added).
- Do not overwrite user credentials in `.env`; only verify/document `DATABASE_URL`.
- Provide exact verification steps and commands after each major milestone.