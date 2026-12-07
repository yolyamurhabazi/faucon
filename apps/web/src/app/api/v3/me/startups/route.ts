import type { NextRequest } from "next/server";
import { proxyStartupWorkspace } from "@/lib/startup-workspace-proxy";
export async function GET(request: NextRequest) { return proxyStartupWorkspace(request); }
export async function POST(request: NextRequest) { return proxyStartupWorkspace(request); }
