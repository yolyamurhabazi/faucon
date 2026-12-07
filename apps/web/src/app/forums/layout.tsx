import type { ReactNode } from "react";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { getForumHome } from "@/lib/forum-api";

export default async function ForumsLayout({ children }: Readonly<{ children: ReactNode }>) {
  const home = await getForumHome();
  return <DiscoveryShell
    activeModule="community"
    railIcon="message-text"
    railItems={home.featured_topics.slice(0, 8).map((topic) => ({ href: topic.canonical_path, title: topic.title, meta: `${topic.metrics.posts} réponse${topic.metrics.posts > 1 ? "s" : ""}` }))}
    railTitle="Discussions à la une"
    searchAction="/forums/search"
    searchPlaceholder="Rechercher dans les forums"
  >{children}</DiscoveryShell>;
}
