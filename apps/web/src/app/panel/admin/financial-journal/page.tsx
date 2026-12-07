import type { Metadata } from "next";

import { FinancialJournalWorkspace, type FinancialJournalFilters } from "@/components/commerce/FinancialJournalWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { Icon } from "@/components/theme/Icon";
import { CommerceSessionError, getFinancialJournal } from "@/lib/commerce-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Journal financier", robots: { index: false, follow: false } };

export default async function FinancialJournalPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams; const value = (key: string) => typeof values[key] === "string" ? values[key] : "";
  const rawCurrency = value("currency").toUpperCase();
  const filters: FinancialJournalFilters = { currency: /^(?:[A-Z]{3})?$/.test(rawCurrency) ? rawCurrency : "", eventType: ["", "payment_captured", "refund_completed", "payout_completed"].includes(value("event_type")) ? value("event_type") : "", search: value("search").slice(0, 128), page: /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1 };
  let initial;
  try { initial = await getFinancialJournal(filters); }
  catch (error) {
    if (error instanceof CommerceSessionError && error.status === 401) return <LoginRequired redirect="/panel/admin/financial-journal" />;
    if (error instanceof CommerceSessionError && error.status === 403) return <DiscoveryShell activeModule="store"><section className="bg-white rounded-16 p-40 text-center"><Icon name="shield-tick" size={44} /><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="text-gray-500 mb-0">Votre compte ne possède pas l’autorisation de consulter le journal financier.</p></section></DiscoveryShell>;
    throw error;
  }
  return <DiscoveryShell activeModule="store" railIcon="shield-tick" railItems={[{ href: "/panel/admin/payouts", title: "Reversements vendeurs", meta: "Contrôler les versements" }, { href: "/panel/admin/payment-reconciliation", title: "Rapprochement", meta: "Comparer relevés et paiements" }, { href: "/panel/admin/offline-payments", title: "Paiements hors ligne", meta: "Contrôles et remboursements" }, { href: "/panel/admin/enrollments", title: "Inscriptions", meta: "Accès pédagogiques" }, { href: "/panel/purchases", title: "Vue acheteur", meta: "Historique personnel" }]} railTitle="Finance sécurisée" searchAction="/panel/admin/financial-journal" searchPlaceholder="Commande ou transaction"><FinancialJournalWorkspace filters={filters} initial={initial} /></DiscoveryShell>;
}
