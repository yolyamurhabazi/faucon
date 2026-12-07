import { permanentRedirect } from "next/navigation";

export default async function LegacyTagPage({ params }: { params: Promise<{ type: string; tag: string }> }) {
  const { tag } = await params;
  const query = new URLSearchParams({ q: tag.trim().slice(0, 200) });
  permanentRedirect(`/search?${query.toString()}`);
}
