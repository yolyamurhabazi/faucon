import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { GlobalSearch } from "@/components/discovery/GlobalSearch";
import { emptyGlobalSearch, getGlobalSearch } from "@/lib/discovery-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Recherche globale", description: "Recherchez simultanément les cours, publications, emplois, talents, projets, startups et produits.", alternates: { canonical: "/search" } };

type PageProps = { searchParams: Promise<{ q?: string | string[]; search?: string | string[]; type?: string | string[] }> };

export default async function SearchPage({ searchParams }: PageProps) {
  const source = await searchParams;
  const query = first(source.q) || first(source.search);
  const initialType = first(source.type);
  let initial = emptyGlobalSearch(query);
  let unavailable = false;
  try {
    initial = await getGlobalSearch(query);
  } catch {
    unavailable = true;
  }
  return <DiscoveryShell activeModule="search" railIcon="search-normal" railItems={[
    { href: "/classes", title: "Cours", meta: "Développer une compétence" },
    { href: "/research", title: "Recherche", meta: "Explorer les connaissances" },
    { href: "/jobs", title: "Emplois", meta: "Trouver une opportunité" },
    { href: "/portfolios", title: "Talents", meta: "Découvrir les profils" },
  ]} railTitle="Explorer par espace" searchAction="/search" searchPlaceholder="Rechercher partout">
    {unavailable ? <div className="alert alert-warning">La recherche démarre, mais le service est momentanément indisponible.</div> : null}
    <GlobalSearch initial={initial} initialType={initialType}/>
  </DiscoveryShell>;
}

function first(value?: string | string[]) {
  return (Array.isArray(value) ? value[0] : value ?? "").trim().slice(0, 200);
}

