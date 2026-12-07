import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { MessagingWorkspace } from "@/components/messaging/MessagingWorkspace";
import { getMessagingWorkspace, MessagingSessionError } from "@/lib/messaging-session-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Messagerie professionnelle", robots: { index: false, follow: false } };

export default async function ProfessionalMessagesPage() {
  let workspace;
  try { workspace = await getMessagingWorkspace(); }
  catch (error) {
    if (error instanceof MessagingSessionError && (error.status === 401 || error.status === 403)) return <LoginRequired redirect="/panel/professional/messages" verification={error.status === 403}/>;
    throw error;
  }
  return <DiscoveryShell activeModule="messages" railIcon="message" railItems={[{ href: "/portfolios", title: "Profils professionnels", meta: "Développer votre réseau" }, { href: "/projects", title: "Projets publics", meta: "Trouver des collaborateurs" }, { href: "/jobs", title: "Opportunités", meta: "Découvrir les emplois" }]} railTitle="Votre réseau" searchAction="/portfolios" searchPlaceholder="Rechercher un profil"><MessagingWorkspace initial={workspace}/></DiscoveryShell>;
}
