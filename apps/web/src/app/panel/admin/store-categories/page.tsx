import type { Metadata } from "next";

import { StoreCategoryAdministrationWorkspace } from "@/components/content/StoreCategoryAdministrationWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { getStoreCategoryAdministration, StoreCategoryAdministrationError } from "@/lib/store-category-administration-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Administration des catégories boutique", robots: { index: false, follow: false } };

export default async function StoreCategoryAdministrationPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams;
  const value = (key: string) => (Array.isArray(values[key]) ? values[key][0] : values[key] ?? "").trim();
  const search = value("search").slice(0, 160);
  const page = /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1;
  const mode = value("mode") === "create" ? "create" : "edit";
  const requestedCategory = /^(?:-?[1-9][0-9]{0,18}|[0-9a-f-]{36})$/i.test(value("category")) ? value("category") : "";
  let initial;
  try {
    initial = await getStoreCategoryAdministration(search, page);
  } catch (error) {
    if (error instanceof StoreCategoryAdministrationError && (error.status === 401 || error.status === 403)) {
      return <DiscoveryShell activeModule="store-categories-admin"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">La permission d’administrer les catégories boutique est nécessaire.</p></section></DiscoveryShell>;
    }
    throw error;
  }
  return <DiscoveryShell activeModule="store-categories-admin" railIcon="shopping-bag" railItems={[{ href: "/panel/admin/products/moderation", title: "Modération boutique", meta: "Valider les produits vendeurs" }, { href: "/panel/admin/product-badges", title: "Badges produits", meta: "Mettre en avant une offre" }, { href: "/store", title: "Boutique", meta: "Voir la vitrine publique" }]} railTitle="Taxonomie boutique" searchAction="/panel/admin/store-categories" searchPlaceholder="Rechercher une catégorie">
    <StoreCategoryAdministrationWorkspace initial={initial} initialMode={mode} initialCategory={requestedCategory} search={search}/>
  </DiscoveryShell>;
}
