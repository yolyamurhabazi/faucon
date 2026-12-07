import { permanentRedirect } from "next/navigation";

type Query = Record<string, string | string[] | undefined>;
const forwarded = ["type", "item", "chapter", "sequence"] as const;

export default async function LegacyLearningPage({ params, searchParams }: { params: Promise<{ slug: string }>; searchParams: Promise<Query> }) {
  const { slug } = await params;
  const source = await searchParams;
  const query = new URLSearchParams();
  for (const key of forwarded) {
    const raw = source[key];
    const value = Array.isArray(raw) ? raw[0] : raw;
    if (typeof value === "string" && value.trim()) query.set(key, value.trim().slice(0, 255));
  }
  permanentRedirect(`/course/${encodeURIComponent(slug)}/learning${query.size ? `?${query}` : ""}`);
}
