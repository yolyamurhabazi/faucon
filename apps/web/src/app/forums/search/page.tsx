import type { Metadata } from "next";
import Form from "next/form";
import Link from "next/link";

import { ForumPaginationLinks, ForumTopicCard } from "@/components/forums/ForumCards";
import { Icon } from "@/components/theme/Icon";
import { normalizedForumParameters, searchForumTopics } from "@/lib/forum-api";
import type { ForumSearchParameters } from "@/lib/forum-types";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Rechercher dans les forums", alternates: { canonical: "/forums/search" } };

export default async function ForumSearchPage({ searchParams }: { searchParams: Promise<ForumSearchParameters> }) {
  const raw = await searchParams;
  const parameters = normalizedForumParameters(raw);
  const result = await searchForumTopics(raw);
  const search = parameters.get("search") ?? "";
  const sort = parameters.get("sort") ?? "recent";
  return <main className="forum-native forum-search-page pb-120">
    <section className="forum-page-heading bg-white rounded-20"><span><Icon name="message-search" size={29} /></span><div><small>FORUMS</small><h1>Rechercher une discussion</h1><p>Parcourez uniquement les discussions publiques auxquelles vous avez accès.</p></div></section>
    <Form action="/forums/search" className="forum-filters bg-white rounded-20" role="search"><div><Icon name="search-normal" size={20} /><input aria-label="Sujet ou auteur" className="form-control" defaultValue={search} maxLength={200} name="search" placeholder="Sujet, question ou auteur…" type="search" /></div><select aria-label="Trier les discussions" className="form-control" defaultValue={sort} name="sort"><option value="recent">Plus récentes</option><option value="popular">Plus populaires</option><option value="oldest">Plus anciennes</option></select><button className="btn btn-primary" type="submit"><Icon name="search-normal" size={18} /><span>Rechercher</span></button>{search || sort !== "recent" ? <Link className="btn btn-outline-primary" href="/forums/search"><Icon name="close-circle" size={18} /><span>Réinitialiser</span></Link> : null}</Form>
    <div className="forum-result-count"><strong>{result.pagination.total}</strong> discussion{result.pagination.total > 1 ? "s" : ""}</div>
    {result.topics.length ? <div className="forum-topic-list">{result.topics.map((topic) => <ForumTopicCard key={topic.public_id} topic={topic} />)}</div> : <div className="forum-empty bg-white rounded-20"><Icon name="search-status" size={38} /><strong>Aucune discussion trouvée</strong><span>Essayez un terme plus général ou réinitialisez les filtres.</span></div>}
    <ForumPaginationLinks basePath="/forums/search" pagination={result.pagination} parameters={parameters} />
  </main>;
}
