import { StoreProductAdministrationWorkspace } from "@/components/content/StoreProductAdministrationWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { getStoreProductAdministration, StoreProductAdministrationError } from "@/lib/store-product-administration-api";

const sortValues = new Set(["created_at_asc", "created_at_desc", "updated_at_asc", "updated_at_desc",
  "price_asc", "price_desc", "sales_asc", "sales_desc", "income_asc", "income_desc", "inventory_asc", "inventory_desc"]);
const statusValues = new Set(["active", "pending", "draft", "inactive"]);
const identifier = /^(?:-?[1-9][0-9]{0,18}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/i;
const uuidOnly = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

// Les deux écrans — tous les produits et les produits maison — partagent la
// même fiche et les mêmes filtres, mais pas la même permission : la source
// avait deux routes et deux permissions, la cible les garde séparées.
export async function StoreProductAdministrationScreen({ searchParams, inHouse }: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
  inHouse: boolean;
}) {
  const values = await searchParams;
  const value = (key: string) => (Array.isArray(values[key]) ? values[key][0] : values[key] ?? "").trim();
  // `sort=has_discount` était un tri qui filtrait dans la source : on le
  // traduit vers le filtre qu'il était, pour ne rien perdre des anciens liens.
  const rawSort = value("sort");
  const filters = {
    search: value("search").slice(0, 160),
    category: identifier.test(value("category")) ? value("category") : "",
    status: statusValues.has(value("status")) ? value("status") : "",
    creator: uuidOnly.test(value("creator")) ? value("creator") : "",
    sort: sortValues.has(rawSort) ? rawSort : "",
    discounted: value("discounted") === "1" || rawSort === "has_discount" ? "1" : "",
  };
  const page = /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1;
  const detailID = identifier.test(value("product")) ? value("product") : "";
  const activeModule = inHouse ? "store-in-house-products-admin" : "store-products-admin";
  let initial;
  try {
    initial = await getStoreProductAdministration(filters, page, inHouse, detailID);
  } catch (error) {
    if (error instanceof StoreProductAdministrationError && (error.status === 401 || error.status === 403)) {
      return <DiscoveryShell activeModule={activeModule}><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">La permission d’administrer les produits de la boutique est nécessaire.</p></section></DiscoveryShell>;
    }
    throw error;
  }
  const basePath = inHouse ? "/panel/admin/store-products/in-house" : "/panel/admin/store-products";
  return <DiscoveryShell activeModule={activeModule} railIcon="shopping-bag" railItems={[
    { href: inHouse ? "/panel/admin/store-products" : "/panel/admin/store-products/in-house", title: inHouse ? "Tous les produits" : "Produits maison", meta: inHouse ? "Voir toute la boutique" : "Produits du personnel" },
    { href: "/panel/admin/store-discounts", title: "Remises produits", meta: "Gérer les promotions" },
    { href: "/panel/admin/store-sellers", title: "Vendeurs boutique", meta: "Suivre les vendeurs" },
  ]} railTitle={inHouse ? "Produits maison" : "Produits de la boutique"} searchAction={basePath} searchPlaceholder="Rechercher un produit">
    <StoreProductAdministrationWorkspace filters={filters} inHouse={inHouse} initial={initial}/>
  </DiscoveryShell>;
}
