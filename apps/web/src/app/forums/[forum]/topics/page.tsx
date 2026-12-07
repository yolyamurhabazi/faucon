import type { Metadata } from "next";
import type { Route } from "next";
import Form from "next/form";
import Link from "next/link";
import { notFound } from "next/navigation";

import { ForumPaginationLinks, ForumTopicCard } from "@/components/forums/ForumCards";
import { ForumTopicComposer } from "@/components/forums/ForumTopicComposer";
import { Icon } from "@/components/theme/Icon";
import { findForum, ForumNotFoundError, getForumHome, getForumTopics, normalizedForumParameters } from "@/lib/forum-api";
import type { ForumSearchParameters } from "@/lib/forum-types";

export const dynamic = "force-dynamic";

export async function generateMetadata({ params }: { params: Promise<{ forum: string }> }): Promise<Metadata> {
  const identifier = (await params).forum;
  const forum = findForum((await getForumHome()).forums, identifier);
  return forum ? { title: forum.title, description: forum.description, alternates: { canonical: forum.canonical_path } } : { title: "Forum introuvable" };
}

export default async function ForumTopicsPage({ params, searchParams }: { params: Promise<{ forum: string }>; searchParams: Promise<ForumSearchParameters> }) {
  const identifier = (await params).forum;
  const raw = await searchParams;
  let loaded;
  try { loaded = await Promise.all([getForumHome(), getForumTopics(identifier, raw)]); }
  catch (error) { if (error instanceof ForumNotFoundError) notFound(); throw error; }
  const [home, result] = loaded;
  const forum = findForum(home.forums, identifier);
  if (!forum) notFound();
  const parameters = normalizedForumParameters(raw);
  const search = parameters.get("search") ?? "";
  return <main className="forum-native pb-120">
      <section className="forum-page-heading bg-white rounded-20"><span><Icon name="messages" size={29} /></span><div><small>FORUMS</small><h1>{forum.title}</h1><p>{forum.description || "Échangez avec les membres de cet espace."}</p></div><div className="forum-page-heading__action"><ForumTopicComposer closed={forum.closed} forumPublicID={forum.public_id} /></div></section>
      <Form action={forum.canonical_path as Route} className="forum-filters bg-white rounded-20"><div><Icon name="search-normal" size={20} /><input aria-label="Rechercher dans ce forum" className="form-control" defaultValue={search} maxLength={200} name="search" placeholder="Rechercher dans ce forum…" type="search" /></div><select aria-label="Trier les discussions" className="form-control" defaultValue={parameters.get("sort") ?? "recent"} name="sort"><option value="recent">Plus récentes</option><option value="popular">Plus populaires</option><option value="oldest">Plus anciennes</option></select><button className="btn btn-primary" type="submit"><Icon name="search-normal" size={18} /><span>Filtrer</span></button>{search ? <Link className="btn btn-outline-primary" href={forum.canonical_path as "/forums"}><Icon name="close-circle" size={18} /><span>Effacer</span></Link> : null}</Form>
      <div className="forum-result-count"><strong>{result.pagination.total}</strong> discussion{result.pagination.total > 1 ? "s" : ""}</div>
      {result.topics.length ? <div className="forum-topic-list">{result.topics.map((topic) => <ForumTopicCard key={topic.public_id} topic={topic} />)}</div> : <div className="forum-empty bg-white rounded-20"><Icon name="message-question" size={38} /><strong>Aucune discussion</strong><span>Créez la première discussion utile dans cet espace.</span></div>}
      <ForumPaginationLinks basePath={forum.canonical_path} pagination={result.pagination} parameters={parameters} />
    </main>;
}
