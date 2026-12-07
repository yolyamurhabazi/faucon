import "server-only";

import { cookies, headers } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8081").replace(/\/$/, "");

export interface AdminStoreSettings {
  storefront_enabled: boolean;
  virtual_commission_basis_points: number;
  physical_commission_basis_points: number;
  tax_basis_points: number;
  allow_virtual_products: boolean;
  allow_physical_products: boolean;
  shipping_tracking_url?: string;
  show_address_in_cart: boolean;
  address_is_optional: boolean;
  reviews_enabled: boolean;
  version: number;
  updated_by?: string;
  updated_at: string;
}

export interface AdminStoreFeaturedProduct {
  public_id: string;
  display_order: number;
  slug: string;
  title?: string;
  status: string;
  currency: string;
  price_minor: number;
}

export interface AdminStoreFeaturedOption {
  public_id: string;
  slug: string;
  title?: string;
  status: string;
  currency: string;
  price_minor: number;
  featured: boolean;
}

export interface StoreSettingsAdministrationPage {
  settings: AdminStoreSettings;
  featured: AdminStoreFeaturedProduct[];
  options: AdminStoreFeaturedOption[];
}

interface Envelope<T> {
  success?: boolean;
  data?: T;
  error?: { message?: string };
}

export class StoreSettingsAdministrationError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

export async function getStoreSettingsAdministration(): Promise<StoreSettingsAdministrationPage> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const commonHeaders = { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" };
  const [settingsResponse, featuredResponse] = await Promise.all([
    fetch(`${apiBaseURL}/api/v3/admin/store-settings`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
    fetch(`${apiBaseURL}/api/v3/admin/store-settings/featured-products`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
  ]);
  const payload = await settingsResponse.json() as Envelope<{ settings: AdminStoreSettings; featured_products: AdminStoreFeaturedProduct[] }>;
  if (!settingsResponse.ok || !payload.success || !payload.data) {
    throw new StoreSettingsAdministrationError(settingsResponse.status, payload.error?.message ?? "Les réglages de la boutique sont indisponibles.");
  }
  // La mise en avant a sa propre permission : un administrateur qui ne l'a pas
  // garde les réglages, sans l'étagère.
  let featured = payload.data.featured_products ?? [];
  let options: AdminStoreFeaturedOption[] = [];
  if (featuredResponse.ok) {
    const featuredPayload = await featuredResponse.json() as Envelope<{ featured_products: AdminStoreFeaturedProduct[]; product_options: AdminStoreFeaturedOption[] }>;
    if (featuredPayload.success && featuredPayload.data) {
      featured = featuredPayload.data.featured_products;
      options = featuredPayload.data.product_options;
    }
  }
  return { settings: payload.data.settings, featured, options };
}
