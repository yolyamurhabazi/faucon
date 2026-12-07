import type { Metadata } from "next";

import { PayoutAdminWorkspace, type PayoutAdminFilters } from "@/components/commerce/PayoutAdminWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { Icon } from "@/components/theme/Icon";
import { CommerceSessionError, getPayoutAdministration } from "@/lib/commerce-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Reversements vendeurs", robots: { index: false, follow: false } };

export default async function PayoutAdministrationPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams;
  const value = (key: string) => typeof values[key] === "string" ? values[key] : "";
  const rawCurrency = value("currency").trim().toUpperCase(), rawSearch = value("search").trim();
  const filters: PayoutAdminFilters = { status: ["", "requested", "completed", "rejected"].includes(value("status")) ? value("status") : "", currency: /^(?:[A-Z]{3})?$/.test(rawCurrency) ? rawCurrency : "", search: rawSearch.length <= 160 && !/[\r\n\0]/.test(rawSearch) ? rawSearch : "", page: /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1 };
  let initial;
  try { initial = await getPayoutAdministration(filters); }
  catch (error) {
    if (error instanceof CommerceSessionError && error.status === 401) return <LoginRequired redirect="/panel/admin/payouts" />;
    if (error instanceof CommerceSessionError && error.status === 403) return <DiscoveryShell activeModule="store"><section className="bg-white rounded-16 p-40 text-center"><Icon name="shield-tick" size={44} /><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="text-gray-500 mb-0">Votre compte ne possède pas l’autorisation de contrôler les reversements.</p></section></DiscoveryShell>;
    throw error;
  }
  return <DiscoveryShell activeModule="store" railIcon="shield-security" railItems={[{ href: "/panel/admin/financial-journal", title: "Journal financier", meta: "Écritures en partie double" }, { href: "/panel/admin/payment-reconciliation", title: "Rapprochement", meta: "Comparer les relevés" }, { href: "/panel/admin/offline-payments", title: "Paiements hors ligne", meta: "Contrôles et remboursements" }, { href: "/panel/admin/discount-codes", title: "Codes promotionnels", meta: "Réductions et limites" }]} railTitle="Contrôle financier" searchAction="/panel/admin/payouts" searchPlaceholder="Vendeur ou destination"><PayoutAdminWorkspace filters={filters} initial={initial} /></DiscoveryShell>;
}
