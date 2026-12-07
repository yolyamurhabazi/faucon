import type { NextRequest } from "next/server";

import { freelanceRouteError, proxyFreelance } from "@/lib/freelance-proxy";

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;
type Context = { params: Promise<{ path: string[] }> };

export async function POST(request: NextRequest, context: Context) {
  const { path } = await context.params;
  if (path.length === 1 && (path[0] === "missions" || path[0] === "services")) return proxyFreelance(request, `/api/v3/me/freelance/${path[0]}`, "POST");
  if (path.length === 3 && path[0] === "missions" && uuid.test(path[1]) && path[2] === "proposals") return proxyFreelance(request, `/api/v3/me/freelance/missions/${path[1]}/proposals`, "POST");
  if (path.length === 3 && path[0] === "proposals" && uuid.test(path[1]) && path[2] === "accept") return proxyFreelance(request, `/api/v3/me/freelance/proposals/${path[1]}/accept`, "POST", 1024);
  if (path.length === 3 && path[0] === "contracts" && uuid.test(path[1]) && path[2] === "accept") return proxyFreelance(request, `/api/v3/me/freelance/contracts/${path[1]}/accept`, "POST", 1024);
  if (path.length === 3 && path[0] === "contracts" && uuid.test(path[1]) && path[2] === "milestones") return proxyFreelance(request, `/api/v3/me/freelance/contracts/${path[1]}/milestones`, "POST");
  if (path.length === 5 && path[0] === "contracts" && uuid.test(path[1]) && path[2] === "milestones" && uuid.test(path[3]) && (path[4] === "submit" || path[4] === "review")) return proxyFreelance(request, `/api/v3/me/freelance/contracts/${path[1]}/milestones/${path[3]}/${path[4]}`, "POST");
  return freelanceRouteError();
}
