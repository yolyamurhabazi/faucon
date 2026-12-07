import type { NextRequest } from "next/server";
import { normalizeLegacyLearningType, redirectLegacyLearningItem } from "@/lib/legacy-learning-route";

export async function GET(request: NextRequest, context: { params: Promise<{ slug: string }> }) {
  const { slug } = await context.params;
  const expectedType = normalizeLegacyLearningType(request.nextUrl.searchParams.get("item_type"));
  const legacyItemID = request.nextUrl.searchParams.get("item_id") ?? "";
  if (!expectedType) return Response.json({ success: false, error: { code: "legacy_learning_item_not_found", message: "Learning item not found." } }, { status: 404 });
  return redirectLegacyLearningItem(request, { courseIdentifier: slug, legacyItemID, expectedType });
}
