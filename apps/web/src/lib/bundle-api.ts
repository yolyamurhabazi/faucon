import "server-only";

export interface LearningBundleCourse {
  public_id: string;
  slug: string;
  title: string;
  summary?: string;
  thumbnail?: string;
  duration_minutes: number;
  price_minor: number;
  currency: string;
  display_order: number;
}

export interface LearningBundle {
  public_id: string;
  slug: string;
  title: string;
  summary?: string;
  description?: string;
  seo_description?: string;
  thumbnail?: string;
  cover_image?: string;
  demo_video?: string;
  demo_video_source?: string;
  price_minor: number;
  courses_price_minor: number;
  currency: string;
  certificate: boolean;
  subscription: boolean;
  access_days?: number;
  points: number;
  teacher: { public_id: string; display_name: string; username?: string; avatar?: string };
  category?: { public_id: string; slug: string; title: string };
  metrics: { courses: number; duration_minutes: number };
  courses: LearningBundleCourse[];
  created_at: string;
  updated_at: string;
  canonical_path: string;
}

export interface BundlePagination { current_page: number; last_page: number; per_page: number; total: number }
export type BundleSearchParameters = Record<string, string | string[] | undefined>;
interface APIResponse<T> { success: boolean; data?: T; error?: { code?: string; message?: string }; meta?: { pagination?: BundlePagination; api_version?: string } }

export class BundleNotFoundError extends Error {}

const apiBaseURL = process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081";
const acceptedFilters = ["search", "q", "category", "pricing", "certificate", "sort", "page", "per_page"] as const;

export function normalizedBundleParameters(source: BundleSearchParameters) {
  const parameters = new URLSearchParams();
  for (const key of acceptedFilters) {
    const raw = source[key];
    const value = Array.isArray(raw) ? raw[0] : raw;
    if (typeof value === "string" && value.trim() !== "") parameters.set(key, value.trim().slice(0, 255));
  }
  parameters.set("locale", "fr");
  parameters.set("per_page", parameters.get("per_page") ?? "12");
  return parameters;
}

export async function getBundleCatalog(source: BundleSearchParameters) {
  const parameters = normalizedBundleParameters(source);
  const payload = await requestAPI<LearningBundle[]>(`/api/v3/bundles?${parameters.toString()}`);
  if (!payload.meta?.pagination) throw new Error("Bundle API omitted pagination metadata");
  return { bundles: payload.data ?? [], pagination: payload.meta.pagination };
}

export async function getBundle(identifier: string) {
  const payload = await requestAPI<LearningBundle>(`/api/v3/bundles/${encodeURIComponent(identifier)}?locale=fr`);
  if (!payload.data) throw new BundleNotFoundError("Bundle not found");
  return payload.data;
}

export function bundleAssetURL(path?: string) {
  if (!path) return "";
  if (/^https?:\/\//i.test(path)) return path;
  return `/${path.replace(/^\/+/, "")}`;
}

export function formatBundlePrice(bundle: Pick<LearningBundle, "price_minor" | "currency">) {
  if (bundle.price_minor === 0) return "Gratuit";
  return new Intl.NumberFormat("fr-FR", { style: "currency", currency: bundle.currency }).format(bundle.price_minor / 100);
}

async function requestAPI<T>(path: string): Promise<APIResponse<T>> {
  const response = await fetch(`${apiBaseURL}${path}`, {
    headers: { Accept: "application/json", "Accept-Language": "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(5_000),
  });
  const payload = (await response.json()) as APIResponse<T>;
  if (response.status === 404) throw new BundleNotFoundError(payload.error?.message ?? "Bundle not found");
  if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? `Bundle API returned ${response.status}`);
  return payload;
}
