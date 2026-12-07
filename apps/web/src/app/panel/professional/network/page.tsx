import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { ProfessionalNetworkWorkspace } from "@/components/professional/ProfessionalNetworkWorkspace";
import { getProfessionalNetworkWorkspace, RelationshipSessionError } from "@/lib/relationship-session-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Mon réseau professionnel", robots: { index: false, follow: false } };

export default async function ProfessionalNetworkPage() {
  let workspace;
  try { workspace = await getProfessionalNetworkWorkspace(); }
  catch (error) {
    if (error instanceof RelationshipSessionError && (error.status === 401 || error.status === 403)) return <LoginRequired redirect="/panel/professional/network" verification={error.status === 403}/>;
    throw error;
  }
  return <DiscoveryShell activeModule="professional-network" railIcon="profile-2user" railTitle="Développer mon réseau" railItems={[{ href: "/portfolios", title: "Découvrir des profils", meta: "Compétences et disponibilités" }, { href: "/panel/professional/messages", title: "Messagerie", meta: "Échanges privés" }, { href: "/panel/professional/impact", title: "Mon objectif", meta: "Parcours professionnel" }]} searchAction="/portfolios" searchPlaceholder="Rechercher un profil"><ProfessionalNetworkWorkspace initial={workspace}/></DiscoveryShell>;
}
