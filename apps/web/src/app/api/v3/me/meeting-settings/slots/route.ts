import type { NextRequest } from "next/server";

import { proxyMeetingSettings } from "@/lib/meeting-settings-proxy";

export const dynamic = "force-dynamic";
export async function POST(request: NextRequest) { return proxyMeetingSettings(request, "/slots"); }
