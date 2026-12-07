import { NextRequest, NextResponse } from "next/server";

export async function GET(request: NextRequest, context: { params: Promise<{ identifier: string }> }) {
  const { identifier } = await context.params;
  return NextResponse.redirect(new URL(`/events/${encodeURIComponent(identifier)}`, request.url), { status: 308 });
}
