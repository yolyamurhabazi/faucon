import type { Metadata } from "next";

import { AccountAdministrationWorkspace } from "@/components/identity/AccountAdministrationWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { AccountAdministrationError, getAdminAccounts, type AccountAdministrationFilters } from "@/lib/account-administration-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Comptes utilisateurs", robots: { index: false, follow: false } };

export default async function AccountAdministrationPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams;
  const value = (key: string) => (Array.isArray(values[key]) ? values[key][0] : values[key] ?? "").trim();
  const filters: AccountAdministrationFilters = {
    search: value("search").slice(0, 160),
    status: ["", "active", "pending", "inactive"].includes(value("status")) ? value("status") : "",
    role: value("role") === "" || /^[a-z][a-z0-9_]{2,63}$/.test(value("role")) ? value("role") : "",
    verification: ["", "verified", "unverified"].includes(value("verification")) ? value("verification") : "",
    access: ["", "allowed", "blocked"].includes(value("access")) ? value("access") : "",
    suspension: ["", "none", "scheduled", "active", "expired"].includes(value("suspension")) ? value("suspension") : "",
    page: /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1,
  };
  const selectedID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(value("account")) ? value("account") : "";
  let initial;
  try { initial = await getAdminAccounts(filters, selectedID); }
  catch (error) {
    if (error instanceof AccountAdministrationError && (error.status === 401 || error.status === 403)) return <DiscoveryShell activeModule="accounts-admin"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">Les permissions de consultation des utilisateurs sont nécessaires.</p></section></DiscoveryShell>;
    throw error;
  }
  return <DiscoveryShell activeModule="accounts-admin" railIcon="people" railItems={[{ href: "/panel/admin/enrollments", title: "Inscriptions", meta: "Gérer l’accès aux formations" }, { href: "/panel/admin/contact-messages", title: "Messages de contact", meta: "Répondre aux utilisateurs" }, { href: "/panel/admin/operations", title: "État de la plateforme", meta: "Surveiller les services" }]} railTitle="Administration utilisateurs" searchAction="/panel/admin/accounts" searchPlaceholder="Rechercher un compte"><AccountAdministrationWorkspace filters={filters} initial={initial} startCreate={value("mode") === "create"}/></DiscoveryShell>;
}
