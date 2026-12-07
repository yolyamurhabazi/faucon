import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { ProjectWorkspace } from "@/components/ecosystem/ProjectWorkspace";
import { EcosystemNotFoundError, getProject } from "@/lib/ecosystem-api";

export const dynamic = "force-dynamic";
interface PageProps { params: Promise<{ slug: string }>; }

export async function generateMetadata({ params }: PageProps): Promise<Metadata> {
  try { const project = await getProject((await params).slug); const description = (project.summary || project.description || "").slice(0, 180); return { title: project.title, description, alternates: { canonical: `/projects/${project.slug}` }, openGraph: { title: project.title, description, type: "article", url: `/projects/${project.slug}` } }; }
  catch { return { title: "Projet" }; }
}

export default async function ProjectPage({ params }: PageProps) {
  let project;
  try { project = await getProject((await params).slug); }
  catch (error) { if (error instanceof EcosystemNotFoundError) notFound(); throw error; }
  return <DiscoveryShell activeModule="ecosystem" railIcon="folder-open" railItems={[{ href: "/projects", title: "Tous les projets", meta: "Explorer les réalisations" }, { href: "/startups", title: "Startups", meta: "Découvrir les équipes" }, { href: "/freelancers", title: "Freelances", meta: "Trouver un collaborateur" }]} railTitle="Écosystème" searchAction="/projects" searchPlaceholder="Rechercher un projet"><ProjectWorkspace project={project} /></DiscoveryShell>;
}
