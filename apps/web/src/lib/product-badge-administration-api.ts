import { cookies, headers } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8080").replace(/\/$/, "");

export const productBadgeContentTypeLabels: Record<string, string> = {
  course: "Cours",
  bundle: "Pack de cours",
  product: "Produit",
  blog_article: "Article de blog",
  upcoming_course: "Cours à venir",
  event: "Événement",
};

export interface ProductBadgeContent {
  public_id: string;
  type: string;
  target_public_id: string;
  title: string;
  created_at: string;
}

export interface AdminProductBadge {
  public_id: string;
  title: string;
  icon: string;
  color: string;
  background: string;
  enabled: boolean;
  active: boolean;
  starts_at?: string;
  ends_at?: string;
  version: number;
  content_count: number;
  translation_locale: string;
  created_at: string;
  updated_at: string;
  contents?: ProductBadgeContent[];
}

export interface ProductBadgeOption {
  public_id: string;
  title: string;
  status: string;
}

export interface ProductBadgeAdministrationPage {
  badges: AdminProductBadge[];
  contentTypes: string[];
  pagination: { current_page: number; last_page: number; per_page: number; total: number };
}

interface Envelope<T> {
  success?: boolean;
  data?: T;
  meta?: { pagination?: ProductBadgeAdministrationPage["pagination"]; content_types?: string[] };
  error?: { message?: string };
}

export class ProductBadgeAdministrationError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

export async function getProductBadgeAdministration(search: string, enabled: string, page: number): Promise<ProductBadgeAdministrationPage> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const query = new URLSearchParams({ search, enabled, page: String(page), per_page: "12", locale: "fr" });
  const response = await fetch(`${apiBaseURL}/api/v3/admin/product-badges?${query}`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as Envelope<AdminProductBadge[]>;
  if (!response.ok || !payload.success || !payload.data || !payload.meta?.pagination || !payload.meta.content_types) {
    throw new ProductBadgeAdministrationError(response.status, payload.error?.message ?? "L’administration des badges produits est indisponible.");
  }
  return { badges: payload.data, contentTypes: payload.meta.content_types, pagination: payload.meta.pagination };
}
