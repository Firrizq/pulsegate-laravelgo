import { Head, router, usePage, usePoll } from '@inertiajs/react';
import { useEffect, useId, useMemo, useState } from 'react';
import { EndpointDialog } from '../components/pulsegate/EndpointDialog';
import { LogInspector } from '../components/pulsegate/LogInspector';
import { StatusBadge } from '../components/pulsegate/StatusBadge';
import { TelemetryGrid } from '../components/pulsegate/TelemetryGrid';
import type { DashboardProps, Endpoint, WebhookStatus } from '../types/pulsegate';

const STATUS_FILTERS: Array<{ value: 'all' | WebhookStatus; label: string }> = [
    { value: 'all', label: 'All' },
    { value: 'queued', label: 'Queued' },
    { value: 'processing', label: 'Processing' },
    { value: 'delivered', label: 'Delivered' },
    { value: 'failed', label: 'Failed' },
];

function formatRelativeTime(iso: string) {
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return iso;
    return d.toLocaleTimeString([], { hour12: false, hour: '2-digit', minute: '2-digit', second: '2-digit' });
}

export default function Dashboard({ endpoints, logs, metrics, appUrl, reverbEnabled }: DashboardProps) {
    const page = usePage();
    const toast = page.flash?.toast;

    const [statusFilter, setStatusFilter] = useState<'all' | WebhookStatus>('all');
    const [selectedLogId, setSelectedLogId] = useState<number | null>(logs[0]?.id ?? null);
    const [dialogOpen, setDialogOpen] = useState(false);
    const [livePaused, setLivePaused] = useState(false);
    const [copiedSlug, setCopiedSlug] = useState<string | null>(null);
    const [sendingEndpointId, setSendingEndpointId] = useState<number | null>(null);
    const tableCaptionId = useId();

    const { start, stop } = usePoll(3000, { only: ['metrics', 'logs', 'endpoints'] }, { autoStart: !reverbEnabled });

    useEffect(() => {
        if (reverbEnabled) {
            stop();
            return;
        }
        if (livePaused || dialogOpen) {
            stop();
        } else {
            start();
        }
    }, [reverbEnabled, livePaused, dialogOpen, start, stop]);

    const filteredLogs = useMemo(() => {
        if (statusFilter === 'all') return logs;
        return logs.filter((item) => item.status === statusFilter);
    }, [logs, statusFilter]);

    const selectedLog = useMemo(() => {
        if (selectedLogId !== null) {
            const match = logs.find((item) => item.id === selectedLogId);
            if (match) return match;
        }
        return filteredLogs[0] ?? logs[0] ?? null;
    }, [logs, filteredLogs, selectedLogId]);

    const baseUrl = appUrl || 'http://127.0.0.1:8000';

    function handleRefresh() {
        router.reload({ only: ['metrics', 'logs', 'endpoints'] });
    }

    function handleSendTest(endpoint: Endpoint) {
        setSendingEndpointId(endpoint.id);
        router.post(
            `/endpoints/${endpoint.id}/test`,
            { event: 'payment.succeeded' },
            {
                preserveScroll: true,
                onFinish: () => {
                    setSendingEndpointId(null);
                    setTimeout(() => {
                        router.reload({ only: ['metrics', 'logs', 'endpoints'] });
                    }, 350);
                },
            },
        );
    }

    function handleToggleEndpoint(endpoint: Endpoint) {
        router.patch(`/endpoints/${endpoint.id}`, { is_active: !endpoint.is_active }, { preserveScroll: true });
    }

    function handleDeleteEndpoint(endpoint: Endpoint) {
        router.delete(`/endpoints/${endpoint.id}`, { preserveScroll: true });
    }

    async function handleCopyHook(slug: string) {
        const hookUrl = `${baseUrl}/hook/${slug}`;
        try {
            await navigator.clipboard.writeText(hookUrl);
            setCopiedSlug(slug);
            setTimeout(() => setCopiedSlug(null), 1600);
        } catch {
            setCopiedSlug(null);
        }
    }

    return (
        <>
            <Head title="PulseGate · Webhook Delivery Gateway" />

            <div className="min-h-screen bg-[#090B10] text-zinc-100">
                <header className="sticky top-0 z-20 border-b border-white/10 bg-[#090B10]/85 backdrop-blur-md">
                    <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-4 px-5 py-3.5 sm:px-6">
                        <div className="flex items-center gap-3">
                            <div className="flex size-9 items-center justify-center rounded-xl border border-emerald-300/25 bg-emerald-300/10 font-mono text-sm font-bold text-emerald-200">
                                PG
                            </div>
                            <div>
                                <div className="flex items-center gap-2">
                                    <h1 className="text-base font-semibold tracking-tight text-zinc-50">PulseGate</h1>
                                    <span className="rounded-md border border-white/10 bg-white/5 px-1.5 py-0.5 font-mono text-[10px] uppercase tracking-wider text-zinc-400">
                                        Go 1.27 · Fan-Out Gateway
                                    </span>
                                </div>
                                <p className="text-xs text-zinc-500">
                                    Concurrent multi-destination webhook router &amp; durable retry control plane
                                </p>
                            </div>
                        </div>

                        <div className="flex items-center gap-2">
                            <button
                                type="button"
                                onClick={() => setLivePaused((p) => !p)}
                                className="inline-flex items-center gap-2 rounded-xl border border-white/10 bg-[#11141D] px-3 py-1.5 text-xs font-medium text-zinc-300 transition hover:border-white/20"
                            >
                                <span
                                    className={`size-2 rounded-full ${
                                        livePaused
                                            ? 'bg-zinc-500'
                                            : reverbEnabled
                                              ? 'bg-emerald-300 animate-pulse'
                                              : 'bg-sky-300 animate-pulse'
                                    }`}
                                    aria-hidden="true"
                                />
                                {reverbEnabled ? 'Reverb Live' : livePaused ? 'Polling Paused' : 'Auto-Sync 3s'}
                            </button>

                            <button
                                type="button"
                                onClick={handleRefresh}
                                className="rounded-xl border border-white/10 bg-[#11141D] px-3 py-1.5 text-xs font-medium text-zinc-300 transition hover:border-white/20 hover:text-zinc-100"
                            >
                                Refresh
                            </button>

                            <button
                                type="button"
                                onClick={() => setDialogOpen(true)}
                                className="rounded-xl bg-emerald-300 px-3.5 py-1.5 text-xs font-semibold text-zinc-950 transition hover:bg-emerald-200"
                            >
                                + New Endpoint
                            </button>
                        </div>
                    </div>
                </header>

                <main className="mx-auto flex max-w-7xl flex-col gap-6 px-5 py-6 sm:px-6">
                    {typeof toast === 'string' && toast.length > 0 && (
                        <div
                            role="status"
                            className="flex items-center justify-between rounded-xl border border-emerald-300/25 bg-emerald-300/10 px-4 py-2.5 text-xs font-medium text-emerald-100"
                        >
                            <span>{toast}</span>
                        </div>
                    )}

                    <TelemetryGrid metrics={metrics} />

                    <section aria-label="Registered webhook endpoints" className="flex flex-col gap-3">
                        <div className="flex items-center justify-between">
                            <div>
                                <h2 className="text-sm font-semibold tracking-tight text-zinc-100">
                                    Webhook Endpoints
                                </h2>
                                <p className="text-xs text-zinc-500">
                                    {metrics.counts.active_endpoints} of {metrics.counts.total_endpoints} active · POST
                                    JSON to any endpoint URL below
                                </p>
                            </div>
                        </div>

                        {endpoints.length === 0 ? (
                            <div className="flex flex-col items-center justify-center rounded-2xl border border-dashed border-white/10 bg-[#11141D]/60 p-8 text-center">
                                <p className="text-sm font-medium text-zinc-300">No endpoints registered yet</p>
                                <p className="mt-1 text-xs text-zinc-500">
                                    Create an endpoint or run{' '}
                                    <code className="font-mono text-violet-200">go run . db:seed</code> to load demo
                                    fan-out endpoints.
                                </p>
                                <button
                                    type="button"
                                    onClick={() => setDialogOpen(true)}
                                    className="mt-4 rounded-xl bg-emerald-300 px-4 py-2 text-xs font-semibold text-zinc-950 transition hover:bg-emerald-200"
                                >
                                    Create First Endpoint
                                </button>
                            </div>
                        ) : (
                            <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-3">
                                {endpoints.map((ep) => (
                                    <article
                                        key={ep.id}
                                        className="flex flex-col justify-between gap-3 rounded-2xl border border-white/10 bg-[#11141D] p-4"
                                    >
                                        <div className="flex items-start justify-between gap-2">
                                            <div className="min-w-0">
                                                <div className="flex items-center gap-2">
                                                    <h3 className="truncate text-sm font-semibold text-zinc-100">
                                                        {ep.name}
                                                    </h3>
                                                    <span
                                                        className={`shrink-0 rounded-full px-2 py-0.5 text-[10px] font-medium ${
                                                            ep.is_active
                                                                ? 'bg-emerald-300/15 text-emerald-200'
                                                                : 'bg-zinc-700/40 text-zinc-400'
                                                        }`}
                                                    >
                                                        {ep.is_active ? 'Active' : 'Paused'}
                                                    </span>
                                                </div>
                                                <button
                                                    type="button"
                                                    onClick={() => void handleCopyHook(ep.slug)}
                                                    className="mt-1 inline-flex items-center gap-1.5 font-mono text-xs text-violet-200 hover:text-violet-100"
                                                    title="Copy full POST ingestion URL"
                                                >
                                                    POST /hook/{ep.slug}
                                                    <span className="text-[10px] text-zinc-500">
                                                        {copiedSlug === ep.slug ? 'Copied!' : 'Copy'}
                                                    </span>
                                                </button>
                                            </div>
                                            <span className="shrink-0 font-mono text-xs tabular-nums text-zinc-400">
                                                {(ep.webhook_logs_count ?? 0).toLocaleString()} logs
                                            </span>
                                        </div>

                                        <div className="flex flex-col gap-1 rounded-xl border border-white/5 bg-[#0A0C12] p-2.5">
                                            <div className="flex items-center justify-between text-[11px] text-zinc-500">
                                                <span>Fan-Out Targets ({ep.target_urls.length})</span>
                                                <span className="font-mono tabular-nums">
                                                    max {ep.max_retries} retries
                                                </span>
                                            </div>
                                            {ep.target_urls.map((url) => (
                                                <div
                                                    key={url}
                                                    className="truncate font-mono text-[11px] text-zinc-300"
                                                    title={url}
                                                >
                                                    → {url}
                                                </div>
                                            ))}
                                        </div>

                                        <div className="flex items-center justify-between gap-2 pt-1">
                                            <button
                                                type="button"
                                                disabled={!ep.is_active || sendingEndpointId === ep.id}
                                                onClick={() => handleSendTest(ep)}
                                                className="rounded-xl bg-violet-300/15 px-3 py-1.5 text-xs font-medium text-violet-100 transition hover:bg-violet-300/25 disabled:cursor-not-allowed disabled:opacity-40"
                                            >
                                                {sendingEndpointId === ep.id ? 'Dispatching...' : 'Send Test Webhook'}
                                            </button>

                                            <div className="flex items-center gap-1.5">
                                                <button
                                                    type="button"
                                                    onClick={() => handleToggleEndpoint(ep)}
                                                    className="rounded-lg border border-white/10 px-2.5 py-1 text-[11px] text-zinc-300 transition hover:border-white/20 hover:text-zinc-100"
                                                >
                                                    {ep.is_active ? 'Pause' : 'Enable'}
                                                </button>
                                                <button
                                                    type="button"
                                                    onClick={() => handleDeleteEndpoint(ep)}
                                                    className="rounded-lg border border-rose-300/15 px-2.5 py-1 text-[11px] text-rose-300 transition hover:bg-rose-300/10"
                                                >
                                                    Delete
                                                </button>
                                            </div>
                                        </div>
                                    </article>
                                ))}
                            </div>
                        )}
                    </section>

                    <section className="grid gap-5 lg:grid-cols-12">
                        <div className="flex flex-col gap-3 lg:col-span-7">
                            <div className="flex flex-wrap items-center justify-between gap-2">
                                <h2 id={tableCaptionId} className="text-sm font-semibold tracking-tight text-zinc-100">
                                    Recent Webhook Deliveries
                                </h2>
                                <div className="flex flex-wrap items-center gap-1 rounded-xl border border-white/10 bg-[#11141D] p-1">
                                    {STATUS_FILTERS.map((filter) => (
                                        <button
                                            key={filter.value}
                                            type="button"
                                            onClick={() => setStatusFilter(filter.value)}
                                            className={`rounded-lg px-2.5 py-1 text-xs font-medium transition ${
                                                statusFilter === filter.value
                                                    ? 'bg-white/10 text-zinc-50'
                                                    : 'text-zinc-400 hover:text-zinc-200'
                                            }`}
                                        >
                                            {filter.label}
                                        </button>
                                    ))}
                                </div>
                            </div>

                            <div
                                tabIndex={0}
                                role="region"
                                aria-labelledby={tableCaptionId}
                                className="pg-table-wrapper pg-scroll rounded-2xl border border-white/10 bg-[#11141D]"
                            >
                                <table className="w-full text-left text-xs">
                                    <thead className="bg-[#161A26] text-[11px] uppercase tracking-wider text-zinc-400">
                                        <tr>
                                            <th className="border-b border-white/10 px-4 py-3 font-medium">ID</th>
                                            <th className="border-b border-white/10 px-4 py-3 font-medium">
                                                Event / Endpoint
                                            </th>
                                            <th className="border-b border-white/10 px-4 py-3 font-medium">Status</th>
                                            <th className="border-b border-white/10 px-4 py-3 font-medium text-right">
                                                Attempts
                                            </th>
                                            <th className="border-b border-white/10 px-4 py-3 font-medium text-right">
                                                Received
                                            </th>
                                        </tr>
                                    </thead>
                                    <tbody className="divide-y divide-white/5">
                                        {filteredLogs.length === 0 ? (
                                            <tr>
                                                <td colSpan={5} className="px-4 py-10 text-center text-zinc-500">
                                                    No webhook logs match this filter yet. Click &ldquo;Send Test
                                                    Webhook&rdquo; above or POST to{' '}
                                                    <code className="font-mono text-violet-200">
                                                        /hook/stripe-payments
                                                    </code>
                                                    .
                                                </td>
                                            </tr>
                                        ) : (
                                            filteredLogs.map((log) => {
                                                const isSelected = selectedLog?.id === log.id;
                                                const attemptCount = log.delivery_attempts?.length ?? 0;

                                                return (
                                                    <tr
                                                        key={log.id}
                                                        onClick={() => setSelectedLogId(log.id)}
                                                        className={`cursor-pointer transition ${
                                                            isSelected ? 'bg-violet-300/10' : 'hover:bg-white/[0.03]'
                                                        }`}
                                                    >
                                                        <th
                                                            scope="row"
                                                            className="whitespace-nowrap px-4 py-3 font-mono font-medium tabular-nums text-zinc-300"
                                                        >
                                                            #{log.id}
                                                        </th>
                                                        <td className="max-w-[220px] px-4 py-3">
                                                            <div className="truncate font-mono font-medium text-zinc-100">
                                                                {log.event}
                                                            </div>
                                                            <div className="truncate font-mono text-[11px] text-zinc-500">
                                                                /hook/{log.endpoint?.slug ?? log.endpoint_id}
                                                            </div>
                                                        </td>
                                                        <td className="whitespace-nowrap px-4 py-3">
                                                            <StatusBadge status={log.status} />
                                                        </td>
                                                        <td className="whitespace-nowrap px-4 py-3 text-right font-mono tabular-nums text-zinc-300">
                                                            {log.attempts}
                                                            <span className="text-zinc-500"> ({attemptCount} req)</span>
                                                        </td>
                                                        <td className="whitespace-nowrap px-4 py-3 text-right font-mono tabular-nums text-zinc-400">
                                                            {formatRelativeTime(log.received_at)}
                                                        </td>
                                                    </tr>
                                                );
                                            })
                                        )}
                                    </tbody>
                                </table>
                            </div>
                        </div>

                        <div className="lg:col-span-5">
                            <LogInspector log={selectedLog} />
                        </div>
                    </section>
                </main>
            </div>

            <EndpointDialog open={dialogOpen} onClose={() => setDialogOpen(false)} appUrl={baseUrl} />
        </>
    );
}
