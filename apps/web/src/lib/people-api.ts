import "server-only";

export type PublicPeopleRole = "teacher" | "organization";

export interface PublicPersonCourse {
  public_id: string;
  slug: string;
  title: string;
  summary?: string;
  image?: string;
}

export interface PublicPerson {
  public_id: string;
  username: string;
  url: string;
  display_name: string;
  role: PublicPeopleRole;
  bio?: string;
  headline?: string;
  about?: string;
  avatar?: string;
  cover?: string;
  contact_verified: boolean;
  metrics: { courses: number; students: number; instructors: number; products: number };
  courses: PublicPersonCourse[];
  created_at: string;
  updated_at: string;
}

export interface PeoplePagination { current_page: number; last_page: number; per_page: number; total: number; }
export type PeopleSearchParameters = Record<string, string | string[] | undefined>;
interface APIResponse<T> { success: boolean; data?: T; error?: { message?: string }; meta?: { pagination?: PeoplePagination }; }
export class PublicPersonNotFoundError extends Error {}

const apiBaseURL = process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081";
const filters = ["search", "category", "country", "province", "city", "district", "meeting_type", "population", "day", "min_time", "max_time", "verified", "with_courses", "sort", "page", "per_page"] as const;

export async function getPublicPeople(role: PublicPeopleRole, source: PeopleSearchParameters) {
  const parameters = new URLSearchParams();
  for (const key of filters) {
    const raw = source[key];
    const value = Array.isArray(raw) ? raw[0] : raw;
    if (typeof value === "string" && value.trim()) parameters.set(key, value.trim().slice(0, 200));
  }
  parameters.set("locale", "fr");
  parameters.set("per_page", parameters.get("per_page") ?? (role === "teacher" ? "10" : "9"));
  const endpoint = role === "teacher" ? "instructors" : "organizations";
  const payload = await requestAPI<PublicPerson[]>(`/api/v3/${endpoint}?${parameters}`);
  if (!payload.meta?.pagination) throw new Error("People API omitted pagination metadata");
  return { items: payload.data ?? [], pagination: payload.meta.pagination, parameters };
}

export async function getPublicPerson(identifier: string) {
  const payload = await requestAPI<PublicPerson>(`/api/v3/people/${encodeURIComponent(identifier)}?locale=fr`);
  if (!payload.data) throw new PublicPersonNotFoundError("Profile not found");
  return payload.data;
}

export function peopleAssetURL(path?: string) {
  if (!path) return "";
  if (/^https?:\/\//i.test(path)) return path;
  return `/${path.replace(/^\/+/, "")}`;
}

async function requestAPI<T>(path: string): Promise<APIResponse<T>> {
  const response = await fetch(`${apiBaseURL}${path}`, { headers: { Accept: "application/json", "Accept-Language": "fr" }, cache: "no-store", signal: AbortSignal.timeout(5_000) });
  const payload = await response.json() as APIResponse<T>;
  if (response.status === 404) throw new PublicPersonNotFoundError(payload.error?.message ?? "Profile not found");
  if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? `People API returned ${response.status}`);
  return payload;
}
