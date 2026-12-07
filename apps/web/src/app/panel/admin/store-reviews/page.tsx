import type { Metadata } from "next";

import { StoreReviewAdministrationWorkspace } from "@/components/content/StoreReviewAdministrationWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { getStoreReviewAdministration, StoreReviewAdministrationError } from "@/lib/store-review-administration-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Modération des avis produits", robots: { index: false, follow: false } };

export default async function StoreReviewAdministrationPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams;
  const value = (key: string) => (Array.isArray(values[key]) ? values[key][0] : values[key] ?? "").trim();
  const identifier = /^(?:-?[1-9][0-9]{0,18}|[0-9a-f-]{36})$/i;
  const date = /^[0-9]{4}-[0-9]{2}-[0-9]{2}$/;
  const filters = {
    search: value("search").slice(0, 160),
    status: value("status") === "active" || value("status") === "pending" ? value("status") : "",
    product: identifier.test(value("product")) ? value("product") : "",
    from: date.test(value("from")) ? value("from") : "",
    to: date.test(value("to")) ? value("to") : "",
  };
  const page = /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1;
  let initial;
  try {
    initial = await getStoreReviewAdministration(filters, page);
  } catch (error) {
    if (error instanceof StoreReviewAdministrationError && (error.status === 401 || error.status === 403)) {
      return <DiscoveryShell activeModule="store-reviews-admin"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">La permission de modérer les avis produits est nécessaire.</p></section></DiscoveryShell>;
    }
    throw error;
  }
  return <DiscoveryShell activeModule="store-reviews-admin" railIcon="star-1" railItems={[{ href: "/panel/admin/products/moderation", title: "Modération boutique", meta: "Valider les produits vendeurs" }, { href: "/panel/admin/store-categories", title: "Catégories boutique", meta: "Gérer la taxonomie" }, { href: "/store", title: "Boutique", meta: "Voir la vitrine publique" }]} railTitle="Modération des avis" searchAction="/panel/admin/store-reviews" searchPlaceholder="Rechercher un avis">
    <StoreReviewAdministrationWorkspace filters={filters} initial={initial}/>
  </DiscoveryShell>;
}
