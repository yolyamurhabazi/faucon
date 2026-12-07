import { NextResponse } from "next/server";

export function GET() {
  return NextResponse.json(
    {
      success: true,
      data: {
        service: "lms-web",
        status: "live",
      },
    },
    {
      headers: {
        "Cache-Control": "no-store",
      },
    },
  );
}
