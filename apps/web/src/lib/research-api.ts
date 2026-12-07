import "server-only";

import { cookies } from "next/headers";

export interface ResearchSubject {
  public_id: string;
  slug: string;
  title: string;
  description?: string;
  records_count?: number;
  is_primary?: boolean;
}

export interface ResearchAffiliation {
  name: string;
  department?: string;
  country?: string;
  ror_id?: string;
}

export interface ResearchContributor {
  public_id: string;
  display_name: string;
  role: string;
  orcid?: string;
  orcid_verified: boolean;
  is_corresponding: boolean;
  affiliations: ResearchAffiliation[];
}

export interface ResearchIdentifier {
  scheme: string;
  value: string;
  verified: boolean;
  resolver_url?: string;
}

export interface ResearchMetrics {
  views: number;
  downloads: number;
  comments: number;
  reactions: number;
  bookmarks: number;
  references: number;
}

export interface ResearchComment {
  public_id: string;
  body: string;
  gif_url?: string;
  created_at: string;
  author: { public_id: string; display_name: string };
  reactions: number;
  viewer_reaction?: string;
  owner: boolean;
  replies: ResearchComment[];
}

export interface ResearchFile {
  public_id: string;
  role: string;
  name: string;
  mime_type: string;
  size_bytes: number;
  access_level: string;
  embargo_until?: string;
}

export interface ResearchReference {
  position: number;
  doi?: string;
  title?: string;
  raw_citation: string;
  authors?: unknown[];
  publication_year?: number;
  url?: string;
}

export interface ResearchRecord {
  public_id: string;
  slug: string;
  url: string;
  type: string;
  title: string;
  abstract?: string;
  description?: string;
  methodology?: string;
  results?: string;
  limitations?: string;
  context?: string;
  language: string;
  status: string;
  publication_claim: string;
  access_level: string;
  license: { code?: string; url?: string };
  publication_date?: string;
  published_at?: string;
  subjects: ResearchSubject[];
  keywords: string[];
  contributors: ResearchContributor[];
  identifiers: ResearchIdentifier[];
  metrics: ResearchMetrics;
  journal?: { title?: string; volume?: string; issue?: string; pages?: string };
  publisher?: string;
  institution?: string;
  degree?: string;
  conference_name?: string;
  country?: string;
  external_url?: string;
  files?: ResearchFile[];
  references?: ResearchReference[];
  comments?: ResearchComment[];
  viewer: {
    authenticated: boolean;
    reaction?: string;
    bookmarked: boolean;
    owner: boolean;
  };
}

export interface ResearchPagination {
  current_page: number;
  per_page: number;
  total: number;
  last_page: number;
}

export interface ResearchAuthorCatalog {
  contributor: ResearchContributor;
  records: ResearchRecord[];
  pagination: ResearchPagination;
}

export type ResearchSearchParameters = Record<
  string,
  string | string[] | undefined
>;

interface APIResponse<T> {
  success: boolean;
  data?: T;
  error?: { code?: string; message?: string };
  meta?: { pagination?: ResearchPagination; api_version?: string; authenticated?: boolean };
}

export class ResearchNotFoundError extends Error {}

const apiBaseURL = process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081";

const acceptedFilters = [
  "search",
  "q",
  "type",
  "subject",
  "author",
  "institution",
  "language",
  "country",
  "year_from",
  "year_to",
  "availability",
  "license_code",
  "publication_claim",
  "sort",
  "page",
  "per_page",
] as const;

export function normalizedResearchParameters(
  source: ResearchSearchParameters,
): URLSearchParams {
  const parameters = new URLSearchParams();
  for (const key of acceptedFilters) {
    const rawValue = source[key];
    const value = Array.isArray(rawValue) ? rawValue[0] : rawValue;
    if (typeof value === "string" && value.trim() !== "") {
      parameters.set(key, value.trim().slice(0, 255));
    }
  }
  parameters.set("locale", "fr");
  parameters.set("per_page", parameters.get("per_page") ?? "12");
  return parameters;
}

export async function getResearchCatalog(
  source: ResearchSearchParameters,
): Promise<{ records: ResearchRecord[]; pagination: ResearchPagination }> {
  const parameters = normalizedResearchParameters(source);
  const payload = await requestAPI<ResearchRecord[]>(
    `/api/v3/research?${parameters.toString()}`,
  );
  if (!payload.meta?.pagination) {
    throw new Error("Research API omitted pagination metadata");
  }
  return { records: payload.data ?? [], pagination: payload.meta.pagination };
}

export async function getResearchSubjects(): Promise<ResearchSubject[]> {
  const payload = await requestAPI<ResearchSubject[]>(
    "/api/v3/research/subjects?locale=fr",
  );
  return payload.data ?? [];
}

export async function getResearchRecord(publicID: string): Promise<ResearchRecord> {
  const payload = await requestAPI<ResearchRecord>(
    `/api/v3/research/${encodeURIComponent(publicID)}?locale=fr`,
    true,
  );
  if (!payload.data) {
    throw new ResearchNotFoundError("Publication not found");
  }
  return payload.data;
}

export async function getResearchAuthorCatalog(
  publicID: string,
  source: ResearchSearchParameters = {},
): Promise<ResearchAuthorCatalog> {
  const parameters = normalizedResearchParameters(source);
  const payload = await requestAPI<{ contributor: ResearchContributor; items: ResearchRecord[] }>(
    `/api/v3/research/authors/${encodeURIComponent(publicID)}?${parameters.toString()}`,
  );
  if (!payload.data || !payload.meta?.pagination) {
    throw new ResearchNotFoundError("Research author not found");
  }
  return {
    contributor: payload.data.contributor,
    records: payload.data.items ?? [],
    pagination: payload.meta.pagination,
  };
}

async function requestAPI<T>(path: string, withSession = false): Promise<APIResponse<T>> {
  const cookie = withSession ? (await cookies()).toString() : "";
  const response = await fetch(`${apiBaseURL}${path}`, {
    headers: { Accept: "application/json", "Accept-Language": "fr", ...(cookie ? { Cookie: cookie } : {}) },
    cache: "no-store",
    signal: AbortSignal.timeout(5_000),
  });
  const payload = (await response.json()) as APIResponse<T>;
  if (response.status === 404) {
    throw new ResearchNotFoundError(payload.error?.message ?? "Publication not found");
  }
  if (!response.ok || !payload.success) {
    throw new Error(payload.error?.message ?? `Research API returned ${response.status}`);
  }
  return payload;
}
