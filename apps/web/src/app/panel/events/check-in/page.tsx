import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { EventCheckInWorkspace } from "@/components/events/EventCheckInWorkspace";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Contrôle des billets", robots: { index: false, follow: false } };

export default function EventCheckInPage() {
  return <DiscoveryShell activeModule="explore" railIcon="shield-tick" railItems={[{ href: "/panel/event-tickets", title: "Mon portefeuille", meta: "Voir mes propres billets" }, { href: "/events", title: "Événements publics", meta: "Ouvrir le catalogue" }, { href: "/panel/purchases", title: "Historique des achats", meta: "Commandes et remboursements" }]} railTitle="Contrôle sécurisé"><EventCheckInWorkspace /></DiscoveryShell>;
}
