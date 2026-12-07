import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { IPRestrictionAdministrationWorkspace } from "@/components/identity/IPRestrictionAdministrationWorkspace";
import { Icon } from "@/components/theme/Icon";
import { getAdminIPRestrictions, IPRestrictionError, type IPRestrictionFilters } from "@/lib/ip-restriction-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Restrictions d’accès", robots: { index: false, follow: false } };

export default async function IPRestrictionsPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams, value = (key: string) => (Array.isArray(values[key]) ? values[key][0] : values[key] ?? "").trim();
  const filters: IPRestrictionFilters = { search: value("search").slice(0, 160), type: ["", "full_ip", "ip_range", "country"].includes(value("type")) ? value("type") : "", status: ["", "active", "inactive"].includes(value("status")) ? value("status") : "", page: /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1 };
  let initial;
  try { initial = await getAdminIPRestrictions(filters); }
  catch (error) { if (error instanceof IPRestrictionError && (error.status === 401 || error.status === 403)) initial = null; else throw error; }
  if (!initial) return <DiscoveryShell activeModule="ip-restrictions-admin"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">La permission de gérer les restrictions réseau est nécessaire.</p></section></DiscoveryShell>;
  return <DiscoveryShell activeModule="ip-restrictions-admin" railIcon="shield-security" railItems={[{ href: "/panel/admin/accounts", title: "Comptes utilisateurs", meta: "Accès et rôles" }, { href: "/panel/admin/login-sessions", title: "Historique des connexions", meta: "Sessions et archives" }, { href: "/panel/admin/account-deletion-requests", title: "Suppressions de compte", meta: "Demandes et décisions" }]} railTitle="Sécurité des identités" searchAction="/panel/admin/ip-restrictions" searchPlaceholder="Rechercher une règle"><IPRestrictionAdministrationWorkspace filters={filters} initial={initial}/></DiscoveryShell>;
}
