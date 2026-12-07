import "server-only";

export interface LearningCategory {
  public_id: string;
  slug: string;
  title: string;
  subtitle?: string;
  cover_image?: string;
  course_count: number;
}

export interface LearningChapterItem {
  public_id: string;
  type: string;
  display_order: number;
}

export interface LearningChapter {
  public_id: string;
  title: string;
  display_order: number;
  require_all_contents: boolean;
  items: LearningChapterItem[];
}

export interface LearningCourse {
  public_id: string;
  slug: string;
  type: string;
  title: string;
  summary?: string;
  description?: string;
  seo_description?: string;
  thumbnail?: string;
  cover_image?: string;
  duration_minutes: number;
  capacity?: number;
  starts_at?: string;
  price_minor: number;
  currency: string;
  certificate: boolean;
  support: boolean;
  forum: boolean;
  downloadable: boolean;
  teacher: { public_id: string; display_name: string; username?: string };
  category?: LearningCategory;
  counters: { chapters: number; items: number; sales: number };
  created_at: string;
  updated_at: string;
  canonical_path: string;
  chapters?: LearningChapter[];
  prerequisites?: Array<{ public_id: string; slug: string; title: string; required: boolean; canonical_path: string }>;
}

export interface LearningPagination {
  current_page: number;
  last_page: number;
  per_page: number;
  total: number;
}

export type LearningSearchParameters = Record<string, string | string[] | undefined>;

interface APIResponse<T> {
  success: boolean;
  data?: T;
  error?: { code?: string; message?: string };
  meta?: { pagination?: LearningPagination; api_version?: string };
}

export class CourseNotFoundError extends Error {}

const apiBaseURL = process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081";
const acceptedFilters = ["search", "q", "category", "type", "pricing", "sort", "page", "per_page"] as const;

export function normalizedLearningParameters(source: LearningSearchParameters) {
  const parameters = new URLSearchParams();
  for (const key of acceptedFilters) {
    const raw = source[key];
    const value = Array.isArray(raw) ? raw[0] : raw;
    if (typeof value === "string" && value.trim() !== "") {
      parameters.set(key, value.trim().slice(0, 255));
    }
  }
  parameters.set("locale", "fr");
  parameters.set("per_page", parameters.get("per_page") ?? "12");
  return parameters;
}

export async function getCourseCatalog(source: LearningSearchParameters) {
  const parameters = normalizedLearningParameters(source);
  const payload = await requestAPI<LearningCourse[]>(`/api/v3/courses?${parameters.toString()}`);
  if (!payload.meta?.pagination) throw new Error("Course API omitted pagination metadata");
  return { courses: payload.data ?? [], pagination: payload.meta.pagination };
}

export async function getCourse(identifier: string) {
  const payload = await requestAPI<LearningCourse>(`/api/v3/courses/${encodeURIComponent(identifier)}?locale=fr`);
  if (!payload.data) throw new CourseNotFoundError("Course not found");
  return payload.data;
}

export async function getCourseCategories() {
  const payload = await requestAPI<LearningCategory[]>("/api/v3/courses/categories?locale=fr");
  return payload.data ?? [];
}

export function learningAssetURL(path?: string) {
  if (!path) return "";
  if (/^https?:\/\//i.test(path)) return path;
  return `/${path.replace(/^\/+/, "")}`;
}

async function requestAPI<T>(path: string): Promise<APIResponse<T>> {
  const response = await fetch(`${apiBaseURL}${path}`, {
    headers: { Accept: "application/json", "Accept-Language": "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(5_000),
  });
  const payload = (await response.json()) as APIResponse<T>;
  if (response.status === 404) throw new CourseNotFoundError(payload.error?.message ?? "Course not found");
  if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? `Course API returned ${response.status}`);
  return payload;
}
