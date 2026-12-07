import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { RegionAdministrationWorkspace } from "@/components/platform/RegionAdministrationWorkspace";
import { Icon } from "@/components/theme/Icon";
import { getRegionAdministration, RegionAdministrationError, type RegionKind } from "@/lib/region-administration-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Administration géographique", robots: { index: false, follow: false } };

export default async function RegionAdministrationPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams;
  const value = (key: string) => (Array.isArray(values[key]) ? values[key][0] : values[key] ?? "").trim();
  const candidate = value("type");
  const kind = (new Set(["countries", "provinces", "cities", "districts"]).has(candidate) ? candidate : "countries") as RegionKind;
  const search = value("search").slice(0, 160);
  const page = /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1;
  const mode = value("mode") === "create" ? "create" : "edit";
  const requestedRegion = /^(?:[1-9][0-9]{0,18}|[0-9a-f-]{36})$/i.test(value("region")) ? value("region") : "";
  let initial;
  try { initial = await getRegionAdministration(kind, search, page); }
  catch (error) {
    if (error instanceof RegionAdministrationError && (error.status === 401 || error.status === 403)) {
      return <DiscoveryShell activeModule="regions-admin"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">La permission correspondant à cette section géographique est nécessaire.</p></section></DiscoveryShell>;
    }
    throw error;
  }
  return <DiscoveryShell activeModule="regions-admin" railIcon="location" railItems={[{ href: "/panel/admin/configuration", title: "Configuration", meta: "Paramètres publics et internationaux" }, { href: "/panel/admin/ip-restrictions", title: "Restrictions géographiques", meta: "Contrôler les règles par pays" }, { href: "/instructors", title: "Annuaire des formateurs", meta: "Vérifier les filtres géographiques" }]} railTitle="Cohérence territoriale" searchAction="/panel/admin/regions" searchPlaceholder="Rechercher une région"><RegionAdministrationWorkspace initial={initial} initialMode={mode} initialRegion={requestedRegion} kind={kind} search={search}/></DiscoveryShell>;
}
