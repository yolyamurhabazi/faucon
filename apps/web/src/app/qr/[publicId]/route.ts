import {
  getProfessionalProfile,
  ProfessionalProfileNotFoundError,
} from "@/lib/professional-api";

interface RouteContext {
  params: Promise<{ publicId: string }>;
}

const publicIDPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;

export async function GET(request: Request, context: RouteContext) {
  const { publicId } = await context.params;
  if (!publicIDPattern.test(publicId)) {
    return new Response("Portfolio introuvable", {
      status: 404,
      headers: { "Cache-Control": "public, max-age=60" },
    });
  }

  try {
    const profile = await getProfessionalProfile(publicId);
    const destination = new URL(`/portfolio/${encodeURIComponent(profile.slug)}`, request.url);
    destination.searchParams.set("source", "qr");
    return new Response(null, {
      status: 307,
      headers: {
        "Cache-Control": "public, max-age=300, stale-while-revalidate=3600",
        Location: destination.toString(),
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
