import type { TelemetryResponse } from '../../types/pulsegate';

export function TelemetryGrid({ metrics }: { metrics: TelemetryResponse }) {
    const { engine, counts } = metrics;

    const totalFinished = counts.delivered + counts.failed;
    const successRate = totalFinished > 0 ? Math.round((counts.delivered / totalFinished) * 1000) / 10 : 100;

    const cards = [
        {
            label: 'Total Received',
            value: counts.total_logs.toLocaleString(),
            sub: `${engine.received.toLocaleString()} this session`,
            accent: 'text-violet-200',
            dot: 'bg-violet-300',
        },
        {
            label: 'Delivered',
            value: counts.delivered.toLocaleString(),
            sub: `${successRate}% delivery rate`,
            accent: 'text-emerald-200',
            dot: 'bg-emerald-300',
        },
        {
            label: 'Failed',
            value: counts.failed.toLocaleString(),
            sub: `${engine.retried.toLocaleString()} workflow retries`,
            accent: 'text-rose-200',
            dot: 'bg-rose-300',
        },
        {
            label: 'In-Flight / Queue',
            value: `${engine.in_flight} / ${engine.queue_depth}`,
            sub: `${engine.workers} workers · cap ${engine.queue_capacity}`,
            accent: 'text-sky-200',
            dot: 'bg-sky-300',
        },
        {
            label: 'Avg Fan-Out Latency',
            value: `${engine.avg_latency_ms.toFixed(1)} ms`,
            sub: `last ${engine.last_latency_ms} ms · ${counts.total_attempts} attempts`,
            accent: 'text-amber-200',
            dot: 'bg-amber-300',
        },
    ];

    const history = engine.history.slice(-16);
    const maxVal = Math.max(1, ...history.map((p) => p.received));

    return (
        <section aria-label="Gateway telemetry" className="grid gap-3 sm:grid-cols-2 lg:grid-cols-5">
            {cards.map((card) => (
                <div
                    key={card.label}
                    className="flex flex-col justify-between rounded-2xl border border-white/10 bg-[#11141D] p-4 shadow-sm"
                >
                    <div className="flex items-center justify-between gap-2">
                        <span className="text-xs font-medium text-zinc-400">{card.label}</span>
                        <span className={`size-2 rounded-full ${card.dot}`} aria-hidden="true" />
                    </div>
                    <div className={`mt-3 font-mono text-2xl font-semibold tabular-nums tracking-tight ${card.accent}`}>
                        {card.value}
                    </div>
                    <div className="mt-1 text-xs text-zinc-500 tabular-nums">{card.sub}</div>
                </div>
            ))}

            {history.length > 1 && (
                <div className="flex items-center justify-between gap-4 rounded-2xl border border-white/10 bg-[#11141D] px-4 py-3 sm:col-span-2 lg:col-span-5">
                    <div className="flex flex-col gap-0.5">
                        <span className="text-xs font-medium text-zinc-300">Periodic Tick Telemetry Stream</span>
                        <span className="text-[11px] text-zinc-500">
                            Last {history.length} snapshots (5s tick interval)
                        </span>
                    </div>
                    <div
                        className="flex h-8 items-end gap-1"
                        role="img"
                        aria-label={`Throughput across last ${history.length} snapshots`}
                    >
                        {history.map((point, idx) => {
                            const heightPct = Math.max(18, Math.round((point.received / maxVal) * 100));
                            return (
                                <div
                                    key={`${point.timestamp}-${idx}`}
                                    title={`${point.received} received · ${point.avg_latency_ms} ms avg`}
                                    style={{ height: `${heightPct}%` }}
                                    className="w-2 rounded-sm bg-emerald-300/60 transition-all"
                                />
                            );
                        })}
                    </div>
                </div>
            )}
        </section>
    );
}
