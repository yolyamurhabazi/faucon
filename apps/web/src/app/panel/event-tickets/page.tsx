import type { Metadata } from "next";

import { EventPassWallet, type EventPassFilters } from "@/components/events/EventPassWallet";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { CommerceSessionError, getEventPasses } from "@/lib/commerce-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Mes billets", robots: { index: false, follow: false } };

export default async function EventTicketsPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams;
  const value = (key: string) => typeof values[key] === "string" ? values[key] : "";
  const filters: EventPassFilters = { status: ["", "active", "refunded", "cancelled"].includes(value("status")) ? value("status") : "", page: /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1 };
  let initial;
  try { initial = await getEventPasses(filters); }
  catch (error) { if (error instanceof CommerceSessionError && (error.status === 401 || error.status === 403)) return <LoginRequired redirect="/panel/event-tickets" />; throw error; }
  const railItems = initial.items.slice(0, 5).map((item) => ({ href: item.event_path, title: item.event_title, meta: item.checked_in ? "Entrée validée" : item.status === "active" ? "Billet actif" : "Billet remboursé" }));
  return <DiscoveryShell activeModule="explore" railIcon="ticket" railItems={[{ href: "/events", title: "Tous les événements", meta: "Découvrir les prochaines rencontres" }, { href: "/panel/purchases", title: "Historique des achats", meta: "Commandes et remboursements" }, ...railItems]} railTitle="Billetterie"><EventPassWallet filters={filters} initial={initial} key={`${filters.status}:${filters.page}`} /></DiscoveryShell>;
}
