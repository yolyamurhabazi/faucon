import "server-only";

export interface ProfessionalSkill {
  public_id: string;
  slug: string;
  title: string;
  category?: string;
  level: number;
  progress: number;
  status: "declared" | "learning" | "acquired" | "assessed" | "demonstrated" | "endorsed" | "verified";
  evidence_count: number;
  verified: boolean;
}

export interface ProfessionalProfile {
  public_id: string;
  account_public_id: string;
  slug: string;
  url: string;
  display_name: string;
  avatar?: string;
  professional_title?: string;
  summary?: string;
  availability: "unavailable" | "open_to_work" | "open_to_freelance" | "open_to_both";
  location?: string;
  preferred_work_arrangement?: "on_site" | "remote" | "hybrid";
  preferred_currency?: string;
  contact_verified: boolean;
  skills: ProfessionalSkill[];
  metrics: { visible_skills: number; verified_evidence: number; certificates: number; publications: number };
}

export interface ProfessionalPagination {
  current_page: number;
  last_page: number;
  per_page: number;
  total: number;
}

export type ProfessionalSearchParameters = Record<string, string | string[] | undefined>;
interface APIResponse<T> { success: boolean; data?: T; error?: { message?: string }; meta?: { pagination?: ProfessionalPagination }; }
export class ProfessionalProfileNotFoundError extends Error {}

const apiBaseURL = process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081";
const acceptedFilters = ["search", "skill", "availability", "location", "work_arrangement", "sort", "page", "per_page"] as const;

export function normalizedProfessionalParameters(source: ProfessionalSearchParameters) {
  const parameters = new URLSearchParams();
  for (const key of acceptedFilters) {
    const raw = source[key];
    const value = Array.isArray(raw) ? raw[0] : raw;
    if (typeof value === "string" && value.trim()) parameters.set(key, value.trim().slice(0, 255));
  }
  parameters.set("locale", "fr");
  parameters.set("per_page", parameters.get("per_page") ?? "12");
  return parameters;
}

export async function getProfessionalDirectory(source: ProfessionalSearchParameters, freelancersOnly: boolean) {
  const parameters = normalizedProfessionalParameters(source);
  const path = freelancersOnly ? "/api/v3/freelancers" : "/api/v3/profiles";
  const payload = await requestAPI<ProfessionalProfile[]>(`${path}?${parameters.toString()}`);
  if (!payload.meta?.pagination) throw new Error("Professional API omitted pagination metadata");
  return { profiles: payload.data ?? [], pagination: payload.meta.pagination, parameters };
}

export async function getProfessionalProfile(identifier: string) {
  const payload = await requestAPI<ProfessionalProfile>(`/api/v3/profiles/${encodeURIComponent(identifier)}?locale=fr`);
  if (!payload.data) throw new ProfessionalProfileNotFoundError("Profile not found");
  return payload.data;
}

export function professionalAssetURL(path?: string) {
  if (!path) return "";
  if (/^https?:\/\//i.test(path)) return path;
  return `/${path.replace(/^\/+/, "")}`;
}

async function requestAPI<T>(path: string): Promise<APIResponse<T>> {
  const response = await fetch(`${apiBaseURL}${path}`, { headers: { Accept: "application/json", "Accept-Language": "fr" }, cache: "no-store", signal: AbortSignal.timeout(5_000) });
  const payload = await response.json() as APIResponse<T>;
  if (response.status === 404) throw new ProfessionalProfileNotFoundError(payload.error?.message ?? "Profile not found");
  if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? `Professional API returned ${response.status}`);
  return payload;
}
