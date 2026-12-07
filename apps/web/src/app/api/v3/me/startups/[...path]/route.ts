import type { NextRequest } from "next/server";
import { proxyStartupWorkspace } from "@/lib/startup-workspace-proxy";
export async function POST(request: NextRequest, { params }: { params: Promise<{ path: string[] }> }) { return proxyStartupWorkspace(request, (await params).path.join("/")); }
