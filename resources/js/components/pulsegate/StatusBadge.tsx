import type { WebhookStatus } from '../../types/pulsegate';

const STATUS_STYLES: Record<WebhookStatus, { dot: string; badge: string; label: string }> = {
    queued: {
        dot: 'bg-violet-300',
        badge: 'border-violet-300/25 bg-violet-300/10 text-violet-200',
        label: 'Queued',
    },
    processing: {
        dot: 'bg-sky-300 animate-pulse',
        badge: 'border-sky-300/25 bg-sky-300/10 text-sky-200',
        label: 'Processing',
    },
    delivered: {
        dot: 'bg-emerald-300',
        badge: 'border-emerald-300/25 bg-emerald-300/10 text-emerald-200',
        label: 'Delivered',
    },
    failed: {
        dot: 'bg-rose-300',
        badge: 'border-rose-300/25 bg-rose-300/10 text-rose-200',
        label: 'Failed',
    },
};

export function StatusBadge({ status }: { status: WebhookStatus }) {
    const style = STATUS_STYLES[status] ?? STATUS_STYLES.queued;

    return (
        <span
            className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs font-medium tracking-tight ${style.badge}`}
        >
            <span className={`size-1.5 rounded-full ${style.dot}`} aria-hidden="true" />
            {style.label}
        </span>
    );
}
