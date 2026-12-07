import { NextResponse } from "next/server";

import { getMigrationDashboardSnapshot } from "@/lib/migration-dashboard";
import { getOperationalHealth, OperationsSessionError } from "@/lib/operations-api";

export const dynamic = "force-dynamic";

export async function GET() {
  try {
    await getOperationalHealth();
    return NextResponse.json(
      { success: true, data: getMigrationDashboardSnapshot() },
      { headers: { "Cache-Control": "no-store, max-age=0" } },
    );
  } catch (error) {
    if (error instanceof OperationsSessionError) {
      return NextResponse.json(
        { success: false, error: { message: error.message } },
        { status: error.status, headers: { "Cache-Control": "no-store, max-age=0" } },
      );
    }
    return NextResponse.json(
      { success: false, error: { message: "Le suivi de migration est momentanément indisponible." } },
      { status: 503, headers: { "Cache-Control": "no-store, max-age=0" } },
    );
  }
}
