import "server-only";

import { cookies, headers } from "next/headers";

export interface CertificateSummary {
  public_id: string;
  verification_code: string;
  kind: "course" | "quiz" | "bundle";
  status: "active" | "revoked";
  title: string;
  learner_name: string;
  issuer_name: string;
  course_public_id?: string;
  course_slug?: string;
  quiz_public_id?: string;
  grade?: number;
  issued_at: string;
  revoked_at?: string;
  revocation_reason?: string;
  verification_path: string;
  print_path: string;
}

export interface CertificatePage {
  items: CertificateSummary[];
  pagination: { current_page: number; last_page: number; per_page: number; total: number };
}

interface Envelope<T> {
  success: boolean;
  data?: T;
  error?: { code?: string; message?: string };
  meta?: { pagination?: CertificatePage["pagination"] };
}

export class CertificateAPIError extends Error {
  constructor(public readonly status: number, message: string) {
    super(message);
  }
}

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function getMyCertificates(input: { kind?: string; status?: string; search?: string; page?: number } = {}): Promise<CertificatePage> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const query = new URLSearchParams({
    kind: input.kind ?? "",
    status: input.status ?? "",
    search: input.search ?? "",
    page: String(input.page ?? 1),
    per_page: "12",
  });
  const response = await fetch(`${apiBaseURL}/api/v3/me/certificates?${query}`, {
    headers: {
      Accept: "application/json",
      Cookie: cookieStore.toString(),
      "Accept-Language": requestHeaders.get("accept-language") ?? "fr",
    },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = (await response.json()) as Envelope<CertificateSummary[]>;
  if (!response.ok || !payload.success || !payload.data || !payload.meta?.pagination) {
    throw new CertificateAPIError(response.status, payload.error?.message ?? "Certificates unavailable");
  }
  return { items: payload.data, pagination: payload.meta.pagination };
}

export async function getPublicCertificate(code: string): Promise<CertificateSummary> {
  const response = await fetch(`${apiBaseURL}/api/v3/certificates/${encodeURIComponent(code)}`, {
    headers: { Accept: "application/json" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = (await response.json()) as Envelope<CertificateSummary>;
  if (!response.ok || !payload.success || !payload.data) {
    throw new CertificateAPIError(response.status, payload.error?.message ?? "Certificate unavailable");
  }
  return payload.data;
}
