import { redirect } from "next/navigation";

import { socialHomeURL } from "@/lib/social-entry";

type PageProps = { searchParams: Promise<Record<string, string | string[] | undefined>> };

export default async function NetworkVideosEntryPage({ searchParams }: PageProps) {
  redirect(socialHomeURL(await searchParams, "videos"));
}
