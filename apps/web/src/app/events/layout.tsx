import type { ReactNode } from "react";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { getEventCatalog } from "@/lib/event-api";
import { formatEventDate } from "@/components/events/EventCards";

export default async function EventsLayout({ children }: Readonly<{ children: ReactNode }>) {
  const featured = await getEventCatalog({ timing: "upcoming", sort: "upcoming", per_page: "8" });
  return <DiscoveryShell activeModule="explore" railIcon="calendar" railItems={featured.events.map((item) => ({ href: item.canonical_path, title: item.title, meta: formatEventDate(item.starts_at, item.timezone) }))} railTitle="Prochains événements" searchAction="/events" searchPlaceholder="Rechercher un événement">{children}</DiscoveryShell>;
}
