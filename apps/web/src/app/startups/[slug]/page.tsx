import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { StartupWorkspace } from "@/components/ecosystem/StartupWorkspace";
import { EcosystemNotFoundError, getStartup } from "@/lib/ecosystem-api";

export const dynamic = "force-dynamic";
interface PageProps { params: Promise<{ slug: string }>; }

export async function generateMetadata({ params }: PageProps): Promise<Metadata> {
  try { const startup = await getStartup((await params).slug); const description = (startup.tagline || startup.pitch || "").slice(0, 180); return { title: startup.name, description, alternates: { canonical: `/startups/${startup.slug}` }, openGraph: { title: startup.name, description, type: "website", url: `/startups/${startup.slug}` } }; }
  catch { return { title: "Startup" }; }
}

export default async function StartupPage({ params }: PageProps) {
  let startup;
  try { startup = await getStartup((await params).slug); }
  catch (error) { if (error instanceof EcosystemNotFoundError) notFound(); throw error; }
  return <DiscoveryShell activeModule="ecosystem" railIcon="building-4" railItems={[{ href: "/startups", title: "Toutes les startups", meta: "Explorer les organisations" }, { href: "/projects", title: "Projets publics", meta: "Voir les réalisations" }, { href: "/portfolios", title: "Portfolios", meta: "Découvrir les talents" }]} railTitle="Innovation" searchAction="/startups" searchPlaceholder="Rechercher une startup"><StartupWorkspace startup={startup} /></DiscoveryShell>;
}
