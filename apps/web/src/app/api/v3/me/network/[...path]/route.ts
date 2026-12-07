import type { NextRequest } from "next/server";

import { proxyRelationship, relationshipProxyError } from "@/lib/relationship-proxy";

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;
type Context = { params: Promise<{ path: string[] }> };

function target(path: string[]) {
  if (path.length === 2 && ["connections", "follows", "blocks"].includes(path[0]) && uuid.test(path[1])) return `/api/v3/me/network/${path[0]}/${path[1]}`;
  if (path.length === 3 && path[0] === "connections" && uuid.test(path[1]) && path[2] === "respond") return `/api/v3/me/network/connections/${path[1]}/respond`;
  return "";
}

export async function POST(request: NextRequest, context: Context) {
  const path = target((await context.params).path);
  return path ? proxyRelationship(request, path, "POST") : relationshipProxyError();
}

export async function DELETE(request: NextRequest, context: Context) {
  const segments = (await context.params).path;
  const path = target(segments);
  if (!path || (segments[0] !== "connections" && segments[0] !== "blocks") || segments.length !== 2) return relationshipProxyError();
  return proxyRelationship(request, path, "DELETE");
}
