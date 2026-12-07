import type { Metadata } from "next";

import { OfflinePaymentAdminWorkspace, type OfflinePaymentAdminFilters } from "@/components/commerce/OfflinePaymentAdminWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { Icon } from "@/components/theme/Icon";
import { CommerceSessionError, getOfflinePaymentAdministration } from "@/lib/commerce-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Paiements hors ligne", robots: { index: false, follow: false } };

export default async function OfflinePaymentsPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams; const value = (key: string) => typeof values[key] === "string" ? values[key] : "";
  const filters: OfflinePaymentAdminFilters = {
    status: ["", "submitted", "approved", "rejected", "refunded"].includes(value("status")) ? value("status") : "",
    search: value("search").slice(0, 255), page: /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1,
  };
  let initial;
  try { initial = await getOfflinePaymentAdministration(filters); }
  catch (error) {
    if (error instanceof CommerceSessionError && error.status === 401) return <LoginRequired redirect="/panel/admin/offline-payments" />;
    if (error instanceof CommerceSessionError && error.status === 403) return <DiscoveryShell activeModule="store"><section className="bg-white rounded-16 p-40 text-center"><Icon name="shield-tick" size={44} /><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="text-gray-500 mb-0">Votre compte ne possède pas l’autorisation nécessaire pour contrôler les paiements.</p></section></DiscoveryShell>;
    throw error;
  }
  return <DiscoveryShell activeModule="store" railIcon="shield-tick" railItems={[{ href: "/panel/admin/enrollments", title: "Inscriptions", meta: "Contrôler les accès" }, { href: "/cart", title: "Panier public", meta: "Parcours d’achat" }, { href: "/panel/courses", title: "Cours", meta: "Accès pédagogiques" }]} railTitle="Finance sécurisée" searchAction="/panel/admin/offline-payments" searchPlaceholder="Commande ou payeur"><OfflinePaymentAdminWorkspace filters={filters} initial={initial} /></DiscoveryShell>;
}
