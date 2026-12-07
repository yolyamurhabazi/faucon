export interface ApiEnvelope<T> {
    success: boolean;
    data: T;
    html?: Record<string, string>;
    meta?: Record<string, unknown>;
    message?: string | null;
}

export class HttpError extends Error {
    constructor(message: string, public readonly status: number, public readonly errors: Record<string, string[]> = {}) {
        super(message);
    }
}

const csrfToken = () => document.querySelector<HTMLMetaElement>('meta[name="csrf-token"]')?.content ?? '';
const idempotencyKey = () => window.crypto?.randomUUID?.() ?? `${Date.now()}-${Math.random().toString(16).slice(2)}`;

export async function request<T>(url: string, options: RequestInit & { idempotent?: boolean } = {}): Promise<ApiEnvelope<T>> {
    const headers = new Headers(options.headers);
    headers.set('Accept', 'application/json');
    headers.set('X-Requested-With', 'XMLHttpRequest');
    if (!['GET', 'HEAD'].includes((options.method ?? 'GET').toUpperCase())) {
        headers.set('X-CSRF-TOKEN', csrfToken());
        if (options.idempotent !== false) headers.set('Idempotency-Key', idempotencyKey());
    }
    const response = await fetch(url, { credentials: 'same-origin', ...options, headers });
    const payload = await response.json().catch(() => ({}));
    if (response.status === 401) {
        const redirect = encodeURIComponent(window.location.pathname + window.location.search);
        window.location.assign(`/login?redirect=${redirect}`);
        throw new HttpError('Authentication required.', 401);
    }
    if (!response.ok) throw new HttpError(payload.message || response.statusText || 'Request failed.', response.status, payload.errors || {});
    return payload as ApiEnvelope<T>;
}

export function formData(values: Record<string, string | number | boolean | null | undefined>): FormData {
    const body = new FormData();
    Object.entries(values).forEach(([key, value]) => {
        if (value !== null && value !== undefined) body.append(key, typeof value === 'boolean' ? (value ? '1' : '0') : String(value));
    });
    return body;
}
