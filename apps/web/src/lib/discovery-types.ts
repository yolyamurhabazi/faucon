export type GlobalSearchType = "courses" | "bundles" | "blog" | "forums" | "events" | "research" | "jobs" | "profiles" | "instructors" | "organizations" | "projects" | "startups" | "products";

export interface GlobalSearchResult {
  public_id: string;
  type: GlobalSearchType;
  title: string;
  summary?: string;
  canonical_url: string;
  image?: string;
  meta?: string;
  updated_at: string;
  score: number;
}

export interface GlobalSearchGroup {
  type: GlobalSearchType;
  count: number;
  items: GlobalSearchResult[];
}

export interface GlobalSearchPage {
  query: string;
  total: number;
  groups: GlobalSearchGroup[];
}

export interface GlobalSearchEnvelope {
  success: boolean;
  data?: GlobalSearchPage;
  error?: { code?: string; message?: string };
}
