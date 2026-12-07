import QRCode from "qrcode";

import {
  getProfessionalProfile,
  ProfessionalProfileNotFoundError,
} from "@/lib/professional-api";

interface RouteContext {
  params: Promise<{ publicId: string }>;
}

const publicIDPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;
const publicWebURL = (process.env.LMS_PUBLIC_WEB_URL ?? "http://localhost:3000").replace(/\/$/, "");

export async function GET(_request: Request, context: RouteContext) {
  const { publicId } = await context.params;
  if (!publicIDPattern.test(publicId)) {
    return new Response("Portfolio introuvable", {
      status: 404,
      headers: { "Cache-Control": "public, max-age=60" },
    });
  }

  try {
    const profile = await getProfessionalProfile(publicId);
    const permanentURL = `${publicWebURL}/qr/${encodeURIComponent(profile.public_id)}`;
    const svg = await QRCode.toString(permanentURL, {
      type: "svg",
      errorCorrectionLevel: "M",
      margin: 1,
      width: 280,
      color: { dark: "#0f172a", light: "#ffffff" },
    });

    return new Response(svg, {
      status: 200,
      headers: {
        "Cache-Control": "public, max-age=300, stale-while-revalidate=86400",
        "Content-Type": "image/svg+xml; charset=utf-8",
        "Content-Security-Policy": "default-src 'none'; style-src 'unsafe-inline'; sandbox",
        "X-Content-Type-Options": "nosniff",
      },
    });
  } catch (error) {
    if (error instanceof ProfessionalProfileNotFoundError) {
      return new Response("Portfolio introuvable", {
        status: 404,
        headers: { "Cache-Control": "public, max-age=60" },
      });
    }
    return new Response("Service temporairement indisponible", {
      status: 503,
      headers: { "Cache-Control": "no-store", "Retry-After": "5" },
    });
  }
}
