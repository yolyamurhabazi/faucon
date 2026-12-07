import "server-only";

export interface RegionOption {
  id: string;
  public_id: string;
  title: string;
}

interface RegionV3 {
  public_id: string;
  legacy_id?: number;
  title: string;
}

interface Envelope {
  success: boolean;
  data?: RegionV3[];
  error?: { message?: string };
}

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function getRegionCountries(): Promise<RegionOption[]> {
  const response = await fetch(`${apiBaseURL}/api/v3/regions/countries`, {
    headers: { Accept: "application/json", "Accept-Language": "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(5_000),
  });
  const payload = (await response.json()) as Envelope;
  if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? "Le service géographique est indisponible.");
  return (payload.data ?? []).map((region) => ({
    id: String(region.legacy_id ?? region.public_id),
    public_id: region.public_id,
    title: region.title,
  }));
}
