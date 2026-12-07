import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { FreelanceWorkspace } from "@/components/freelance/FreelanceWorkspace";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { FreelanceSessionError, getFreelanceWorkspace } from "@/lib/freelance-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Espace freelance", robots: { index: false, follow: false } };

export default async function FreelancePanelPage({ searchParams }: { searchParams: Promise<{ page?: string }> }) {
  const page = Math.max(1, Number.parseInt((await searchParams).page ?? "1", 10) || 1);
  let workspace;
  try { workspace = await getFreelanceWorkspace(page); }
  catch (error) {
    if (error instanceof FreelanceSessionError && (error.status === 401 || error.status === 403)) return <LoginRequired redirect="/panel/freelance" verification={error.status === 403}/>;
    throw error;
  }
  return <DiscoveryShell activeModule="managed-freelance" railIcon="briefcase" railItems={[{ href: "/freelancers", title: "Talents disponibles", meta: "Explorer les profils" }, { href: "/projects?collaborators=1", title: "Collaborations", meta: "Rejoindre un projet" }, { href: "/panel/professional/messages", title: "Messagerie", meta: "Continuer une discussion" }]} railTitle="Opportunités" searchAction="/freelancers" searchPlaceholder="Rechercher un freelance"><FreelanceWorkspace initial={workspace}/></DiscoveryShell>;
}
