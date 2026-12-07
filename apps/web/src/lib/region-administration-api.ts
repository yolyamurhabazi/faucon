import "server-only";

import { cookies, headers } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8081").replace(/\/$/, "");

export type RegionKind = "countries" | "provinces" | "cities" | "districts";
export type RegionType = "country" | "province" | "city" | "district";

export interface AdminRegion {
  public_id: string;
  legacy_id?: number;
  type: RegionType;
  title: string;
  country_id?: string;
  country_title?: string;
  province_id?: string;
  province_title?: string;
  city_id?: string;
  city_title?: string;
  latitude?: number;
  longitude?: number;
  version: number;
  child_count: number;
  created_at: string;
  updated_at: string;
}

export interface RegionAdministrationPage {
  regions: AdminRegion[];
  pagination: { current_page: number; last_page: number; per_page: number; total: number };
}

interface Envelope {
  success?: boolean;
  data?: AdminRegion[];
  meta?: { pagination?: RegionAdministrationPage["pagination"] };
  error?: { message?: string };
}

export class RegionAdministrationError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

export async function getRegionAdministration(kind: RegionKind, search: string, page: number): Promise<RegionAdministrationPage> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const query = new URLSearchParams({ search, page: String(page), per_page: "12" });
  const response = await fetch(`${apiBaseURL}/api/v3/admin/regions/${kind}?${query}`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as Envelope;
  if (!response.ok || !payload.success || !payload.data || !payload.meta?.pagination) {
    throw new RegionAdministrationError(response.status, payload.error?.message ?? "L’administration géographique est indisponible.");
  }
  return { regions: payload.data, pagination: payload.meta.pagination };
}
