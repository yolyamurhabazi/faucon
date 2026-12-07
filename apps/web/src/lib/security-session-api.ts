import { cookies } from "next/headers";

export interface AccountSession {
  public_id: string;
  current: boolean;
  created_at: string;
  last_seen_at: string;
  expires_at: string;
}

export interface MFAStatus {
  enabled: boolean;
  pending: boolean;
  confirmed_at?: string;
  recovery_codes_remaining: number;
}

export class SecuritySessionError extends Error {
  constructor(public status: number, message: string) { super(message); }
}

export async function getAccountSessions(): Promise<AccountSession[]> {
  const cookieStore = await cookies();
  const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
  const response = await fetch(`${apiBaseURL}/api/v3/auth/sessions`, { headers: { Accept: "application/json", Cookie: cookieStore.toString() }, cache: "no-store", signal: AbortSignal.timeout(10_000) });
  const payload = await response.json() as { success?: boolean; data?: { items?: AccountSession[] }; error?: { message?: string } };
  if (!response.ok || !payload.success) throw new SecuritySessionError(response.status, payload.error?.message ?? "Les sessions sont indisponibles.");
  return payload.data?.items ?? [];
}

export async function getMFAStatus(): Promise<MFAStatus> {
  const cookieStore = await cookies();
  const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
  const response = await fetch(`${apiBaseURL}/api/v3/auth/mfa`, { headers: { Accept: "application/json", Cookie: cookieStore.toString() }, cache: "no-store", signal: AbortSignal.timeout(10_000) });
  const payload = await response.json() as { success?: boolean; data?: MFAStatus; error?: { message?: string } };
  if (!response.ok || !payload.success || !payload.data) throw new SecuritySessionError(response.status, payload.error?.message ?? "La double authentification est indisponible.");
  return payload.data;
}
