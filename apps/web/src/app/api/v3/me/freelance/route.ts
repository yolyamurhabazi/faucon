import type { NextRequest } from "next/server";

import { proxyFreelance } from "@/lib/freelance-proxy";

export async function GET(request: NextRequest) {
  const query = new URLSearchParams();
  for (const name of ["page", "per_page"]) { const value = request.nextUrl.searchParams.get(name)?.trim(); if (value) query.set(name, value.slice(0, 4)); }
  return proxyFreelance(request, `/api/v3/me/freelance${query.size ? `?${query}` : ""}`, "GET");
}
