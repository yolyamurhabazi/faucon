const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const identifierPattern = /^(?:[1-9][0-9]{0,18}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/i;
const forwarded = new Set(["name", "size", "length", "fontSize", "background", "color", "uppercase", "rounded"]);

export const dynamic = "force-dynamic";

export async function GET(request: Request) {
  const source = new URL(request.url).searchParams;
  const rawIdentifier = source.get("item")?.trim() ?? "";
  const identifier = identifierPattern.test(rawIdentifier) ? rawIdentifier : "generated";
  const query = new URLSearchParams();
  for (const key of forwarded) {
    const value = source.get(key)?.trim();
    if (value) query.set(key, value.slice(0, 160));
  }
  try {
    const upstream = await fetch(`${apiBaseURL}/api/v3/avatars/${identifier}?${query}`, {
      headers: { Accept: "image/svg+xml" },
      cache: "no-store",
      signal: AbortSignal.timeout(10_000),
    });
    const headers = new Headers({
      "Cache-Control": upstream.headers.get("cache-control") ?? "public, max-age=86400, immutable",
      "Content-Security-Policy": "default-src 'none'; style-src 'unsafe-inline'; sandbox",
      "Content-Type": upstream.headers.get("content-type") ?? "image/svg+xml; charset=utf-8",
      "X-Content-Type-Options": "nosniff",
    });
    const etag = upstream.headers.get("etag");
    if (etag) headers.set("ETag", etag);
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers });
  } catch {
    return new Response(null, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}
