import type { NextRequest } from "next/server";
import { redirectLegacyLearningItem } from "@/lib/legacy-learning-route";

export async function GET(request: NextRequest, context: { params: Promise<{ slug: string; file_id: string }> }) {
  const { slug, file_id: fileID } = await context.params;
  return redirectLegacyLearningItem(request, { courseIdentifier: slug, legacyItemID: fileID, expectedType: "file" });
}
