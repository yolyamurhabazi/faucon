import type { Metadata } from "next";

import { PaymentReconciliationWorkspace, type PaymentReconciliationFilters } from "@/components/commerce/PaymentReconciliationWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { Icon } from "@/components/theme/Icon";
import { CommerceSessionError, getPaymentReconciliations } from "@/lib/commerce-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Rapprochement des paiements", robots: { index: false, follow: false } };

export default async function PaymentReconciliationPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams;
  const value = (key: string) => typeof values[key] === "string" ? values[key] : "";
  const rawProvider = value("provider").trim().toLowerCase();
  const filters: PaymentReconciliationFilters = {
    provider: /^(?:[a-z0-9][a-z0-9_-]{0,63})?$/.test(rawProvider) ? rawProvider : "",
    status: ["", "balanced", "review_required"].includes(value("status")) ? value("status") : "",
    page: /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1,
  };
  let initial;
  try {
    initial = await getPaymentReconciliations(filters);
  } catch (error) {
    if (error instanceof CommerceSessionError && error.status === 401) return <LoginRequired redirect="/panel/admin/payment-reconciliation" />;
    if (error instanceof CommerceSessionError && error.status === 403) return <DiscoveryShell activeModule="store"><section className="bg-white rounded-16 p-40 text-center"><Icon name="shield-tick" size={44} /><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="text-gray-500 mb-0">Votre compte ne possède pas l’autorisation de rapprocher les paiements.</p></section></DiscoveryShell>;
    throw error;
  }
  return <DiscoveryShell
    activeModule="store"
    railIcon="shield-security"
    railItems={[
      { href: "/panel/admin/financial-journal", title: "Journal financier", meta: "Contrôler les écritures publiées" },
      { href: "/panel/admin/payouts", title: "Reversements vendeurs", meta: "Contrôler les versements" },
      { href: "/panel/admin/offline-payments", title: "Paiements hors ligne", meta: "Contrôles et remboursements" },
      { href: "/panel/admin/discount-codes", title: "Codes promotionnels", meta: "Réductions et limites" },
    ]}
    railTitle="Contrôle financier"
    searchAction="/panel/admin/payment-reconciliation"
    searchPlaceholder="Prestataire"
  ><PaymentReconciliationWorkspace filters={filters} initial={initial} /></DiscoveryShell>;
}
