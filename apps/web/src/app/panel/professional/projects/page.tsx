import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { ProjectWorkspace } from "@/components/projects/ProjectWorkspace";
import { getProjectWorkspace, ProjectWorkspaceSessionError } from "@/lib/project-workspace-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Mes projets professionnels", robots: { index: false, follow: false } };

export default async function ManagedProjectsPage({ searchParams }: { searchParams: Promise<{ page?: string }> }) {
  const page = Math.max(1, Number.parseInt((await searchParams).page ?? "1", 10) || 1);
  let workspace;
  try { workspace = await getProjectWorkspace(page); }
  catch (error) {
    if (error instanceof ProjectWorkspaceSessionError && (error.status === 401 || error.status === 403)) return <LoginRequired redirect="/panel/professional/projects" verification={error.status === 403}/>;
    throw error;
  }
  return <DiscoveryShell activeModule="managed-projects" railIcon="people" railItems={[{ href: "/projects?collaborators=1", title: "Collaborations ouvertes", meta: "Rejoindre une équipe" }, { href: "/portfolios", title: "Talents", meta: "Trouver des compétences" }, { href: "/startups", title: "Startups", meta: "Découvrir des partenaires" }]} railTitle="Autour de vos projets" searchAction="/projects" searchPlaceholder="Rechercher un projet"><ProjectWorkspace initial={workspace}/></DiscoveryShell>;
}
