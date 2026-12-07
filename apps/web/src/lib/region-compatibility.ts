import "server-only";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
export const regionIdentifierPattern = /^(?:[1-9][0-9]{0,18}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/i;

interface RegionV3 {
  public_id: string;
  legacy_id?: number;
  type: "country" | "province" | "city" | "district";
  title: string;
  country_id?: string;
  country_legacy_id?: number;
  province_id?: string;
  province_legacy_id?: number;
  city_id?: string;
  city_legacy_id?: number;
  geo_center?: string;
  created_at: string;
}

interface Envelope {
  success: boolean;
  data?: RegionV3[];
  error?: { message?: string };
}

function toUnixSeconds(value: string): number {
  const milliseconds = Date.parse(value);
  return Number.isFinite(milliseconds) ? Math.floor(milliseconds / 1_000) : 0;
}

function legacyRegion(region: RegionV3) {
  return {
    id: region.legacy_id ?? region.public_id,
    public_id: region.public_id,
    country_id: region.country_legacy_id ?? region.country_id ?? null,
    province_id: region.province_legacy_id ?? region.province_id ?? null,
    city_id: region.city_legacy_id ?? region.city_id ?? null,
    type: region.type,
    title: region.title,
    geo_center: region.geo_center ?? null,
    created_at: toUnixSeconds(region.created_at),
  };
}

export async function legacyRegionResponse(path: string, collection: "countries" | "provinces" | "cities" | "districts") {
  try {
    const upstream = await fetch(`${apiBaseURL}${path}`, {
      headers: { Accept: "application/json" },
      cache: "no-store",
      signal: AbortSignal.timeout(10_000),
    });
    const payload = (await upstream.json()) as Envelope;
    if (!upstream.ok || !payload.success) {
      return Response.json(
        { code: upstream.status, message: payload.error?.message ?? "Geographic data is unavailable." },
        { status: upstream.status, headers: { "Cache-Control": "no-store" } },
      );
    }
    return Response.json(
      { code: 200, [collection]: (payload.data ?? []).map(legacyRegion) },
      { headers: { "Cache-Control": "public, max-age=300, stale-while-revalidate=600" } },
    );
  } catch {
    return Response.json(
      { code: 503, message: "Le service géographique est temporairement indisponible." },
      { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } },
    );
  }
}

export function invalidRegionResponse() {
  return Response.json({ code: 404, message: "Geographic parent not found." }, { status: 404, headers: { "Cache-Control": "public, max-age=60" } });
}
