import type { NextRequest } from "next/server";

import { proxyInstructorApplication } from "@/lib/instructor-application-proxy";

export const dynamic = "force-dynamic";
export async function POST(request: NextRequest) { return proxyInstructorApplication(request, "/submit"); }
