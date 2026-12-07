import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { StoreHighlightAdministrationWorkspace } from "@/components/content/StoreHighlightAdministrationWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { getStoreHighlightAdministration, StoreHighlightAdministrationError } from "@/lib/store-highlight-administration-api";
import { parseStorePlacement, placementLabels } from "@/lib/store-highlight-placements";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Administration des mises en avant boutique", robots: { index: false, follow: false } };

export default async function StoreHighlightAdministrationPage({ params, searchParams }: { params: Promise<{ placement: string }>; searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const placement = parseStorePlacement((await params).placement);
  if (!placement) notFound();
  const values = await searchParams;
  const value = (key: string) => (Array.isArray(values[key]) ? values[key][0] : values[key] ?? "").trim();
  const search = value("search").slice(0, 160);
  const page = /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1;
  const mode = value("mode") === "create" ? "create" : "edit";
  const requestedHighlight = /^(?:-?[1-9][0-9]{0,18}|[0-9a-f-]{36})$/i.test(value("highlight")) ? value("highlight") : "";
  const labels = placementLabels[placement];
  let initial;
  try {
    initial = await getStoreHighlightAdministration(placement, search, page);
  } catch (error) {
    if (error instanceof StoreHighlightAdministrationError && (error.status === 401 || error.status === 403)) {
      return <DiscoveryShell activeModule="store-highlights-admin"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">La permission d’administrer {labels.title.toLowerCase()} est nécessaire.</p></section></DiscoveryShell>;
    }
    throw error;
  }
  return <DiscoveryShell activeModule="store-highlights-admin" railIcon={placement === "featured" ? "magic-star" : "status-up"} railItems={[{ href: "/panel/admin/store-categories", title: "Catégories boutique", meta: "Gérer la taxonomie" }, { href: "/panel/admin/product-badges", title: "Badges produits", meta: "Mettre en avant une offre" }, { href: "/store", title: "Boutique", meta: "Voir la vitrine publique" }]} railTitle="Mises en avant boutique" searchAction={`/panel/admin/store-highlights/${placement}`} searchPlaceholder="Rechercher une catégorie">
    <StoreHighlightAdministrationWorkspace initial={initial} initialMode={mode} initialHighlight={requestedHighlight} search={search}/>
  </DiscoveryShell>;
}
