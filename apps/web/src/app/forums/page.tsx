import type { Metadata } from "next";
import Form from "next/form";
import Link from "next/link";

import { ForumCard, ForumTopicCard } from "@/components/forums/ForumCards";
import { Icon } from "@/components/theme/Icon";
import { getForumHome } from "@/lib/forum-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Forums", description: "Échangez avec la communauté autour des cours, métiers, projets et recherches.", alternates: { canonical: "/forums" } };

export default async function ForumsPage() {
  const home = await getForumHome();
  return <main className="forum-native pb-120">
    <section className="forum-native-hero">
      <div className="forum-native-hero__content"><span className="forum-native-hero__icon"><Icon name="messages" size={31} /></span><div><small>COMMUNAUTÉ</small><h1>Forums de discussion</h1><p>Posez vos questions, partagez vos méthodes et échangez avec les membres de la plateforme.</p></div></div>
      <div className="forum-native-hero__stats"><span><b>{home.stats.forums}</b> espaces</span><span><b>{home.stats.topics}</b> discussions</span><span><b>{home.stats.posts}</b> réponses</span></div>
      <Form action="/forums/search" className="forum-native-hero__search"><Icon name="search-normal" size={21} /><input aria-label="Rechercher dans les forums" maxLength={200} name="search" placeholder="Rechercher une question, un sujet ou un auteur…" type="search" /><button aria-label="Rechercher" type="submit"><Icon name="arrow-right" size={21} /></button></Form>
    </section>
    <section className="forum-native__section"><header><div><small>ESPACES</small><h2>Explorez les communautés</h2></div><Link href="/forums/search"><Icon name="search-normal" size={17} />Toutes les discussions</Link></header>
      {home.forums.length ? <div className="forum-native__list">{home.forums.map((forum) => <ForumCard forum={forum} key={forum.public_id} />)}</div> : <ForumEmpty title="Aucun forum public" text="Les futurs espaces de discussion apparaîtront ici." />}
    </section>
    {home.featured_topics.length ? <section className="forum-native__section"><header><div><small>À LA UNE</small><h2>Discussions recommandées</h2></div></header><div className="forum-topic-list">{home.featured_topics.map((topic) => <ForumTopicCard key={topic.public_id} topic={topic} />)}</div></section> : null}
  </main>;
}

function ForumEmpty({ title, text }: { title: string; text: string }) { return <div className="forum-empty bg-white rounded-20"><Icon name="messages" size={38} /><strong>{title}</strong><span>{text}</span></div>; }
