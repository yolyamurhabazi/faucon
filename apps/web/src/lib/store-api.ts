import "server-only";

export interface StoreCategory {
  public_id: string;
  slug: string;
  title: string;
  subtitle?: string;
  icon?: string;
  product_count: number;
}

export interface StoreMedia {
  public_id: string;
  type: "thumbnail" | "image" | "video";
  path: string;
  display_order: number;
}

export interface StoreProduct {
  public_id: string;
  slug: string;
  type: "virtual" | "physical";
  title: string;
  summary?: string;
  description?: string;
  seo_description?: string;
  thumbnail?: string;
  currency: string;
  price_minor: number;
  reward_points?: number;
  unlimited_inventory: boolean;
  available_quantity?: number;
  in_stock: boolean;
  delivery_fee_minor?: number;
  delivery_estimated_days?: number;
  rating: number;
  review_count: number;
  sales_count: number;
  file_count?: number;
  seller: { public_id: string; display_name: string; username?: string };
  category?: StoreCategory;
  media?: StoreMedia[];
  created_at: string;
  updated_at: string;
  canonical_path: string;
}

export interface StorePagination { current_page: number; last_page: number; per_page: number; total: number }
export type StoreSearchParameters = Record<string, string | string[] | undefined>;
interface APIResponse<T> { success: boolean; data?: T; error?: { code?: string; message?: string }; meta?: { pagination?: StorePagination; api_version?: string } }

export class ProductNotFoundError extends Error {}

const apiBaseURL = process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081";
const acceptedFilters = ["search", "q", "category", "type", "pricing", "availability", "sort", "page", "per_page"] as const;

export function normalizedStoreParameters(source: StoreSearchParameters) {
  const parameters = new URLSearchParams();
  for (const key of acceptedFilters) {
    const raw = source[key]; const value = Array.isArray(raw) ? raw[0] : raw;
    if (typeof value === "string" && value.trim() !== "") parameters.set(key, value.trim().slice(0, 200));
  }
  parameters.set("locale", "fr"); parameters.set("per_page", parameters.get("per_page") ?? "12");
  return parameters;
}

export async function getProductCatalog(source: StoreSearchParameters) {
  const parameters = normalizedStoreParameters(source);
  const payload = await requestAPI<StoreProduct[]>(`/api/v3/products?${parameters.toString()}`);
  if (!payload.meta?.pagination) throw new Error("Product API omitted pagination metadata");
  return { products: payload.data ?? [], pagination: payload.meta.pagination };
}
export async function getProduct(identifier: string) {
  const payload = await requestAPI<StoreProduct>(`/api/v3/products/${encodeURIComponent(identifier)}?locale=fr`);
  if (!payload.data) throw new ProductNotFoundError("Product not found");
  return payload.data;
}
export async function getProductCategories() { const payload = await requestAPI<StoreCategory[]>("/api/v3/products/categories?locale=fr"); return payload.data ?? []; }
export function storeAssetURL(path?: string) { if (!path) return ""; if (/^https:\/\//i.test(path)) return path; return `/${path.replace(/^\/+/, "")}`; }
export function formatStorePrice(product: Pick<StoreProduct, "price_minor" | "currency">) { return product.price_minor === 0 ? "Gratuit" : new Intl.NumberFormat("fr-FR", { style: "currency", currency: product.currency }).format(product.price_minor / 100); }

async function requestAPI<T>(path: string): Promise<APIResponse<T>> {
  const response = await fetch(`${apiBaseURL}${path}`, { headers: { Accept: "application/json", "Accept-Language": "fr" }, cache: "no-store", signal: AbortSignal.timeout(5_000) });
  const payload = (await response.json()) as APIResponse<T>;
  if (response.status === 404) throw new ProductNotFoundError(payload.error?.message ?? "Product not found");
  if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? `Product API returned ${response.status}`);
  return payload;
}
