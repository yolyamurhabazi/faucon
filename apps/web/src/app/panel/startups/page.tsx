import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { StartupWorkspace } from "@/components/startups/StartupWorkspace";
import { getStartupWorkspace, StartupWorkspaceSessionError } from "@/lib/startup-workspace-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Mes startups", robots: { index: false, follow: false } };

export default async function StartupsPanelPage() {
  let workspace;
  try { workspace = await getStartupWorkspace(); }
  catch (error) {
    if (error instanceof StartupWorkspaceSessionError && (error.status === 401 || error.status === 403)) return <LoginRequired redirect="/panel/startups" verification={error.status === 403}/>;
    throw error;
  }
  return <DiscoveryShell activeModule="managed-startups" railIcon="building-4" railItems={[{ href: "/startups", title: "Annuaire des startups", meta: "Découvrir l’écosystème" }, { href: "/projects", title: "Projets", meta: "Voir les réalisations" }, { href: "/jobs", title: "Talents et emplois", meta: "Renforcer votre équipe" }]} railTitle="Écosystème startup" searchAction="/startups" searchPlaceholder="Rechercher une startup"><StartupWorkspace initial={workspace}/></DiscoveryShell>;
}
