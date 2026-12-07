import { cookies, headers } from "next/headers";

export interface OperationalHealth {
  status: "healthy" | "attention" | "degraded";
  generated_at: string;
  database: { status: "ready"; migration_version: number; size_bytes: number; open_connections: number; in_use_connections: number; idle_connections: number; latency_ms: number };
  redis: { status: "ready" | "degraded" | "unavailable"; latency_ms: number; event_stream_length: number };
  outbox: { pending: number; failed: number; locked: number; oldest_pending_seconds: number; maximum_attempts: number };
  payments: { webhooks_received: number; webhooks_failed: number; reconciliations_requiring_review: number; payouts_requested: number };
  maintenance: { expired_idempotency_keys: number };
}

interface Envelope<T> { success: boolean; data?: T; error?: { message?: string }; }

export class OperationsSessionError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

const apiBaseURL = process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081";

export async function getOperationalHealth(): Promise<OperationalHealth> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const response = await fetch(`${apiBaseURL}/api/v3/admin/operations/health`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as Envelope<OperationalHealth>;
  if (!response.ok || !payload.success || !payload.data) throw new OperationsSessionError(response.status, payload.error?.message ?? "Operational health unavailable");
  return payload.data;
}
