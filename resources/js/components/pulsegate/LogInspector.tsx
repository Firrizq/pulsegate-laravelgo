import type { WebhookLog } from '../../types/pulsegate';
import { StatusBadge } from './StatusBadge';

function formatTimestamp(iso: string | null) {
    if (!iso) return '—';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return iso;
    return d.toLocaleTimeString([], { hour12: false, hour: '2-digit', minute: '2-digit', second: '2-digit' });
}

export function LogInspector({ log }: { log: WebhookLog | null }) {
    if (!log) {
        return (
            <aside className="flex min-h-[380px] flex-col items-center justify-center rounded-2xl border border-dashed border-white/10 bg-[#11141D]/60 p-8 text-center">
                <p className="text-sm font-medium text-zinc-300">Select a webhook delivery</p>
                <p className="mt-1 max-w-xs text-xs text-zinc-500">
                    Inspect concurrent fan-out attempts, response codes, latency timings, and JSON payloads here.
                </p>
            </aside>
        );
    }

    const attempts = log.delivery_attempts ?? [];

    return (
        <aside className="flex flex-col gap-4 rounded-2xl border border-white/10 bg-[#11141D] p-5">
            <div className="flex items-start justify-between gap-3 border-b border-white/10 pb-4">
                <div className="min-w-0">
                    <div className="flex items-center gap-2">
                        <span className="font-mono text-xs text-zinc-400">#{log.id}</span>
                        <StatusBadge status={log.status} />
                    </div>
                    <h2 className="mt-1.5 truncate font-mono text-sm font-semibold text-zinc-100">{log.event}</h2>
                    <p className="mt-0.5 text-xs text-zinc-400">
                        Endpoint{' '}
                        <code className="font-mono text-violet-200">/hook/{log.endpoint?.slug ?? log.endpoint_id}</code>{' '}
                        · received {formatTimestamp(log.received_at)}
                    </p>
                </div>
                <div className="shrink-0 text-right font-mono text-xs tabular-nums text-zinc-400">
                    <div>
                        {log.attempts} attempt{log.attempts === 1 ? '' : 's'}
                    </div>
                    <div className="text-[11px] text-zinc-500">
                        {log.delivered_at ? `done ${formatTimestamp(log.delivered_at)}` : 'in progress / retry'}
                    </div>
                </div>
            </div>

            {log.last_error && (
                <div className="rounded-xl border border-rose-300/20 bg-rose-300/10 px-3.5 py-2.5 text-xs text-rose-200">
                    <span className="font-semibold">Last Error:</span> {log.last_error}
                </div>
            )}

            <div className="flex flex-col gap-2">
                <div className="flex items-center justify-between">
                    <h3 className="text-xs font-semibold uppercase tracking-wider text-zinc-400">
                        Delivery Attempts ({attempts.length})
                    </h3>
                </div>

                {attempts.length === 0 ? (
                    <div className="rounded-xl border border-white/5 bg-[#0A0C12] px-3.5 py-4 text-xs text-zinc-500">
                        Queued in worker pool — waiting for first fan-out attempt.
                    </div>
                ) : (
                    <ul className="flex flex-col gap-2">
                        {attempts.map((attempt) => (
                            <li
                                key={attempt.id}
                                className="flex flex-col gap-1.5 rounded-xl border border-white/10 bg-[#0A0C12] p-3"
                            >
                                <div className="flex items-center justify-between gap-2">
                                    <div className="flex min-w-0 items-center gap-2">
                                        <span className="shrink-0 rounded-md bg-white/5 px-1.5 py-0.5 font-mono text-[11px] tabular-nums text-zinc-300">
                                            #{attempt.attempt_number}
                                        </span>
                                        <span
                                            className="truncate font-mono text-xs text-zinc-200"
                                            title={attempt.target_url}
                                        >
                                            {attempt.target_url}
                                        </span>
                                    </div>
                                    <div className="flex shrink-0 items-center gap-2 font-mono text-xs tabular-nums">
                                        <span
                                            className={`rounded-md px-1.5 py-0.5 text-[11px] font-medium ${
                                                attempt.succeeded
                                                    ? 'bg-emerald-300/15 text-emerald-200'
                                                    : 'bg-rose-300/15 text-rose-200'
                                            }`}
                                        >
                                            {attempt.status_code ?? 'ERR'}
                                        </span>
                                        <span className="text-zinc-400">{attempt.latency_ms} ms</span>
                                    </div>
                                </div>

                                {attempt.error_message && (
                                    <p className="font-mono text-[11px] text-rose-300/90">{attempt.error_message}</p>
                                )}

                                {attempt.response_body && (
                                    <pre className="pg-scroll max-h-24 overflow-auto rounded-lg border border-white/5 bg-[#11141D] p-2 font-mono text-[11px] text-zinc-300">
                                        {attempt.response_body}
                                    </pre>
                                )}
                            </li>
                        ))}
                    </ul>
                )}
            </div>

            <div className="flex flex-col gap-1.5">
                <h3 className="text-xs font-semibold uppercase tracking-wider text-zinc-400">Webhook Payload</h3>
                <pre className="pg-scroll max-h-56 overflow-auto rounded-xl border border-white/10 bg-[#0A0C12] p-3 font-mono text-xs leading-relaxed text-emerald-100/90">
                    {JSON.stringify(log.payload, null, 2)}
                </pre>
            </div>
        </aside>
    );
}
