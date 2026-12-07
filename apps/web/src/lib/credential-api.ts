import "server-only";

export interface ProfessionalCredential {
  id: string;
  holder: string;
  skill: string;
  type: "declaration" | "course" | "quiz" | "assignment" | "certificate" | "project" | "endorsement" | "organization";
  level: number;
  score: number | null;
  verified_at: string;
  skill_title: string;
  holder_name: string;
  holder_portfolio: string;
  issuer: { name: string; portfolio?: string } | null;
  issued_at: string;
  verified: true;
  integrity: { algorithm: "sha256"; digest: string };
  verification_url: string;
}

interface Envelope<T> { success: boolean; data?: T; error?: { message?: string }; }
export class CredentialNotFoundError extends Error {}

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function getProfessionalCredential(publicID: string): Promise<ProfessionalCredential> {
  const response = await fetch(`${apiBaseURL}/api/v3/credentials/${encodeURIComponent(publicID)}?locale=fr`, {
    headers: { Accept: "application/json", "Accept-Language": "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(5_000),
  });
  const payload = await response.json() as Envelope<ProfessionalCredential>;
  if (response.status === 404) throw new CredentialNotFoundError(payload.error?.message ?? "Credential not found");
  if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? `Credential API returned ${response.status}`);
  return payload.data;
}
