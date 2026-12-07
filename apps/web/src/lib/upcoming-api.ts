import "server-only";

export interface UpcomingCourse {
  public_id: string;
  slug: string;
  type: "webinar" | "course" | "text_lesson";
  title: string;
  summary?: string;
  description?: string;
  seo_description?: string;
  thumbnail?: string;
  cover_image?: string;
  demo_video?: string;
  demo_video_source?: string;
  publish_at?: string;
  timezone?: string;
  points: number;
  capacity?: number;
  price_minor: number;
  currency: string;
  duration_minutes?: number;
  sections_count?: number;
  parts_count?: number;
  planned_progress_percent?: number;
  features: { support: boolean; certificate: boolean; quizzes: boolean; downloadable: boolean; forum: boolean; assignments: boolean };
  teacher: { public_id: string; display_name: string; username?: string; avatar?: string };
  creator: { public_id: string; display_name: string; username?: string; avatar?: string };
  category?: { public_id: string; slug: string; title: string };
  assigned_course?: { public_id: string; slug: string; title: string };
  followers_count: number;
  created_at: string;
  updated_at: string;
  canonical_path: string;
}

export interface UpcomingPagination { current_page: number; last_page: number; per_page: number; total: number }
export type UpcomingSearchParameters = Record<string, string | string[] | undefined>;
interface APIResponse<T> { success: boolean; data?: T; error?: { code?: string; message?: string }; meta?: { pagination?: UpcomingPagination; api_version?: string } }

export class UpcomingCourseNotFoundError extends Error {}

const apiBaseURL = process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081";
const acceptedFilters = ["search", "q", "category", "type", "sort", "page", "per_page"] as const;

export function normalizedUpcomingParameters(source: UpcomingSearchParameters) {
  const parameters = new URLSearchParams();
  for (const key of acceptedFilters) {
    const raw = source[key];
    const value = Array.isArray(raw) ? raw[0] : raw;
    if (typeof value === "string" && value.trim() !== "") parameters.set(key, value.trim().slice(0, 255));
  }
  parameters.set("locale", "fr");
  parameters.set("per_page", parameters.get("per_page") ?? "9");
  return parameters;
}

export async function getUpcomingCatalog(source: UpcomingSearchParameters) {
  const parameters = normalizedUpcomingParameters(source);
  const payload = await requestAPI<UpcomingCourse[]>(`/api/v3/upcoming-courses?${parameters.toString()}`);
  if (!payload.meta?.pagination) throw new Error("Upcoming course API omitted pagination metadata");
  return { courses: payload.data ?? [], pagination: payload.meta.pagination };
}

export async function getUpcomingCourse(identifier: string) {
  const payload = await requestAPI<UpcomingCourse>(`/api/v3/upcoming-courses/${encodeURIComponent(identifier)}?locale=fr`);
  if (!payload.data) throw new UpcomingCourseNotFoundError("Upcoming course not found");
  return payload.data;
}

export function upcomingAssetURL(path?: string) {
  if (!path) return "";
  if (/^https?:\/\//i.test(path)) return path;
  return `/${path.replace(/^\/+/, "")}`;
}

export function formatUpcomingPrice(course: Pick<UpcomingCourse, "price_minor" | "currency">) {
  if (course.price_minor === 0) return "Gratuit";
  return new Intl.NumberFormat("fr-FR", { style: "currency", currency: course.currency }).format(course.price_minor / 100);
}

async function requestAPI<T>(path: string): Promise<APIResponse<T>> {
  const response = await fetch(`${apiBaseURL}${path}`, {
    headers: { Accept: "application/json", "Accept-Language": "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(5_000),
  });
  const payload = (await response.json()) as APIResponse<T>;
  if (response.status === 404) throw new UpcomingCourseNotFoundError(payload.error?.message ?? "Upcoming course not found");
  if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? `Upcoming course API returned ${response.status}`);
  return payload;
}
