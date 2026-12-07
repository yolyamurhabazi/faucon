import type { Metadata } from "next";

import { TaxAdminWorkspace, type TaxAdminFilters } from "@/components/commerce/TaxAdminWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { Icon } from "@/components/theme/Icon";
import { CommerceSessionError, getTaxAdministration } from "@/lib/commerce-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Taxes et reçus", robots: { index: false, follow: false } };

export default async function TaxAdministrationPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams, value = (key: string) => typeof values[key] === "string" ? values[key] : "";
  const today = new Date(), defaultEnd = isoDate(today), defaultStart = isoDate(new Date(today.getTime() - 30 * 86_400_000));
  const startDate = validDate(value("start")) ? value("start") : defaultStart, endDate = validDate(value("end")) ? value("end") : defaultEnd;
  const filters: TaxAdminFilters = {
    country: /^[A-Za-z]{2}$/.test(value("country")) ? value("country").toUpperCase() : "",
    taxClass: ["", "course", "bundle", "event_ticket", "digital_product", "physical_product"].includes(value("tax_class")) ? value("tax_class") : "",
    status: ["", "active", "inactive"].includes(value("status")) ? value("status") : "",
    currency: /^[A-Za-z]{3}$/.test(value("currency")) ? value("currency").toUpperCase() : "USD",
    startDate, endDate, page: /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1,
  };
  const start = new Date(`${filters.startDate}T00:00:00.000Z`), inclusiveEnd = new Date(`${filters.endDate}T00:00:00.000Z`);
  const validRange = Number.isFinite(start.getTime()) && Number.isFinite(inclusiveEnd.getTime()) && inclusiveEnd >= start && inclusiveEnd.getTime() - start.getTime() <= 369 * 86_400_000;
  if (!validRange) { filters.startDate = defaultStart; filters.endDate = defaultEnd; }
  const reportStart = new Date(`${filters.startDate}T00:00:00.000Z`).toISOString(), reportEnd = new Date(new Date(`${filters.endDate}T00:00:00.000Z`).getTime() + 86_400_000).toISOString();
  let initial;
  try { initial = await getTaxAdministration({ country: filters.country, taxClass: filters.taxClass, status: filters.status, currency: filters.currency, start: reportStart, end: reportEnd, page: filters.page }); }
  catch (error) {
    if (error instanceof CommerceSessionError && error.status === 401) return <LoginRequired redirect="/panel/admin/tax" />;
    if (error instanceof CommerceSessionError && error.status === 403) return <DiscoveryShell activeModule="store"><section className="bg-white rounded-16 p-40 text-center"><Icon name="shield-tick" size={44} /><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="text-gray-500 mb-0">Votre compte ne possède pas l’autorisation financière nécessaire.</p></section></DiscoveryShell>;
    throw error;
  }
  return <DiscoveryShell activeModule="store" railIcon="receipt-item" railItems={[{ href: "/panel/admin/financial-journal", title: "Journal financier", meta: "Écritures en partie double" }, { href: "/panel/admin/payment-reconciliation", title: "Rapprochement", meta: "Comparer les relevés" }, { href: "/panel/admin/discount-codes", title: "Codes promotionnels", meta: "Réductions contrôlées" }]} railTitle="Contrôle fiscal" searchAction="/panel/admin/tax" searchPlaceholder="Pays fiscal"><TaxAdminWorkspace filters={filters} initial={initial} /></DiscoveryShell>;
}

function validDate(value: string) { return /^\d{4}-\d{2}-\d{2}$/.test(value) && Number.isFinite(Date.parse(`${value}T00:00:00.000Z`)); }
function isoDate(value: Date) { return value.toISOString().slice(0, 10); }
