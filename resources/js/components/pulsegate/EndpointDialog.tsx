import { useForm } from '@inertiajs/react';
import { useEffect, useId, useRef } from 'react';

type EndpointDialogProps = {
    open: boolean;
    onClose: () => void;
    appUrl: string;
};

export function EndpointDialog({ open, onClose, appUrl }: EndpointDialogProps) {
    const dialogRef = useRef<HTMLDialogElement>(null);
    const titleId = useId();
    const defaultBase = appUrl || 'http://127.0.0.1:8000';

    const { data, setData, post, processing, errors, reset, clearErrors } = useForm({
        name: '',
        slug: '',
        target_urls_text: `${defaultBase}/api/sink/billing\n${defaultBase}/api/sink/analytics`,
        secret: '',
        max_retries: 3,
        is_active: true,
    });

    useEffect(() => {
        const dialog = dialogRef.current;
        if (!dialog) return;

        if (open && !dialog.open) {
            dialog.showModal();
        } else if (!open && dialog.open) {
            dialog.close();
        }
    }, [open]);

    useEffect(() => {
        const dialog = dialogRef.current;
        if (!dialog || 'closedBy' in HTMLDialogElement.prototype) return;

        const isOutside = (e: PointerEvent) => {
            const rect = dialog.getBoundingClientRect();
            return e.clientX < rect.left || e.clientX > rect.right || e.clientY < rect.top || e.clientY > rect.bottom;
        };

        let pressedOutside = false;
        const onDown = (e: PointerEvent) => {
            pressedOutside = isOutside(e);
        };
        const onUp = (e: PointerEvent) => {
            if (pressedOutside && isOutside(e)) {
                dialog.close();
            }
        };

        dialog.addEventListener('pointerdown', onDown);
        dialog.addEventListener('pointerup', onUp);
        return () => {
            dialog.removeEventListener('pointerdown', onDown);
            dialog.removeEventListener('pointerup', onUp);
        };
    }, []);

    function handleClose() {
        const dialog = dialogRef.current;
        if (dialog) {
            dialog.returnValue = '';
        }
        clearErrors();
        onClose();
    }

    function handleSubmit(e: React.FormEvent) {
        e.preventDefault();
        post('/endpoints', {
            preserveScroll: true,
            onSuccess: () => {
                reset();
                onClose();
            },
        });
    }

    function autoSlug(name: string) {
        const generated = name
            .toLowerCase()
            .replace(/[^a-z0-9]+/g, '-')
            .replace(/^-+|-+$/g, '')
            .slice(0, 64);
        setData('name', name);
        if (!data.slug || data.slug === generated.slice(0, data.slug.length)) {
            setData('slug', generated);
        }
    }

    const fieldErrors = errors as Record<string, string | undefined>;

    return (
        <dialog
            ref={dialogRef}
            aria-labelledby={titleId}
            onClose={handleClose}
            {...({ closedby: 'any' } as Record<string, string>)}
            className="pg-dialog m-auto w-full max-w-lg rounded-2xl border border-white/10 bg-[#11141D] p-0 text-zinc-100 shadow-2xl"
        >
            <div className="flex items-center justify-between border-b border-white/10 px-6 py-4">
                <div>
                    <h1 id={titleId} className="text-base font-semibold tracking-tight text-zinc-50">
                        Register Webhook Endpoint
                    </h1>
                    <p className="mt-0.5 text-xs text-zinc-400">
                        Accepts POST traffic at{' '}
                        <code className="font-mono text-violet-200">/hook/&#123;slug&#125;</code> and fans out
                        concurrently.
                    </p>
                </div>
                <button
                    type="button"
                    onClick={() => dialogRef.current?.close()}
                    aria-label="Close dialog"
                    className="rounded-lg border border-white/10 px-2.5 py-1 text-xs text-zinc-400 transition hover:border-white/20 hover:text-zinc-100"
                >
                    Esc
                </button>
            </div>

            <form onSubmit={handleSubmit} className="flex flex-col gap-4 p-6">
                <div className="grid gap-4 sm:grid-cols-2">
                    <label className="flex flex-col gap-1.5 text-xs font-medium text-zinc-300">
                        Display Name
                        <input
                            type="text"
                            autoFocus
                            required
                            value={data.name}
                            onChange={(e) => autoSlug(e.target.value)}
                            placeholder="Billing Events"
                            className="rounded-xl border border-white/10 bg-[#0A0C12] px-3 py-2 text-sm text-zinc-100 placeholder:text-zinc-600 focus:border-emerald-300/50 focus:outline-none"
                        />
                        {fieldErrors.name && <span className="text-xs text-rose-300">{fieldErrors.name}</span>}
                    </label>

                    <label className="flex flex-col gap-1.5 text-xs font-medium text-zinc-300">
                        Ingestion Slug
                        <input
                            type="text"
                            required
                            value={data.slug}
                            onChange={(e) => setData('slug', e.target.value)}
                            placeholder="billing-events"
                            className="rounded-xl border border-white/10 bg-[#0A0C12] px-3 py-2 font-mono text-sm text-zinc-100 placeholder:text-zinc-600 focus:border-emerald-300/50 focus:outline-none"
                        />
                        {fieldErrors.slug && <span className="text-xs text-rose-300">{fieldErrors.slug}</span>}
                    </label>
                </div>

                <label className="flex flex-col gap-1.5 text-xs font-medium text-zinc-300">
                    Target Fan-Out URLs (one per line)
                    <textarea
                        rows={3}
                        required
                        value={data.target_urls_text}
                        onChange={(e) => setData('target_urls_text', e.target.value)}
                        placeholder="http://127.0.0.1:8000/api/sink/ok"
                        className="rounded-xl border border-white/10 bg-[#0A0C12] px-3 py-2 font-mono text-xs text-zinc-100 placeholder:text-zinc-600 focus:border-emerald-300/50 focus:outline-none"
                    />
                    {fieldErrors.target_urls && (
                        <span className="text-xs text-rose-300">{fieldErrors.target_urls}</span>
                    )}
                </label>

                <div className="grid gap-4 sm:grid-cols-2">
                    <label className="flex flex-col gap-1.5 text-xs font-medium text-zinc-300">
                        HMAC Secret (optional)
                        <input
                            type="text"
                            value={data.secret}
                            onChange={(e) => setData('secret', e.target.value)}
                            placeholder="whsec_..."
                            className="rounded-xl border border-white/10 bg-[#0A0C12] px-3 py-2 font-mono text-xs text-zinc-100 placeholder:text-zinc-600 focus:border-emerald-300/50 focus:outline-none"
                        />
                    </label>

                    <label className="flex flex-col gap-1.5 text-xs font-medium text-zinc-300">
                        Max Retries (10s / 60s / 300s)
                        <input
                            type="number"
                            min={0}
                            max={10}
                            value={data.max_retries}
                            onChange={(e) => setData('max_retries', Number(e.target.value))}
                            className="rounded-xl border border-white/10 bg-[#0A0C12] px-3 py-2 font-mono text-sm tabular-nums text-zinc-100 focus:border-emerald-300/50 focus:outline-none"
                        />
                        {fieldErrors.max_retries && (
                            <span className="text-xs text-rose-300">{fieldErrors.max_retries}</span>
                        )}
                    </label>
                </div>

                <label className="flex items-center gap-2.5 text-xs text-zinc-300">
                    <input
                        type="checkbox"
                        checked={data.is_active}
                        onChange={(e) => setData('is_active', e.target.checked)}
                        className="size-4 rounded border-white/20 bg-[#0A0C12]"
                    />
                    Accept incoming webhooks immediately
                </label>

                <div className="mt-2 flex items-center justify-end gap-2 border-t border-white/10 pt-4">
                    <button
                        type="button"
                        onClick={() => dialogRef.current?.close()}
                        className="rounded-xl border border-white/10 px-4 py-2 text-xs font-medium text-zinc-300 transition hover:bg-white/5"
                    >
                        Cancel
                    </button>
                    <button
                        type="submit"
                        disabled={processing}
                        className="rounded-xl bg-emerald-300 px-4 py-2 text-xs font-semibold text-zinc-950 transition hover:bg-emerald-200 disabled:opacity-50"
                    >
                        {processing ? 'Creating...' : 'Create Endpoint'}
                    </button>
                </div>
            </form>
        </dialog>
    );
}
