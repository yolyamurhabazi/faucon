const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const publicIdentifierPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;
const dispositions = new Set(["view", "download"]);

type RouteContext = {
  params: Promise<{ publicId: string; filePublicId: string; disposition: string }>;
};

export async function GET(request: Request, context: RouteContext) {
  const { publicId, filePublicId, disposition } = await context.params;
  if (!publicIdentifierPattern.test(publicId) || !publicIdentifierPattern.test(filePublicId) || !dispositions.has(disposition)) {
    return new Response("Fichier introuvable.", {
      status: 404,
      headers: { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "no-store" },
    });
  }

  const headers = new Headers({ Accept: request.headers.get("accept") ?? "*/*" });
  const cookie = request.headers.get("cookie");
  if (cookie) headers.set("Cookie", cookie);
  const range = request.headers.get("range");
  if (range) headers.set("Range", range);
  const userAgent = request.headers.get("user-agent");
  if (userAgent) headers.set("User-Agent", userAgent);
  const referrer = request.headers.get("referer");
  if (referrer) headers.set("Referer", referrer);

  try {
    const upstream = await fetch(
      `${apiBaseURL}/api/v3/research/${encodeURIComponent(publicId)}/files/${encodeURIComponent(filePublicId)}/${disposition}`,
      { headers, cache: "no-store", signal: AbortSignal.timeout(30_000) },
    );
    const responseHeaders = new Headers({ "Cache-Control": upstream.headers.get("cache-control") ?? "private, no-store" });
    for (const name of [
      "content-type",
      "content-disposition",
      "content-length",
      "content-range",
      "accept-ranges",
      "x-content-type-options",
      "content-security-policy",
    ]) {
      const value = upstream.headers.get(name);
      if (value) responseHeaders.set(name, value);
    }
    return new Response(upstream.body, { status: upstream.status, headers: responseHeaders });
  } catch {
    return new Response("Le fichier scientifique est temporairement indisponible.", {
      status: 503,
      headers: {
        "Content-Type": "text/plain; charset=utf-8",
        "Cache-Control": "no-store",
        "Retry-After": "5",
        "X-Content-Type-Options": "nosniff",
      },
    });
  }
}
