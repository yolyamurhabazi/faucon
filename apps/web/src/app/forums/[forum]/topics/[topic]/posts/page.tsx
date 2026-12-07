import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";

import { ForumPaginationLinks } from "@/components/forums/ForumCards";
import { ForumDiscussion } from "@/components/forums/ForumDiscussion";
import { Icon } from "@/components/theme/Icon";
import { ForumNotFoundError, getForumTopic, normalizedForumParameters } from "@/lib/forum-api";
import { forumPlainText } from "@/lib/forum-format";
import type { ForumSearchParameters } from "@/lib/forum-types";

export const dynamic = "force-dynamic";

export async function generateMetadata({ params }: { params: Promise<{ forum: string; topic: string }> }): Promise<Metadata> {
  const values = await params;
  try { const detail = await getForumTopic(values.forum, values.topic); return { title: detail.topic.title, description: forumPlainText(detail.topic.description), alternates: { canonical: detail.topic.canonical_path } }; }
  catch (error) { if (error instanceof ForumNotFoundError) return { title: "Discussion introuvable" }; throw error; }
}

export default async function ForumTopicPage({ params, searchParams }: { params: Promise<{ forum: string; topic: string }>; searchParams: Promise<ForumSearchParameters> }) {
  const values = await params;
  const raw = await searchParams;
  let detail;
  try { detail = await getForumTopic(values.forum, values.topic, raw); }
  catch (error) { if (error instanceof ForumNotFoundError) notFound(); throw error; }
  const parameters = normalizedForumParameters(raw, 20);
  return <main className="forum-native forum-topic-page pb-120">
      <nav aria-label="Fil d’Ariane" className="forum-breadcrumb"><Link href="/forums">Forums</Link><Icon name="arrow-right-1" size={15} /><Link href={detail.topic.forum.canonical_path as "/forums"}>{detail.topic.forum.title}</Link><Icon name="arrow-right-1" size={15} /><span>{detail.topic.title}</span></nav>
      <ForumDiscussion initial={detail} />
      <ForumPaginationLinks basePath={detail.topic.canonical_path} pagination={detail.pagination} parameters={parameters} />
    </main>;
}
