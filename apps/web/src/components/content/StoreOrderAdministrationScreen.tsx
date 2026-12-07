import { StoreOrderAdministrationWorkspace } from "@/components/content/StoreOrderAdministrationWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { getStoreOrderAdministration, StoreOrderAdministrationError } from "@/lib/store-order-administration-api";

const statusValues = new Set(["active", "refunded"]);
const deliveryValues = new Set(["available", "pending", "processing", "shipped", "delivered", "refunded", "cancelled"]);
const sortValues = new Set(["sold_at_asc", "sold_at_desc", "amount_asc", "amount_desc"]);
const uuidOnly = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const dateOnly = /^[0-9]{4}-[0-9]{2}-[0-9]{2}$/;

// Les deux écrans — toutes les commandes et les commandes maison — partagent
// la même liste, mais pas la même permission : la source avait deux routes et
// deux permissions, la cible les garde séparées.
export async function StoreOrderAdministrationScreen({ searchParams, inHouse }: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
  inHouse: boolean;
}) {
  const values = await searchParams;
  const value = (key: string) => (Array.isArray(values[key]) ? values[key][0] : values[key] ?? "").trim();
  const filters = {
    search: value("search").slice(0, 160),
    status: statusValues.has(value("status")) ? value("status") : "",
    delivery: deliveryValues.has(value("delivery")) ? value("delivery") : "",
    seller: uuidOnly.test(value("seller")) ? value("seller") : "",
    sort: sortValues.has(value("sort")) ? value("sort") : "",
    from: dateOnly.test(value("from")) ? value("from") : "",
    to: dateOnly.test(value("to")) ? value("to") : "",
  };
  const page = /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1;
  const activeModule = inHouse ? "store-in-house-orders-admin" : "store-orders-admin";
  let initial;
  try {
    initial = await getStoreOrderAdministration(filters, page, inHouse);
  } catch (error) {
    if (error instanceof StoreOrderAdministrationError && (error.status === 401 || error.status === 403)) {
      return <DiscoveryShell activeModule={activeModule}><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">La permission d’administrer les commandes de la boutique est nécessaire.</p></section></DiscoveryShell>;
    }
    throw error;
  }
  const basePath = inHouse ? "/panel/admin/store-orders/in-house" : "/panel/admin/store-orders";
  return <DiscoveryShell activeModule={activeModule} railIcon="receipt-item" railItems={[
    { href: inHouse ? "/panel/admin/store-orders" : "/panel/admin/store-orders/in-house", title: inHouse ? "Toutes les commandes" : "Commandes maison", meta: inHouse ? "Voir toute la boutique" : "Ventes du personnel" },
    { href: "/panel/admin/store-products", title: "Produits boutique", meta: "Gérer le catalogue" },
    { href: "/panel/admin/store-sellers", title: "Vendeurs boutique", meta: "Suivre les vendeurs" },
  ]} railTitle={inHouse ? "Commandes maison" : "Commandes de la boutique"} searchAction={basePath} searchPlaceholder="Rechercher une commande">
    <StoreOrderAdministrationWorkspace filters={filters} inHouse={inHouse} initial={initial}/>
  </DiscoveryShell>;
}
