import "server-only";

export interface LandingPerson {
  public_id: string;
  display_name: string;
  username?: string;
  avatar?: string;
  headline?: string;
}

export interface LandingComponent {
  public_id: string;
  key: string;
  category: string;
  position: number;
  content: Record<string, unknown>;
  people?: LandingPerson[];
  preview_image?: string;
}

export interface PublicLanding {
  public_id: string;
  slug: string;
  title: string;
  preview_image?: string;
  components: LandingComponent[];
  created_at: string;
  updated_at: string;
  canonical_path: string;
}

interface APIEnvelope<T> {
  success: boolean;
  data?: T;
  error?: { code?: string; message?: string };
}

export class LandingNotFoundError extends Error {}

const apiBaseURL = process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081";

export async function getLanding(slug: string, locale = "fr") {
  const normalized = slug.trim().slice(0, 160);
  const response = await fetch(`${apiBaseURL}/api/v3/landings/${encodeURIComponent(normalized)}?locale=${encodeURIComponent(locale)}`, {
    headers: { Accept: "application/json", "Accept-Language": locale },
    cache: "no-store",
    signal: AbortSignal.timeout(5_000),
  });
  const payload = (await response.json()) as APIEnvelope<PublicLanding>;
  if (response.status === 404) throw new LandingNotFoundError(payload.error?.message ?? "Landing not found");
  if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? `Landing API returned ${response.status}`);
  return payload.data;
}

export function landingAssetURL(value: unknown) {
  if (typeof value !== "string") return "";
  const path = value.trim();
  if (!/^\/(?:store|assets)\/[A-Za-z0-9_./-]+$/.test(path)) return "";
  return path;
}
