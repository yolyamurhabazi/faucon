const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const publicIdentifierPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;
const citationFormats = new Set(["bib", "ris", "json"]);

type RouteContext = {
  params: Promise<{ publicId: string; format: string }>;
};

export async function GET(request: Request, context: RouteContext) {
  const { publicId, format: rawFormat } = await context.params;
  const format = rawFormat.toLowerCase();
  if (!publicIdentifierPattern.test(publicId) || !citationFormats.has(format)) {
    return new Response("Citation introuvable.", {
      status: 404,
      headers: { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "no-store" },
    });
  }

  const language = request.headers.get("accept-language") ?? "fr";
  try {
    const upstream = await fetch(
      `${apiBaseURL}/api/v3/research/${encodeURIComponent(publicId)}/citations/${format}`,
      {
        headers: { Accept: "*/*", "Accept-Language": language },
        cache: "no-store",
        signal: AbortSignal.timeout(15_000),
      },
    );
    const headers = new Headers();
    for (const name of ["content-type", "content-disposition", "x-content-type-options", "cache-control"]) {
      const value = upstream.headers.get(name);
      if (value) headers.set(name, value);
    }
    return new Response(upstream.body, { status: upstream.status, headers });
  } catch {
    return new Response("Le service de citation est temporairement indisponible.", {
      status: 503,
      headers: {
        "Content-Type": "text/plain; charset=utf-8",
        "Cache-Control": "no-store",
        "Retry-After": "5",
      },
    });
  }
}
