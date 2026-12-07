import { invalidRegionResponse, legacyRegionResponse, regionIdentifierPattern } from "@/lib/region-compatibility";

export const dynamic = "force-dynamic";
interface Context { params: Promise<{ cityId: string }> }

export async function GET(_request: Request, context: Context) {
  const { cityId } = await context.params;
  if (!regionIdentifierPattern.test(cityId)) return invalidRegionResponse();
  return legacyRegionResponse(`/api/v3/regions/cities/${encodeURIComponent(cityId)}/districts`, "districts");
}
