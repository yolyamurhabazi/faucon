import type { Metadata } from "next";

import { DiscountCodeAdminWorkspace, type DiscountCodeAdminFilters } from "@/components/commerce/DiscountCodeAdminWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { Icon } from "@/components/theme/Icon";
import { CommerceSessionError, getDiscountCodeAdministration } from "@/lib/commerce-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Codes promotionnels", robots: { index: false, follow: false } };

export default async function DiscountCodesPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams; const value = (key: string) => typeof values[key] === "string" ? values[key] : "";
  const filters: DiscountCodeAdminFilters = {
    status: ["", "active", "inactive"].includes(value("status")) ? value("status") : "",
    search: value("search").slice(0, 160), page: /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1,
  };
  let initial;
  try { initial = await getDiscountCodeAdministration(filters); }
  catch (error) {
    if (error instanceof CommerceSessionError && error.status === 401) return <LoginRequired redirect="/panel/admin/discount-codes" />;
    if (error instanceof CommerceSessionError && error.status === 403) return <DiscoveryShell activeModule="store"><section className="bg-white rounded-16 p-40 text-center"><Icon name="shield-tick" size={44} /><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="text-gray-500 mb-0">Votre compte ne possède pas l’autorisation nécessaire pour gérer les promotions.</p></section></DiscoveryShell>;
    throw error;
  }
  return <DiscoveryShell activeModule="store" railIcon="discount-shape" railItems={[{ href: "/panel/admin/offline-payments", title: "Paiements hors ligne", meta: "Contrôles et remboursements" }, { href: "/panel/admin/financial-journal", title: "Journal financier", meta: "Débits et crédits" }, { href: "/panel/admin/enrollments", title: "Inscriptions", meta: "Accès pédagogiques" }]} railTitle="Commerce sécurisé" searchAction="/panel/admin/discount-codes" searchPlaceholder="Titre ou code"><DiscountCodeAdminWorkspace filters={filters} initial={initial} /></DiscoveryShell>;
}
