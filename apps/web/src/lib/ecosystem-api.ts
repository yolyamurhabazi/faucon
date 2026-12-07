import "server-only";

export interface EcosystemPerson {
  public_id: string;
  display_name: string;
  avatar?: string;
  portfolio_slug?: string;
  professional_title?: string;
}

export interface EcosystemMember {
  person: EcosystemPerson;
  role: string;
  title?: string;
}

export interface EcosystemSkill {
  public_id: string;
  slug: string;
  title: string;
  importance: "required" | "preferred" | "related";
  target_level: number;
  weight: number;
}

export interface EcosystemProject {
  public_id: string;
  slug: string;
  url: string;
  title: string;
  summary?: string;
  description?: string;
  cover?: string;
  demo_url?: string;
  repository_url?: string;
  origin: "startup" | "freelance" | "personal";
  visibility: "public" | "connections" | "members" | "private";
  looking_for_collaborators: boolean;
  owner: EcosystemPerson;
  startup?: { public_id: string; slug: string; name: string };
  skills: EcosystemSkill[];
  media: Array<{ public_id: string; type: "image" | "video" | "document" | "link"; url: string; title?: string; order: number }>;
  members: EcosystemMember[];
  metrics: { reactions: number; comments: number; members: number };
  created_at: string;
  updated_at: string;
}

export interface EcosystemStartup {
  public_id: string;
  slug: string;
  url: string;
  name: string;
  tagline?: string;
  pitch?: string;
  sector?: string;
  stage: "idea" | "prototype" | "mvp" | "early" | "growth" | "scale";
  country?: string;
  website?: string;
  logo?: string;
  cover?: string;
  pitch_deck?: string;
  pitch_visibility: "public" | "members" | "private";
  traction: Record<string, unknown>;
  owner: EcosystemPerson;
  members: EcosystemMember[];
  milestones: Array<{ public_id: string; title: string; description?: string; target_date?: string; completed_at?: string; status: string }>;
  projects: Array<{ public_id: string; slug: string; title: string; summary?: string; cover?: string }>;
  jobs: Array<{ public_id: string; slug: string; title: string; summary?: string; work_arrangement: "on_site" | "remote" | "hybrid" }>;
  metrics: { members: number; projects: number; open_jobs: number; open_missions: number; opportunities: number };
  created_at: string;
  updated_at: string;
}

export interface EcosystemPagination { current_page: number; last_page: number; per_page: number; total: number; }
export type EcosystemSearchParameters = Record<string, string | string[] | undefined>;
interface APIResponse<T> { success: boolean; data?: T; error?: { message?: string }; meta?: { pagination?: EcosystemPagination }; }
export class EcosystemNotFoundError extends Error {}

const apiBaseURL = process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081";
const projectFilters = ["search", "skill", "origin", "collaborators", "sort", "page", "per_page"] as const;
const startupFilters = ["search", "sector", "stage", "country", "sort", "page", "per_page"] as const;

function normalizedParameters(source: EcosystemSearchParameters, allowed: readonly string[]) {
  const parameters = new URLSearchParams();
  for (const key of allowed) {
    const raw = source[key];
    const value = Array.isArray(raw) ? raw[0] : raw;
    if (typeof value === "string" && value.trim()) parameters.set(key, value.trim().slice(0, 255));
  }
  parameters.set("locale", "fr");
  parameters.set("per_page", parameters.get("per_page") ?? "12");
  return parameters;
}

export async function getProjects(source: EcosystemSearchParameters) {
  const parameters = normalizedParameters(source, projectFilters);
  const payload = await requestAPI<EcosystemProject[]>(`/api/v3/projects?${parameters.toString()}`);
  if (!payload.meta?.pagination) throw new Error("Projects API omitted pagination metadata");
  return { items: payload.data ?? [], pagination: payload.meta.pagination, parameters };
}

export async function getProject(identifier: string) {
  const payload = await requestAPI<EcosystemProject>(`/api/v3/projects/${encodeURIComponent(identifier)}?locale=fr`);
  if (!payload.data) throw new EcosystemNotFoundError("Project not found");
  return payload.data;
}

export async function getStartups(source: EcosystemSearchParameters) {
  const parameters = normalizedParameters(source, startupFilters);
  const payload = await requestAPI<EcosystemStartup[]>(`/api/v3/startups?${parameters.toString()}`);
  if (!payload.meta?.pagination) throw new Error("Startups API omitted pagination metadata");
  return { items: payload.data ?? [], pagination: payload.meta.pagination, parameters };
}

export async function getStartup(identifier: string) {
  const payload = await requestAPI<EcosystemStartup>(`/api/v3/startups/${encodeURIComponent(identifier)}?locale=fr`);
  if (!payload.data) throw new EcosystemNotFoundError("Startup not found");
  return payload.data;
}

export function ecosystemAssetURL(path?: string) {
  if (!path) return "";
  if (/^https?:\/\//i.test(path)) return path;
  return `/${path.replace(/^\/+/, "")}`;
}

export function safeExternalURL(value?: string) {
  if (!value) return "";
  try {
    const url = new URL(value);
    return url.protocol === "http:" || url.protocol === "https:" ? url.toString() : "";
  } catch { return ""; }
}

async function requestAPI<T>(path: string): Promise<APIResponse<T>> {
  const response = await fetch(`${apiBaseURL}${path}`, { headers: { Accept: "application/json", "Accept-Language": "fr" }, cache: "no-store", signal: AbortSignal.timeout(5_000) });
  const payload = await response.json() as APIResponse<T>;
  if (response.status === 404) throw new EcosystemNotFoundError(payload.error?.message ?? "Resource not found");
  if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? `Ecosystem API returned ${response.status}`);
  return payload;
}
