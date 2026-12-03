export type WebhookStatus = 'queued' | 'processing' | 'delivered' | 'failed';

export type Endpoint = {
    id: number;
    name: string;
    slug: string;
    target_urls: string[];
    secret: string | null;
    max_retries: number;
    is_active: boolean;
    webhook_logs_count?: number;
    created_at: string;
    updated_at: string;
};

export type DeliveryAttempt = {
    id: number;
    webhook_log_id: number;
    target_url: string;
    attempt_number: number;
    status_code: number | null;
    response_body: string | null;
    error_message: string | null;
    latency_ms: number;
    succeeded: boolean;
    attempted_at: string;
};

export type WebhookLog = {
    id: number;
    endpoint_id: number;
    event: string;
    payload: Record<string, unknown>;
    headers: Record<string, string>;
    status: WebhookStatus;
    attempts: number;
    last_error: string | null;
    received_at: string;
    delivered_at: string | null;
    created_at: string;
    endpoint?: Endpoint;
    delivery_attempts?: DeliveryAttempt[];
};

export type MetricPoint = {
    timestamp: string;
    received: number;
    delivered: number;
    failed: number;
    in_flight: number;
    queue_depth: number;
    avg_latency_ms: number;
};

export type EngineSnapshot = {
    received: number;
    delivered: number;
    failed: number;
    retried: number;
    in_flight: number;
    queue_depth: number;
    queue_capacity: number;
    workers: number;
    avg_latency_ms: number;
    last_latency_ms: number;
    last_snapshot_at: string | null;
    history: MetricPoint[];
};

export type StatusCounts = {
    total_logs: number;
    queued: number;
    processing: number;
    delivered: number;
    failed: number;
    total_attempts: number;
    active_endpoints: number;
    total_endpoints: number;
};

export type TelemetryResponse = {
    engine: EngineSnapshot;
    counts: StatusCounts;
};

export type DashboardProps = {
    endpoints: Endpoint[];
    logs: WebhookLog[];
    metrics: TelemetryResponse;
    appUrl: string;
    reverbEnabled: boolean;
};
