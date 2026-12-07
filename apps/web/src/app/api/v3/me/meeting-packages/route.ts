import type { NextRequest } from "next/server";

import { proxyMeetingPackages } from "@/lib/meeting-packages-proxy";

export const dynamic = "force-dynamic";
export async function GET(request: NextRequest) { return proxyMeetingPackages(request); }
export async function POST(request: NextRequest) { return proxyMeetingPackages(request); }
