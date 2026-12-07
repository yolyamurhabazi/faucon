import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { MessagingWorkspace } from "@/components/messaging/MessagingWorkspace";
import { getMessagingWorkspace, MessagingSessionError } from "@/lib/messaging-session-api";

interface PageProps { params: Promise<{ publicId: string }> }
export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Discussion professionnelle", robots: { index: false, follow: false } };

export default async function ProfessionalConversationPage({ params }: PageProps) {
  const { publicId } = await params;
  if (!/^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i.test(publicId)) notFound();
  let workspace;
  try { workspace = await getMessagingWorkspace(publicId); }
  catch (error) {
    if (error instanceof MessagingSessionError && (error.status === 401 || error.status === 403)) return <LoginRequired redirect={`/panel/professional/messages/${publicId}`} verification={error.status === 403}/>;
    if (error instanceof MessagingSessionError && error.status === 404) notFound();
    throw error;
  }
  return <DiscoveryShell activeModule="messages" railIcon="message" railItems={[{ href: "/portfolios", title: "Profils professionnels", meta: "Développer votre réseau" }, { href: "/projects", title: "Projets publics", meta: "Trouver des collaborateurs" }, { href: "/jobs", title: "Opportunités", meta: "Découvrir les emplois" }]} railTitle="Votre réseau" searchAction="/portfolios" searchPlaceholder="Rechercher un profil"><MessagingWorkspace initial={workspace}/></DiscoveryShell>;
}
