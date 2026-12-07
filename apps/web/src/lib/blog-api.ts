import "server-only";

export interface BlogAuthor {
  public_id: string;
  username?: string;
  display_name: string;
  avatar?: string;
  headline?: string;
}

export interface BlogCategory {
  public_id: string;
  slug: string;
  title: string;
  subtitle?: string;
  cover?: string;
  thumbnail?: string;
  featured: boolean;
  posts: number;
}

export interface BlogPost {
  public_id: string;
  slug: string;
  title: string;
  subtitle?: string;
  description?: string;
  meta_description?: string;
  content?: string;
  image?: string;
  comments_enabled: boolean;
  author: BlogAuthor;
  category?: BlogCategory;
  metrics: { views: number; comments: number; reading_time_minutes: number };
  related: BlogPost[];
  created_at: string;
  updated_at: string;
  canonical_path: string;
}

export interface BlogPagination { current_page: number; last_page: number; per_page: number; total: number }
export type BlogSearchParameters = Record<string, string | string[] | undefined>;
interface APIResponse<T> { success: boolean; data?: T; error?: { code?: string; message?: string }; meta?: { pagination?: BlogPagination; api_version?: string } }

export class BlogPostNotFoundError extends Error {}

const apiBaseURL = process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081";
const acceptedFilters = ["search", "q", "category", "author", "sort", "page", "per_page"] as const;

export function normalizedBlogParameters(source: BlogSearchParameters) {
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

export async function getBlogCatalog(source: BlogSearchParameters) {
  const parameters = normalizedBlogParameters(source);
  const payload = await requestAPI<BlogPost[]>(`/api/v3/blog?${parameters.toString()}`);
  if (!payload.meta?.pagination) throw new Error("Blog API omitted pagination metadata");
  return { posts: payload.data ?? [], pagination: payload.meta.pagination };
}

export async function getBlogCategories() {
  const payload = await requestAPI<BlogCategory[]>("/api/v3/blog/categories?locale=fr");
  return payload.data ?? [];
}

export async function getBlogPost(identifier: string) {
  const payload = await requestAPI<BlogPost>(`/api/v3/blog/${encodeURIComponent(identifier)}?locale=fr`);
  if (!payload.data) throw new BlogPostNotFoundError("Blog post not found");
  return payload.data;
}

export function blogAssetURL(path?: string) {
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
  if (response.status === 404) throw new BlogPostNotFoundError(payload.error?.message ?? "Blog post not found");
  if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? `Blog API returned ${response.status}`);
  return payload;
}
