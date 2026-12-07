import type { Metadata } from "next";

import { SellerPayoutWorkspace, type SellerPayoutFilters } from "@/components/commerce/SellerPayoutWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { Icon } from "@/components/theme/Icon";
import { CommerceSessionError, getSellerPayouts } from "@/lib/commerce-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Mes reversements", robots: { index: false, follow: false } };

export default async function SellerPayoutsPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams;
  const value = (key: string) => typeof values[key] === "string" ? values[key] : "";
  const rawCurrency = value("currency").trim().toUpperCase();
  const filters: SellerPayoutFilters = { status: ["", "requested", "completed", "rejected"].includes(value("status")) ? value("status") : "", currency: /^[A-Z]{3}$/.test(rawCurrency) ? rawCurrency : "USD", page: /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1 };
  let initial;
  try { initial = await getSellerPayouts(filters); }
  catch (error) {
    if (error instanceof CommerceSessionError && error.status === 401) return <LoginRequired redirect="/panel/financial/payouts" />;
    if (error instanceof CommerceSessionError && error.status === 403) return <DiscoveryShell activeModule="store"><section className="bg-white rounded-16 p-40 text-center"><Icon name="shield-tick" size={44} /><h1 className="font-24 mt-12">Accès vendeur requis</h1><p className="text-gray-500 mb-0">Votre compte ne possède pas encore l’autorisation de demander un reversement.</p></section></DiscoveryShell>;
    throw error;
  }
  return <DiscoveryShell activeModule="store" railIcon="card" railItems={[{ href: "/panel/purchases", title: "Mes achats", meta: "Historique acheteur" }, { href: "/panel/products", title: "Mes produits", meta: "Catalogue vendeur" }, { href: "/panel/freelance", title: "Espace freelance", meta: "Missions et contrats" }, { href: "/panel/professional", title: "Tableau professionnel", meta: "Activité et progression" }]} railTitle="Finance vendeur"><SellerPayoutWorkspace filters={filters} initial={initial} /></DiscoveryShell>;
}
