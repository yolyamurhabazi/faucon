import type { NextRequest } from "next/server";

import { proxyMeetingSettings } from "@/lib/meeting-settings-proxy";

export const dynamic = "force-dynamic";
export async function GET(request: NextRequest) { return proxyMeetingSettings(request); }
export async function PATCH(request: NextRequest) { return proxyMeetingSettings(request); }
