import type { Metadata } from "next";

import { PurchaseHistoryWorkspace, type PurchaseFilters } from "@/components/commerce/PurchaseHistoryWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { CommerceSessionError, getCommercePurchases } from "@/lib/commerce-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Mes achats", robots: { index: false, follow: false } };

export default async function PurchasesPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams; const value = (key: string) => typeof values[key] === "string" ? values[key] : "";
  const filters: PurchaseFilters = { status: ["", "active", "refunded"].includes(value("status")) ? value("status") : "", page: /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1 };
  let initial;
  try { initial = await getCommercePurchases(filters); }
  catch (error) {
    if (error instanceof CommerceSessionError && (error.status === 401 || error.status === 403)) return <LoginRequired redirect="/panel/purchases" />;
    throw error;
  }
  return <DiscoveryShell activeModule="store" railIcon="shopping-bag" railItems={[{ href: "/cart", title: "Mon panier", meta: "Cours à acheter" }, { href: "/panel/courses", title: "Mes cours", meta: "Accès pédagogiques" }, { href: "/panel/certificates/my-achievements", title: "Mes certificats", meta: "Preuves acquises" }]} railTitle="Mes finances"><PurchaseHistoryWorkspace filters={filters} initial={initial} /></DiscoveryShell>;
}
