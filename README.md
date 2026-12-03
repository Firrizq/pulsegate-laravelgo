# PulseGate

**PulseGate** is a high-throughput, concurrent webhook ingestion, multi-destination fan-out, and durable retry gateway built with **Laravel for Go (`go.laravel.com v0.1.1`)**, **Go 1.27**, **PostgreSQL**, and an **Inertia v3 + React 19 + TypeScript + Tailwind CSS v4** real-time dashboard.

It accepts incoming JSON webhooks at `POST /hook/{slug}`, immediately persists and acknowledges them (`202 Accepted`), fans them out concurrently to multiple downstream target URLs via an in-process Go worker pool, tracks live atomic telemetry, automatically schedules durable exponential-backoff retries (`10s → 60s → 300s`) for failing targets using Laravel Go Workflows, and streams live status updates to a dark fintech-inspired control plane.

---

## Table of Contents

- [Key Capabilities](#key-capabilities)
- [System Architecture](#system-architecture)
- [Tech Stack](#tech-stack)
- [Project Structure](#project-structure)
- [Database Schema](#database-schema)
- [Subsystem Deep Dive](#subsystem-deep-dive)
  - [1. Stateless Webhook Ingestion (`POST /hook/{slug}`)](#1-stateless-webhook-ingestion-post-hookslug)
  - [2. Go Concurrency Engine & Telemetry (`internal/gateway`)](#2-go-concurrency-engine--telemetry-internalgateway)
  - [3. Durable Exponential Backoff Retries (`workflows/retry_webhook.go`)](#3-durable-exponential-backoff-retries-workflowsretry_webhookgo)
  - [4. Real-Time Dashboard & Built-In Loopback Sinks](#4-real-time-dashboard--built-in-loopback-sinks)
- [HTTP Routes & API Reference](#http-routes--api-reference)
- [Outgoing Webhook Headers & HMAC Signing](#outgoing-webhook-headers--hmac-signing)
- [Environment Configuration](#environment-configuration)
- [Getting Started (Windows / PowerShell & TablePlus)](#getting-started-windows--powershell--tableplus)
- [Testing & Verification](#testing--verification)
- [License](#license)

---

## Key Capabilities

- **Instant `202 Accepted` Webhook Ingestion:** Streams and validates JSON bodies using `json.NewDecoder` on a stateless `Bare` route (`POST /hook/{slug}`) with zero CSRF or session overhead.
- **Fixed Worker Pool & Bounded Buffering:** Decouples HTTP ingestion from downstream delivery using a configurable buffered Go channel (`PULSEGATE_BUFFER_SIZE`) and fixed pool of worker goroutines (`PULSEGATE_WORKERS`) coordinated via `sync.WaitGroup` and `context.Context`.
- **Concurrent Multi-Destination Fan-Out:** Dispatches a single incoming webhook concurrently to every URL in `endpoint.target_urls`, with independent per-target `context.WithTimeout` deadlines, `defer resp.Body.Close()`, `io.LimitReader` response truncation (`2048` bytes), and optional HMAC-SHA256 payload signatures.
- **Lock-Free Live Telemetry & Periodic Ticks:** Tracks `received`, `delivered`, `failed`, `retried`, `in_flight`, `queue_depth`, and latency metrics using `sync/atomic` and `sync.RWMutex`, snapshotted every 5 seconds via `laravel.Tick` (`pulsegate-metrics`).
- **Graceful Shutdown:** Traps `SIGINT` and `SIGTERM`, rejects new jobs with `503 Service Unavailable`, drains queued/in-flight deliveries within a bounded shutdown timeout, runs final `RunOnShutdown` telemetry ticks, and closes database/HTTP resources cleanly.
- **Durable Exponential Backoff Workflows:** When a target fails with a retryable error (`5xx`, `429`, `408`, timeout, or network error), PulseGate starts a deduplicated `pulsegate.retry_webhook` workflow (`workflow.StartOnce`) that sleeps durably (`10s`, `60s`, `300s`) without blocking worker goroutines, retries only the targets that failed, and records every attempt in `delivery_attempts`.
- **Real-Time Control Plane UI:** Minimalist dark/pastel Inertia dashboard with live KPI cards, throughput sparkline, endpoint management modal (native `<dialog>`), one-click synthetic webhook triggers, status filtering, and a full delivery-attempt & payload inspector.
- **Zero-Dependency Local Testing Sinks:** Includes built-in `/api/sink/{mode}` endpoints (`ok`, `billing`, `ledger`, `analytics`, `fail`, `slow`) so you can exercise multi-URL fan-out, timeouts, and durable retries entirely on `localhost`.

---

## System Architecture

```mermaid
flowchart LR
    Client["Webhook Producer\n(Stripe, GitHub, curl, UI)"]
    Ingest["POST /hook/{slug}\nBare Route (No CSRF)"]
    PG[("PostgreSQL\nendpoints / webhook_logs\ndelivery_attempts / workflow_*")]
    Pool["Gateway Engine\nBuffered Channel + N Workers\n(sync/atomic Metrics)"]
    FanOut["Concurrent Fan-Out\nPer-Target 5s Timeout\nHMAC-SHA256 Signing"]
    Targets["Downstream Target URLs\n(External or /api/sink/*)"]
    Retry["Durable Workflow\npulsegate.retry_webhook\nSleep 10s -> 60s -> 300s"]
    Tick["laravel.Tick (5s)\npulsegate-metrics"]
    UI["Inertia v3 Dashboard\nReverb Live Props + 3s Poll Fallback"]

    Client -- "JSON POST" --> Ingest
    Ingest -- "1. Persist queued" --> PG
    Ingest -- "2. Enqueue job" --> Pool
    Ingest -. "3. 202 Accepted" .-> Client

    Pool --> FanOut
    FanOut --> Targets
    FanOut -- "Record attempts & status" --> PG
    FanOut -- "Retryable failure\n(5xx / timeout / net)" --> Retry
    Retry -- "Queued delayed steps\n(queue:work)" --> FanOut
    Retry -- "Update final status" --> PG

    Tick -- "Snapshot ring buffer\n& broadcast" --> Pool
    Pool -. "WebhookUpdated &\nMetricsSnapshot" .-> UI
    PG -. "Endpoints, Logs,\nAttempts" .-> UI
```

---

## Tech Stack

| Layer | Technology |
| --- | --- |
| **Backend Framework** | Laravel for Go (`go.laravel.com v0.1.1`) |
| **Runtime** | Go `1.27` |
| **Database** | PostgreSQL (`pgx/v5`, `JSONB` columns, forward-only `schema` migrations) |
| **Durable Retries** | `go.laravel.com/workflow` + `database` queue worker (`queue:work`) |
| **Real-Time Updates** | `go.laravel.com/broadcast` (Reverb / Inertia Live Props) + `usePoll` fallback |
| **Frontend** | Inertia v3 (`@inertiajs/react 3.11.0`), React 19, TypeScript 5.9, Tailwind CSS v4, Vite Plus (`vp`) |

---

## Project Structure

```text
pulsegate/
├── main.go                              # App bootstrap + SIGINT/SIGTERM graceful Gateway.Shutdown
├── bootstrap/
│   └── app.go                           # Routes (Web/API/Bare/Channels), Inertia, Workflows, 5s Tick, Services
├── actions/
│   └── webhooks.go                      # Shared IngestWebhook() & CollectTelemetry() domain actions
├── internal/
│   └── gateway/
│       ├── engine.go                    # Buffered channel queue, fixed worker pool, graceful shutdown
│       ├── delivery.go                  # Concurrent multi-target HTTP fan-out, timeouts, HMAC, truncation
│       ├── metrics.go                   # Lock-free sync/atomic counters + RWMutex snapshot ring buffer
│       └── engine_test.go               # Concurrency, timeout, metrics & shutdown unit tests
├── workflows/
│   ├── workflows.go                     # Workflow registry (workflows.All)
│   └── retry_webhook.go                 # Durable exponential backoff workflow (10s / 60s / 300s)
├── events/
│   └── pulsegate.go                     # Broadcast events: WebhookUpdated & MetricsSnapshot
├── models/
│   ├── endpoint.go                      # Endpoint model (db.JSON[[]string] target_urls, has_many logs)
│   ├── webhook_log.go                   # WebhookLog model + WebhookStatus enum + relationships
│   └── delivery_attempt.go              # DeliveryAttempt model (per-target attempt record)
├── handlers/
│   ├── hooks/hooks.go                   # POST /hook/{slug} streaming ingestion handler
│   ├── endpoints/endpoints.go           # Endpoint Index/Store/Update/Destroy (JSON + Inertia)
│   ├── testwebhooks/testwebhooks.go     # Sub-resource handler for synthetic test webhook triggers
│   ├── logs/logs.go                     # GET /api/logs & GET /api/logs/{log} inspection endpoints
│   ├── metrics/metrics.go               # GET /api/metrics live telemetry endpoint
│   ├── sink/sink.go                     # Local loopback receiver (/api/sink, /api/sink/{mode})
│   └── dashboard/dashboard.go           # Inertia Dashboard page handler with LiveOn props
├── routes/
│   ├── hooks.go                         # Bare webhook ingestion routes (/hook/{slug})
│   ├── api.go                           # Stateless JSON API + sink routes (/api/*)
│   ├── web.go                           # Inertia web routes (/, /endpoints/*)
│   └── channels.go                      # Broadcast channel authorization
├── services/
│   └── services.go                      # Wires *gateway.Engine + OnRetry workflow bridge
├── database/
│   ├── migrations/                      # Forward-only migrations for endpoints, logs, attempts, workflows
│   ├── factories/                       # Test factories for Endpoint, WebhookLog, User
│   └── seeders/seeders.go               # Idempotent seeder for 3 ready-to-test demo endpoints
├── resources/
│   ├── views/app.html                   # Root template (dark color-scheme + fonts)
│   ├── css/app.css                      # Tailwind CSS v4 tokens, native dialog & sticky table styles
│   └── js/
│       ├── types/pulsegate.ts           # TypeScript contracts matching Go Inertia/JSON payloads
│       ├── pages/Dashboard.tsx          # Real-time PulseGate control plane UI
│       └── components/pulsegate/
│           ├── TelemetryGrid.tsx        # Tabular KPI counters + 5s tick sparkline
│           ├── EndpointDialog.tsx       # Native <dialog> endpoint creation form
│           ├── LogInspector.tsx         # Delivery attempt timeline & JSON payload viewer
│           └── StatusBadge.tsx          # Dark/pastel status pills (queued/processing/delivered/failed)
└── tests/
    ├── tests.go                         # Isolated test harness (RefreshDatabase + Gateway.Shutdown cleanup)
    └── feature/
        ├── hooks_test.go                # /hook/{slug} 404/422/400/202 & multi-target fan-out tests
        ├── endpoints_test.go            # Endpoint CRUD, synthetic trigger, dashboard & tick tests
        └── retry_workflow_test.go       # workflowtest + client.Travel exponential backoff tests
```

---

## Database Schema

All tables are created via forward-only migrations in `database/migrations/` and managed by `go run . migrate`.

### `endpoints`
| Column | Type | Constraints / Default | Purpose |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | Primary key | Unique endpoint ID |
| `name` | `VARCHAR(255)` | `NOT NULL` | Human-readable endpoint label |
| `slug` | `VARCHAR(255)` | `UNIQUE`, `NOT NULL` | URL slug for `POST /hook/{slug}` |
| `target_urls` | `JSONB` | `NOT NULL`, default `'[]'` | Array of downstream HTTP(S) target URLs |
| `secret` | `VARCHAR(255)` | `NULL` | Optional HMAC-SHA256 signing secret |
| `max_retries` | `INTEGER` | `NOT NULL`, default `3` | Maximum retry rounds after initial attempt |
| `is_active` | `BOOLEAN` | `NOT NULL`, default `true` | Controls whether `/hook/{slug}` accepts traffic |
| `created_at` / `updated_at` | `TIMESTAMP` | Nullable | Managed automatically by ORM |

### `webhook_logs`
| Column | Type | Constraints / Default | Purpose |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | Primary key | Unique webhook log ID |
| `endpoint_id` | `BIGINT` | FK → `endpoints(id)` `ON DELETE CASCADE` | Owning endpoint |
| `event` | `VARCHAR(255)` | `NOT NULL`, default `'webhook.received'` | Extracted event name |
| `payload` | `JSONB` | `NOT NULL` | Decoded incoming webhook JSON object |
| `headers` | `JSONB` | `NOT NULL`, default `'{}'` | Captured `Content-Type`, `User-Agent`, `X-*` headers |
| `status` | `VARCHAR(255)` | `NOT NULL`, default `'queued'` | `queued`, `processing`, `delivered`, or `failed` |
| `attempts` | `INTEGER` | `NOT NULL`, default `0` | Total delivery rounds attempted |
| `last_error` | `TEXT` | `NULL` | Combined error summary from latest failing round |
| `received_at` | `TIMESTAMP` | `NOT NULL`, default `CURRENT_TIMESTAMP` | Ingestion timestamp |
| `delivered_at` | `TIMESTAMP` | `NULL` | Timestamp when all targets succeeded |
| `created_at` / `updated_at` | `TIMESTAMP` | Nullable | Managed automatically by ORM |

*Indexes:* `(endpoint_id, created_at)`, `(status, created_at)`.

### `delivery_attempts`
| Column | Type | Constraints / Default | Purpose |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | Primary key | Unique attempt row ID |
| `webhook_log_id` | `BIGINT` | FK → `webhook_logs(id)` `ON DELETE CASCADE` | Owning webhook log |
| `target_url` | `VARCHAR(2048)` | `NOT NULL` | Specific downstream destination URL |
| `attempt_number` | `INTEGER` | `NOT NULL`, default `1` | `1` for initial fan-out, `2..N` for workflow retries |
| `status_code` | `INTEGER` | `NULL` | Downstream HTTP status (`NULL` on timeout/DNS/network error) |
| `response_body` | `TEXT` | `NULL` | Truncated response body (max `2048` bytes) |
| `error_message` | `TEXT` | `NULL` | Error description when non-2xx or network error |
| `latency_ms` | `BIGINT` | `NOT NULL`, default `0` | Round-trip latency in milliseconds |
| `succeeded` | `BOOLEAN` | `NOT NULL`, default `false` | `true` for HTTP `2xx` responses |
| `attempted_at` | `TIMESTAMP` | `NOT NULL`, default `CURRENT_TIMESTAMP` | Timestamp of the HTTP attempt |
| `created_at` / `updated_at` | `TIMESTAMP` | Nullable | Managed automatically by ORM |

*Indexes:* `(webhook_log_id, attempt_number)`.

### Workflow & Queue Tables
- `jobs`, `failed_jobs`, `job_batches`, `job_batch_jobs` — created by `queue.CreateTables`
- `workflow_runs`, `workflow_steps`, `workflow_waits`, `workflow_resumes`, `workflow_attributes` — created by `workflow.CreateTables`

---

## Subsystem Deep Dive

### 1. Stateless Webhook Ingestion (`POST /hook/{slug}`)
- Registered via `Routes.Bare` in `bootstrap/app.go` so external providers can `POST` without cookies or CSRF tokens.
- Uses `io.LimitReader(r.Body, 2<<20)` paired with `io.TeeReader` and `json.NewDecoder` (`dec.UseNumber()`) to stream-validate JSON objects while preserving the exact raw payload bytes for downstream forwarding and HMAC signing.
- Resolves the event name in priority order: `X-PulseGate-Event` header → `payload["event"]` → `payload["type"]` → `"webhook.received"`.
- Validation & error responses:
  - `404 Not Found` — unknown endpoint `slug`
  - `422 Unprocessable Entity` — endpoint exists but `is_active = false`
  - `400 Bad Request` — empty body, malformed JSON, non-object JSON, payload > 2 MiB, or trailing garbage tokens
  - `503 Service Unavailable` — worker pool buffer is saturated or gateway is shutting down
  - `202 Accepted` — persisted in PostgreSQL (`status = "queued"`) and pushed to the worker pool

### 2. Go Concurrency Engine & Telemetry (`internal/gateway`)
- **Lazy/Explicit Start:** `Engine.Start(ctx)` launches `Workers` goroutines (default `8`) reading from `jobs chan DispatchJob` (default buffer `256`).
- **Context Isolation:** Handlers pass `context.WithoutCancel(r)` into `DispatchJob.Ctx`, keeping Laravel's app scope (and test database transactions) alive after the HTTP `202` response completes, while `context.AfterFunc(e.runCtx, cancel)` binds job cancellation to engine shutdown.
- **Independent Fan-Out:** `DeliverTargets` spawns one goroutine per URL in `target_urls` coordinated with a `sync.WaitGroup` and pre-allocated result slice (`results[idx]`), ensuring a slow or failing target never cancels sibling targets.
- **Telemetry:** `Metrics` uses `atomic.Int64` for hot-path counters (`received`, `delivered`, `failed`, `retried`, `in_flight`, latency totals/samples) and `sync.RWMutex` for the 30-point ring buffer updated every 5 seconds by the `pulsegate-metrics` `laravel.Tick`.
- **Graceful Shutdown:** `Engine.Shutdown(ctx)` atomically sets `closing = true` (subsequent `Enqueue` calls return `ErrShuttingDown`), closes the buffered `jobs` channel so queued jobs drain, waits for `wg.Wait()` up to `ctx.Done()`, cancels remaining in-flight contexts only if the deadline expires, and closes idle HTTP transport connections.

### 3. Durable Exponential Backoff Retries (`workflows/retry_webhook.go`)
- Only **retryable** failures (`5xx`, `429 Too Many Requests`, `408 Request Timeout`, network errors, or per-target timeouts) trigger retries; `4xx` client errors (like `400`/`401`/`404`) are treated as terminal.
- `RetryWebhook` (`pulsegate.retry_webhook`) executes deterministically across worker restarts:
  1. Sleeps via `run.Sleep(delay, workflow.Named("backoff-N"))` using the backoff schedule **`10s` → `60s` → `300s`** (repeating `300s` if `max_retries > 3`).
  2. Executes `run.Step("deliver-retry-N", ...)` targeting **only** the URLs that failed on the previous attempt, incrementing `attempt_number` (`2`, `3`, `4`, ...).
  3. Persists each new `delivery_attempts` row, updates `webhook_logs.attempts` & `last_error`, and broadcasts `events.WebhookUpdated`.
  4. Marks `webhook_logs.status = "delivered"` (`delivered_at = now`) immediately once all remaining targets succeed, or `status = "failed"` when `max_retries` is exhausted.

### 4. Real-Time Dashboard & Built-In Loopback Sinks
- **Dashboard (`/`):** Renders `resources/js/pages/Dashboard.tsx` with Inertia `LiveOn` props subscribed to the public `pulsegate` channel (`WebhookUpdated` & `MetricsSnapshot`), throttled to 1s. When Reverb isn't enabled, Inertia's `usePoll(3000, { only: ['metrics', 'logs', 'endpoints'] })` keeps counters, logs, and attempts automatically synchronized (with a Pause/Resume toggle and manual Refresh button).
- **Seeded Demo Endpoints (`go run . db:seed`):**
  - `stripe-payments` → fans out concurrently to `/api/sink/billing`, `/api/sink/ledger`, and `/api/sink/analytics` (with HMAC secret `whsec_pulsegate_demo_stripe`).
  - `retry-sandbox` → fans out to `/api/sink/ok` (`200`) and `/api/sink/fail` (`503`), triggering durable exponential backoff retries on the failing target while the healthy target succeeds on attempt `#1`.
  - `latency-probe` → fans out to `/api/sink/ok` and `/api/sink/slow` (`1500ms` delay, customizable via `?delay_ms=...` up to `10000ms`).

---

## HTTP Routes & API Reference

### Webhook Ingestion (`Bare` — No CSRF)
| Method | Path | Description |
| --- | --- | --- |
| `POST` | `/hook/{slug}` | Ingest JSON webhook, persist `webhook_logs`, enqueue fan-out, return `202 Accepted` |

Example `202 Accepted` response:
```json
{
  "log_id": 42,
  "endpoint": "stripe-payments",
  "status": "queued",
  "event": "payment.succeeded"
}
```

### JSON API (`/api/*`)
| Method | Path | Description |
| --- | --- | --- |
| `GET` | `/api/endpoints` | List all endpoints with `webhook_logs_count` |
| `POST` | `/api/endpoints` | Create a new endpoint (`name`, `slug`, `target_urls`, `secret`, `max_retries`, `is_active`) |
| `PATCH` | `/api/endpoints/{endpoint}` | Update endpoint fields or toggle `is_active` |
| `DELETE` | `/api/endpoints/{endpoint}` | Delete an endpoint (cascades logs & attempts) |
| `POST` | `/api/endpoints/{endpoint}/test` | Trigger a synthetic test webhook (optional `{ "event": "...", "payload": {...} }`) |
| `GET` | `/api/logs` | List recent `webhook_logs` with eager-loaded `endpoint` and `delivery_attempts` (`?status=&endpoint_id=&limit=`) |
| `GET` | `/api/logs/{log}` | Inspect a single `webhook_log` and all its `delivery_attempts` |
| `GET` | `/api/metrics` | Combined live worker-pool telemetry (`engine`) + PostgreSQL aggregate counts (`counts`) |
| `POST` | `/api/sink` / `/api/sink/{mode}` | Local test receiver (`ok`, `fail`, `slow?delay_ms=2000`, or any custom sink name) |
| `GET` | `/api/version` | Reports installed Laravel for Go version |

### Web & Inertia Routes
| Method | Path | Description |
| --- | --- | --- |
| `GET` | `/` | PulseGate Real-Time Dashboard (`Dashboard.tsx`) |
| `POST` | `/endpoints` | Create endpoint from dashboard `<dialog>` form |
| `PATCH` | `/endpoints/{endpoint}` | Toggle active/paused from dashboard |
| `DELETE` | `/endpoints/{endpoint}` | Delete endpoint from dashboard |
| `POST` | `/endpoints/{endpoint}/test` | Dispatch synthetic test webhook from dashboard |
| `GET` | `/up` | Built-in health check endpoint |

---

## Outgoing Webhook Headers & HMAC Signing

Every outgoing HTTP `POST` sent by PulseGate to a target URL includes:

| Header | Example Value | Notes |
| --- | --- | --- |
| `Content-Type` | `application/json` | Raw forwarded JSON payload |
| `User-Agent` | `PulseGate/1.0` | Gateway identifier |
| `X-PulseGate-Log-ID` | `42` | `webhook_logs.id` for idempotency |
| `X-PulseGate-Endpoint` | `stripe-payments` | Endpoint slug |
| `X-PulseGate-Event` | `payment.succeeded` | Event name |
| `X-PulseGate-Attempt` | `1` | Increments (`2`, `3`, `4`...) on workflow retries |
| `X-PulseGate-Signature` | `sha256=<hex>` | Included whenever `endpoint.secret` is set (`HMAC-SHA256(secret, rawPayload)`) |

---

## Environment Configuration

PulseGate reads configuration from `.env` (already pre-configured for local PostgreSQL):

```ini
APP_URL=http://localhost:8000
DATABASE_URL=postgres://postgres:postgres@127.0.0.1:5432/pulsegate
QUEUE_CONNECTION=database

# Optional PulseGate Concurrency Tuning (defaults shown)
PULSEGATE_WORKERS=8
PULSEGATE_BUFFER_SIZE=256
PULSEGATE_TARGET_TIMEOUT_SECONDS=5

# Optional Real-Time WebSockets via Reverb (defaults to log + 3s dashboard auto-poll)
BROADCAST_CONNECTION=log
REVERB_APP_ID=
REVERB_APP_KEY=
REVERB_APP_SECRET=
REVERB_HOST=localhost
REVERB_PORT=8080
REVERB_SCHEME=http
```

---

## Getting Started (Windows / PowerShell & TablePlus)

### Prerequisites
- **Go 1.27+**
- **Node.js 22.18+ / 24.11+ / 26+**
- **PostgreSQL** running locally with a `pulsegate` database matching `DATABASE_URL` in `.env`

### 1. Migrate & Seed the Database
```powershell
go run . migrate
go run . migrate:status
go run . db:seed
```

### 2. Build Frontend Assets & Start PulseGate

**Option A — Full Development Stack (HTTP Server + Queue Worker + Vite HMR):**
```powershell
npm install
npm run dev
```

**Option B — Prebuilt Binary (two PowerShell terminals):**
```powershell
npm run build
go build -o app.exe .

# Terminal 1: HTTP Server + In-Process Worker Pool + 5s Telemetry Tick
.\app.exe

# Terminal 2: Queue Worker (executes durable exponential backoff workflow retries)
.\app.exe queue:work
```

*(Optional)* To push updates over WebSockets via Reverb instead of 3s auto-polling, set `BROADCAST_CONNECTION=reverb` and `REVERB_APP_ID` / `REVERB_APP_KEY` / `REVERB_APP_SECRET` in `.env`, install Echo (`npm install @laravel/echo-react laravel-echo pusher-js`), and run `.\app.exe reverb:start` in a third terminal.

### 3. Open the Dashboard & Trigger Webhooks
Open **`http://localhost:8000`** in your browser, or send webhooks directly from PowerShell:

```powershell
# 1. Trigger a 3-target concurrent fan-out webhook
Invoke-RestMethod -Method Post `
  -Uri "http://127.0.0.1:8000/hook/stripe-payments" `
  -ContentType "application/json" `
  -Body '{"event":"payment.succeeded","amount":4900,"currency":"USD"}'

# 2. Trigger a partial failure to watch durable 10s / 60s / 300s workflow retries
Invoke-RestMethod -Method Post `
  -Uri "http://127.0.0.1:8000/hook/retry-sandbox" `
  -ContentType "application/json" `
  -Body '{"event":"payout.failed","payout_id":"po_1042"}'

# 3. Create a custom endpoint via API
Invoke-RestMethod -Method Post `
  -Uri "http://127.0.0.1:8000/api/endpoints" `
  -ContentType "application/json" `
  -Body '{"name":"Custom Hook","slug":"custom-hook","target_urls":["http://127.0.0.1:8000/api/sink/ok"],"max_retries":3,"is_active":true}'

# 4. Inspect recent delivery logs & live telemetry
Invoke-RestMethod http://127.0.0.1:8000/api/logs
Invoke-RestMethod http://127.0.0.1:8000/api/metrics
```

### 4. Inspect Data in TablePlus
Connect TablePlus to `postgres://postgres:postgres@127.0.0.1:5432/pulsegate` and browse:
- **`endpoints`** — registered slugs, `target_urls` JSONB arrays, `max_retries`, `is_active`
- **`webhook_logs`** — status progression (`queued` → `processing` → `delivered` / `failed`), `attempts`, `last_error`
- **`delivery_attempts`** — every per-target HTTP attempt with `attempt_number`, `status_code`, `latency_ms`, `response_body`, and `error_message`
- **`workflow_runs` & `workflow_steps`** — durable `pulsegate.retry_webhook` sleep schedules and retry step records

---

## Testing & Verification

Run the full Go & frontend verification suite:

```powershell
# Go static analysis, unit + concurrency + feature tests, and build
go vet ./...
go test -v ./...
go build ./...

# Run with Go's race detector (requires CGO + gcc via MinGW-w64 or WSL)
$env:CGO_ENABLED="1"; go test -race -v ./...

# Frontend TypeScript check, Vite Plus lint/format check, and production bundle
npm run types:check
npm run check
npm run build
```

### Test Coverage Highlights
- **`internal/gateway/engine_test.go`** — worker pool burst concurrency bounds, concurrent fan-out timing, per-target `context.WithTimeout` cancellation, HMAC-SHA256 signing, response body truncation, thread-safe atomic metrics under concurrent writers/readers, and graceful drain + post-shutdown rejection (`ErrShuttingDown`).
- **`tests/feature/hooks_test.go`** — `404` unknown slug, `422` inactive endpoint, `400` malformed JSON, and `202 Accepted` end-to-end multi-target fan-out with DB persistence and broadcast assertions.
- **`tests/feature/endpoints_test.go`** — full endpoint CRUD lifecycle, synthetic test webhook dispatch, `/api/logs` & `/api/metrics`, Inertia `Dashboard` rendering, and `pulsegate-metrics` tick verification.
- **`tests/feature/retry_workflow_test.go`** — `workflowtest.Start` + `client.Travel` verification of `10s / 60s / 300s` exponential backoff recovery (`delivered`) and retry exhaustion (`failed`) with incrementing `attempt_number` rows in `delivery_attempts`.

---

## License

PulseGate is built on Laravel for Go and released under the [MIT License](LICENSE.md).
