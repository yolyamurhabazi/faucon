import type { Metadata } from "next";

import { EcosystemDirectory } from "@/components/ecosystem/EcosystemDirectory";
import type { EcosystemSearchParameters } from "@/lib/ecosystem-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Startups", description: "Découvrez les startups publiées, leurs équipes, projets et opportunités.", alternates: { canonical: "/startups" } };

export default async function StartupsPage({ searchParams }: { searchParams: Promise<EcosystemSearchParameters> }) {
  return <EcosystemDirectory kind="startups" searchParams={await searchParams} />;
}
