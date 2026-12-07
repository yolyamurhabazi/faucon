import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { AccountDeletionAdministrationWorkspace } from "@/components/identity/AccountDeletionAdministrationWorkspace";
import { Icon } from "@/components/theme/Icon";
import { AccountDeletionError, getAdminAccountDeletionRequests, type AccountDeletionFilters } from "@/lib/account-deletion-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Demandes de suppression", robots: { index: false, follow: false } };

export default async function AccountDeletionRequestsPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams;
  const value = (key: string) => (Array.isArray(values[key]) ? values[key][0] : values[key] ?? "").trim();
  const filters: AccountDeletionFilters = { search: value("search").slice(0, 160), status: ["", "pending", "approved", "rejected", "canceled"].includes(value("status")) ? value("status") : "", from: /^\d{4}-\d{2}-\d{2}$/.test(value("from")) ? value("from") : "", to: /^\d{4}-\d{2}-\d{2}$/.test(value("to")) ? value("to") : "", page: /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1 };
  let initial;
  try { initial = await getAdminAccountDeletionRequests(filters); }
  catch (error) { if (error instanceof AccountDeletionError && (error.status === 401 || error.status === 403)) initial = null; else throw error; }
  if (!initial) return <DiscoveryShell activeModule="account-deletion-admin"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">La permission de traiter les suppressions de compte est nécessaire.</p></section></DiscoveryShell>;
  return <DiscoveryShell activeModule="account-deletion-admin" railIcon="shield-security" railItems={[{ href: "/panel/admin/accounts", title: "Comptes utilisateurs", meta: "Accès et rôles" }, { href: "/panel/admin/login-sessions", title: "Historique des connexions", meta: "Sessions et archives" }, { href: "/panel/admin/operations", title: "Santé des opérations", meta: "Audit et files" }]} railTitle="Sécurité des identités" searchAction="/panel/admin/account-deletion-requests" searchPlaceholder="Rechercher un compte"><AccountDeletionAdministrationWorkspace filters={filters} initial={initial}/></DiscoveryShell>;
}
