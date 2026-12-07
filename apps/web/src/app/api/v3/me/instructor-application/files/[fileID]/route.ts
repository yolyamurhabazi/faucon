import type { NextRequest } from "next/server";

import { proxyInstructorApplication } from "@/lib/instructor-application-proxy";

export const dynamic = "force-dynamic";
export async function DELETE(request: NextRequest, context: { params: Promise<{ fileID: string }> }) {
  const { fileID } = await context.params;
  return proxyInstructorApplication(request, `/files/${encodeURIComponent(fileID)}`);
}
