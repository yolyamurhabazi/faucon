import { NextRequest, NextResponse } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const safeCourseIdentifier = /^[a-zA-Z0-9-]{1,128}$/;
const safeLegacyIdentifier = /^-?[1-9][0-9]*$/;

interface LegacyLearningEnvelope {
  success: boolean;
  data?: {
    course_public_id: string;
    course_slug: string;
    item_public_id: string;
    item_type: LegacyLearningItemType;
  };
}

export type LegacyLearningItemType = "file" | "text_lesson" | "session" | "quiz" | "assignment";

export async function redirectLegacyLearningItem(request: NextRequest, input: {
  courseIdentifier: string;
  legacyItemID: string;
  expectedType: LegacyLearningItemType;
}) {
  const { courseIdentifier, legacyItemID, expectedType } = input;
  if (!safeCourseIdentifier.test(courseIdentifier) || !safeLegacyIdentifier.test(legacyItemID)) return notFound();

  const headers = new Headers({ Accept: "application/json" });
  const cookie = request.headers.get("cookie");
  if (cookie) headers.set("Cookie", cookie);
  let upstream: Response;
  try {
    upstream = await fetch(`${apiBaseURL}/api/v3/learning/${encodeURIComponent(courseIdentifier)}/legacy-items/${encodeURIComponent(legacyItemID)}`, {
      headers,
      cache: "no-store",
      redirect: "manual",
      signal: AbortSignal.timeout(10_000),
    });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Learning service is temporarily unavailable." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }

  if (upstream.status === 401 || upstream.status === 403) {
    const redirectPath = `/course/${encodeURIComponent(courseIdentifier)}/learning`;
    const entry = new URL(upstream.status === 403 ? "/verification" : "/login", request.url);
    entry.searchParams.set("redirect", redirectPath);
    return NextResponse.redirect(entry, { status: 307, headers: { "Cache-Control": "private, no-store" } });
  }
  if (!upstream.ok) return notFound();

  const payload = await upstream.json() as LegacyLearningEnvelope;
  const reference = payload.data;
  if (!payload.success || !reference || reference.item_type !== expectedType || !safeCourseIdentifier.test(reference.course_slug)) return notFound();
  const destination = new URL(`/course/${encodeURIComponent(reference.course_slug)}/learning`, request.url);
  destination.searchParams.set("item", reference.item_public_id);
  return NextResponse.redirect(destination, { status: 307, headers: { "Cache-Control": "private, no-store" } });
}

export function normalizeLegacyLearningType(value: string | null): LegacyLearningItemType | null {
  if (!value) return null;
  const normalized = value.trim().replaceAll("\\", "/").split("/").pop()?.toLowerCase() ?? "";
  const aliases: Record<string, LegacyLearningItemType> = {
    file: "file",
    textlesson: "text_lesson",
    text_lesson: "text_lesson",
    session: "session",
    livesession: "session",
    quiz: "quiz",
    assignment: "assignment",
    webinarassignment: "assignment",
  };
  return aliases[normalized] ?? null;
}

function notFound() {
  return Response.json({ success: false, error: { code: "legacy_learning_item_not_found", message: "Learning item not found." } }, { status: 404, headers: { "Cache-Control": "private, no-store", "X-Content-Type-Options": "nosniff" } });
}
