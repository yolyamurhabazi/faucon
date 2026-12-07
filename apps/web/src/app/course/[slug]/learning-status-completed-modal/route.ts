import { NextRequest, NextResponse } from "next/server";

export async function GET(request: NextRequest, context: { params: Promise<{ slug: string }> }) {
  const { slug } = await context.params;
  const destination = new URL(`/course/${encodeURIComponent(slug)}/learning`, request.url);
  return NextResponse.redirect(destination, { status: 308, headers: { "Cache-Control": "private, no-store" } });
}
