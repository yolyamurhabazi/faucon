import type { Metadata } from "next";

import { StoreSellerAdministrationWorkspace } from "@/components/content/StoreSellerAdministrationWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { getStoreSellerAdministration, StoreSellerAdministrationError } from "@/lib/store-seller-administration-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Vendeurs de la boutique", robots: { index: false, follow: false } };

export default async function StoreSellerAdministrationPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams;
  const value = (key: string) => (Array.isArray(values[key]) ? values[key][0] : values[key] ?? "").trim();
  const identifier = /^(?:-?[1-9][0-9]{0,18}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/i;
  const filters = {
    search: value("search").slice(0, 160),
    role: /^[a-z][a-z0-9_]{1,63}$/.test(value("role")) ? value("role") : "",
    group: identifier.test(value("group")) ? value("group") : "",
  };
  const page = /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1;
  let initial;
  try {
    initial = await getStoreSellerAdministration(filters, page);
  } catch (error) {
    if (error instanceof StoreSellerAdministrationError && (error.status === 401 || error.status === 403)) {
      return <DiscoveryShell activeModule="store-sellers-admin"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">La permission de consulter les vendeurs de la boutique est nécessaire.</p></section></DiscoveryShell>;
    }
    throw error;
  }
  return <DiscoveryShell activeModule="store-sellers-admin" railIcon="shopping-bag" railItems={[{ href: "/panel/admin/products/moderation", title: "Modération boutique", meta: "Valider les produits vendeurs" }, { href: "/panel/admin/store-reviews", title: "Avis produits", meta: "Modérer les avis" }, { href: "/store", title: "Boutique", meta: "Voir la vitrine publique" }]} railTitle="Vendeurs de la boutique" searchAction="/panel/admin/store-sellers" searchPlaceholder="Rechercher un vendeur">
    <StoreSellerAdministrationWorkspace filters={filters} initial={initial}/>
  </DiscoveryShell>;
}
