import type { Metadata } from "next";

import { EcosystemDirectory } from "@/components/ecosystem/EcosystemDirectory";
import type { EcosystemSearchParameters } from "@/lib/ecosystem-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Projets professionnels", description: "Découvrez les projets publics des talents, freelances et startups de la plateforme.", alternates: { canonical: "/projects" } };

export default async function ProjectsPage({ searchParams }: { searchParams: Promise<EcosystemSearchParameters> }) {
  return <EcosystemDirectory kind="projects" searchParams={await searchParams} />;
}
