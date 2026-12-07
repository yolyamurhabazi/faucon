import { legacyRegionResponse } from "@/lib/region-compatibility";

export const dynamic = "force-dynamic";

export async function GET() {
  return legacyRegionResponse("/api/v3/regions/countries", "countries");
}
