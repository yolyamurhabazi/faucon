import type { Metadata } from "next";

import { ProductFulfillmentWorkspace, type FulfillmentFilters } from "@/components/commerce/ProductFulfillmentWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { CommerceSessionError, getProductFulfillments } from "@/lib/commerce-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Livraisons produits", robots: { index: false, follow: false } };

export default async function ProductFulfillmentsPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams; const value = (key: string) => typeof values[key] === "string" ? values[key] : "";
  const filters: FulfillmentFilters = { status: ["", "pending", "processing", "shipped", "delivered"].includes(value("status")) ? value("status") : "", page: /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1 };
  let initial;
  try { initial = await getProductFulfillments(filters); }
  catch (error) {
    if (error instanceof CommerceSessionError && (error.status === 401 || error.status === 403)) return <LoginRequired redirect="/panel/products/fulfillments"/>;
    throw error;
  }
  return <DiscoveryShell activeModule="store" railIcon="shopping-bag" railItems={[{ href: "/panel/products", title: "Mes produits", meta: "Catalogue vendeur" }, { href: "/products", title: "Boutique publique", meta: "Voir le catalogue" }, { href: "/panel/purchases", title: "Mes achats", meta: "Historique personnel" }]} railTitle="Espace vendeur"><ProductFulfillmentWorkspace filters={filters} initial={initial} key={`${filters.status}:${filters.page}`}/></DiscoveryShell>;
}
