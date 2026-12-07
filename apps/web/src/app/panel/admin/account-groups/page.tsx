import type { Metadata } from "next";

import { AccountGroupAdministrationWorkspace } from "@/components/identity/AccountGroupAdministrationWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { AccountGroupAdministrationError, getAdminAccountGroups, type AccountGroupFilters } from "@/lib/account-group-administration-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Groupes utilisateurs", robots: { index: false, follow: false } };

export default async function AccountGroupsPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams;
  const value = (key: string) => (Array.isArray(values[key]) ? values[key][0] : values[key] ?? "").trim();
  const filters: AccountGroupFilters = { search: value("search").slice(0, 160), status: ["", "active", "inactive"].includes(value("status")) ? value("status") : "", page: /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1 };
  let initial;
  try { initial = await getAdminAccountGroups(filters); }
  catch (error) {
    if (error instanceof AccountGroupAdministrationError && (error.status === 401 || error.status === 403)) initial = null;
    else throw error;
  }
  if (!initial) return <DiscoveryShell activeModule="account-groups-admin"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">La permission de gestion des groupes est nécessaire.</p></section></DiscoveryShell>;
  return <DiscoveryShell activeModule="account-groups-admin" railIcon="people" railItems={[{ href: "/panel/admin/accounts", title: "Comptes utilisateurs", meta: "Identités, états et rôles" }, { href: "/panel/admin/roles", title: "Rôles et permissions", meta: "Matrice d’autorisation" }, { href: "/panel/admin/enrollments", title: "Inscriptions", meta: "Accès aux formations" }]} railTitle="Administration des identités" searchAction="/panel/admin/account-groups" searchPlaceholder="Rechercher un groupe"><AccountGroupAdministrationWorkspace filters={filters} initial={initial} startCreate={value("mode") === "create"}/></DiscoveryShell>;
}
