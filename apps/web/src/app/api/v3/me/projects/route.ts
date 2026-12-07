import type { NextRequest } from "next/server";

import { proxyProjectWorkspace } from "@/lib/project-workspace-proxy";

export async function GET(request: NextRequest) { return proxyProjectWorkspace(request, "GET"); }
export async function POST(request: NextRequest) { return proxyProjectWorkspace(request, "POST"); }
