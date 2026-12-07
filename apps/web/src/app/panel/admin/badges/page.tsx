import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { BadgeAdministrationWorkspace } from "@/components/identity/BadgeAdministrationWorkspace";
import { Icon } from "@/components/theme/Icon";
import { BadgeAdministrationError, getBadgeAdministration } from "@/lib/badge-administration-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Badges et seuils", robots: { index: false, follow: false } };

export default async function BadgeAdministrationPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams; const value = (key: string) => (Array.isArray(values[key]) ? values[key][0] : values[key] ?? "").trim();
  const search = value("search").slice(0, 160); const type = value("type"); const page = /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1;
  const mode = value("mode") === "create" ? "create" : "edit"; const requestedBadge = /^[0-9a-f-]{36}$/i.test(value("badge")) ? value("badge") : "";
  let initial;
  try { initial = await getBadgeAdministration(search, type, page); }
  catch (error) {
    if (error instanceof BadgeAdministrationError && (error.status === 401 || error.status === 403)) return <DiscoveryShell activeModule="badges-admin"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">La permission de consulter les badges est nécessaire.</p></section></DiscoveryShell>;
    throw error;
  }
  return <DiscoveryShell activeModule="badges-admin" railIcon="award" railItems={[{ href: "/panel/admin/accounts", title: "Comptes utilisateurs", meta: "Gérer les identités et accès" }, { href: "/panel/admin/roles", title: "Rôles et permissions", meta: "Contrôler les autorisations" }, { href: "/panel/admin/instructor-applications", title: "Candidatures formateur", meta: "Modérer les demandes" }]} railTitle="Reconnaissance et preuves" searchAction="/panel/admin/badges" searchPlaceholder="Rechercher un badge"><BadgeAdministrationWorkspace initial={initial} initialBadge={requestedBadge} initialMode={mode} search={search} type={type}/></DiscoveryShell>;
}
