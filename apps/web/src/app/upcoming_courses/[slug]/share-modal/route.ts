import { NextRequest, NextResponse } from "next/server";

export async function GET(request: NextRequest, context: { params: Promise<{ slug: string }> }) {
  const { slug } = await context.params;
  return NextResponse.redirect(new URL(`/upcoming_courses/${encodeURIComponent(slug)}`, request.url), { status: 308 });
}
