import { invalidRegionResponse, legacyRegionResponse, regionIdentifierPattern } from "@/lib/region-compatibility";

export const dynamic = "force-dynamic";
interface Context { params: Promise<{ provinceId: string }> }

export async function GET(_request: Request, context: Context) {
  const { provinceId } = await context.params;
  if (!regionIdentifierPattern.test(provinceId)) return invalidRegionResponse();
  return legacyRegionResponse(`/api/v3/regions/provinces/${encodeURIComponent(provinceId)}/cities`, "cities");
}
