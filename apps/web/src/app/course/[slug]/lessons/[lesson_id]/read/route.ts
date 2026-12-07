import type { NextRequest } from "next/server";
import { redirectLegacyLearningItem } from "@/lib/legacy-learning-route";

export async function GET(request: NextRequest, context: { params: Promise<{ slug: string; lesson_id: string }> }) {
  const { slug, lesson_id: lessonID } = await context.params;
  return redirectLegacyLearningItem(request, { courseIdentifier: slug, legacyItemID: lessonID, expectedType: "text_lesson" });
}
