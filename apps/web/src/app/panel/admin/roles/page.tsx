import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { RoleAdministrationWorkspace } from "@/components/identity/RoleAdministrationWorkspace";
import { Icon } from "@/components/theme/Icon";
import { getRoleAdministration, RoleAdministrationError } from "@/lib/role-administration-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Rôles et permissions", robots: { index: false, follow: false } };

export default async function RoleAdministrationPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams;
  const value = (key: string) => (Array.isArray(values[key]) ? values[key][0] : values[key] ?? "").trim();
  const search = value("search").slice(0, 160);
  const page = /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1;
  const mode = value("mode") === "create" ? "create" : "edit";
  const requestedRole = /^[0-9a-f-]{36}$/i.test(value("role")) ? value("role") : "";
  let initial;
  try { initial = await getRoleAdministration(search, page); }
  catch (error) {
    if (error instanceof RoleAdministrationError && (error.status === 401 || error.status === 403)) return <DiscoveryShell activeModule="roles-admin"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">La permission de consulter les rôles est nécessaire.</p></section></DiscoveryShell>;
    throw error;
  }
  return <DiscoveryShell activeModule="roles-admin" railIcon="shield-tick" railItems={[{ href: "/panel/admin/accounts", title: "Comptes utilisateurs", meta: "Gérer les identités et accès" }, { href: "/panel/admin/configuration", title: "Configuration", meta: "Identité visuelle et navigation" }, { href: "/panel/admin/operations", title: "État de la plateforme", meta: "Surveiller les services" }]} railTitle="Gouvernance des accès" searchAction="/panel/admin/roles" searchPlaceholder="Rechercher un rôle"><RoleAdministrationWorkspace initial={initial} initialMode={mode} initialRole={requestedRole} search={search}/></DiscoveryShell>;
}
