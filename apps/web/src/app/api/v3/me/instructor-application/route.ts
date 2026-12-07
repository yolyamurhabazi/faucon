import type { NextRequest } from "next/server";

import { proxyInstructorApplication } from "@/lib/instructor-application-proxy";

export const dynamic = "force-dynamic";
export async function GET(request: NextRequest) { return proxyInstructorApplication(request); }
export async function PUT(request: NextRequest) { return proxyInstructorApplication(request); }
