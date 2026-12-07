const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function GET(request: Request) {
  const requestURL = new URL(request.url);
  try {
    const upstream = await fetch(`${apiBaseURL}/oai/research${requestURL.search}`, {
      headers: {
        Accept: "text/xml, application/xml;q=0.9, */*;q=0.1",
        "Accept-Language": request.headers.get("accept-language") ?? "fr",
      },
      cache: "no-store",
      signal: AbortSignal.timeout(15_000),
    });
    const headers = new Headers({
      "Content-Type": upstream.headers.get("content-type") ?? "text/xml; charset=utf-8",
      "Cache-Control": upstream.headers.get("cache-control") ?? "public, max-age=60",
      "X-Content-Type-Options": upstream.headers.get("x-content-type-options") ?? "nosniff",
    });
    return new Response(upstream.body, { status: upstream.status, headers });
  } catch {
    return new Response(
      `<?xml version="1.0" encoding="UTF-8"?><OAI-PMH xmlns="http://www.openarchives.org/OAI/2.0/"><responseDate>${new Date().toISOString()}</responseDate><error code="serviceUnavailable">The repository is temporarily unavailable.</error></OAI-PMH>`,
      {
        status: 503,
        headers: {
          "Content-Type": "text/xml; charset=utf-8",
          "Cache-Control": "no-store",
          "Retry-After": "5",
          "X-Content-Type-Options": "nosniff",
        },
      },
    );
  }
}
