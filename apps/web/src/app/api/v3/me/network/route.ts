import type { NextRequest } from "next/server";

import { proxyRelationship } from "@/lib/relationship-proxy";

export async function GET(request: NextRequest) {
  return proxyRelationship(request, "/api/v3/me/network", "GET");
}
