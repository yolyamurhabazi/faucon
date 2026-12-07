import type { Metadata } from "next";

import { StoreDiscountAdministrationWorkspace } from "@/components/content/StoreDiscountAdministrationWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { getStoreDiscountAdministration, StoreDiscountAdministrationError } from "@/lib/store-discount-administration-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Remises produits", robots: { index: false, follow: false } };

const sortValues = new Set(["percent_asc", "percent_desc", "created_at_asc", "created_at_desc", "expire_at_asc", "expire_at_desc"]);

export default async function StoreDiscountAdministrationPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams;
  const value = (key: string) => (Array.isArray(values[key]) ? values[key][0] : values[key] ?? "").trim();
  const identifier = /^(?:-?[1-9][0-9]{0,18}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/i;
  const date = /^[0-9]{4}-[0-9]{2}-[0-9]{2}$/;
  const filters = {
    search: value("search").slice(0, 160),
    status: value("status") === "active" || value("status") === "inactive" ? value("status") : "",
    product: identifier.test(value("product")) ? value("product") : "",
    sort: sortValues.has(value("sort")) ? value("sort") : "",
    from: date.test(value("from")) ? value("from") : "",
    to: date.test(value("to")) ? value("to") : "",
  };
  const page = /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1;
  const discount = identifier.test(value("discount")) ? value("discount") : "";
  const mode = value("mode") === "create" ? "create" : discount ? "edit" : "list";
  let initial;
  try {
    initial = await getStoreDiscountAdministration(filters, page);
  } catch (error) {
    if (error instanceof StoreDiscountAdministrationError && (error.status === 401 || error.status === 403)) {
      return <DiscoveryShell activeModule="store-discounts-admin"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">La permission d’administrer les remises produits est nécessaire.</p></section></DiscoveryShell>;
    }
    throw error;
  }
  return <DiscoveryShell activeModule="store-discounts-admin" railIcon="discount-shape" railItems={[{ href: "/panel/admin/store-sellers", title: "Vendeurs boutique", meta: "Suivre les vendeurs" }, { href: "/panel/admin/store-categories", title: "Catégories boutique", meta: "Gérer la taxonomie" }, { href: "/store", title: "Boutique", meta: "Voir la vitrine publique" }]} railTitle="Remises produits" searchAction="/panel/admin/store-discounts" searchPlaceholder="Rechercher une remise">
    <StoreDiscountAdministrationWorkspace filters={filters} initial={initial} initialDiscount={discount} initialMode={mode}/>
  </DiscoveryShell>;
}
