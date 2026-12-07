import { invalidRegionResponse, legacyRegionResponse, regionIdentifierPattern } from "@/lib/region-compatibility";

export const dynamic = "force-dynamic";
interface Context { params: Promise<{ countryId: string }> }

export async function GET(_request: Request, context: Context) {
  const { countryId } = await context.params;
  if (!regionIdentifierPattern.test(countryId)) return invalidRegionResponse();
  return legacyRegionResponse(`/api/v3/regions/countries/${encodeURIComponent(countryId)}/provinces`, "provinces");
}
