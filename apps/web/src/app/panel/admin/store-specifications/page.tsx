import type { Metadata } from "next";

import { StoreSpecificationAdministrationWorkspace } from "@/components/content/StoreSpecificationAdministrationWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { getStoreSpecificationAdministration, StoreSpecificationAdministrationError } from "@/lib/store-specification-administration-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Administration des spécifications boutique", robots: { index: false, follow: false } };

export default async function StoreSpecificationAdministrationPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams;
  const value = (key: string) => (Array.isArray(values[key]) ? values[key][0] : values[key] ?? "").trim();
  const search = value("search").slice(0, 160);
  const page = /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1;
  const mode = value("mode") === "create" ? "create" : "edit";
  const identifier = /^(?:-?[1-9][0-9]{0,18}|[0-9a-f-]{36})$/i;
  const category = identifier.test(value("category")) ? value("category") : "";
  const inputType = value("input_type") === "textarea" || value("input_type") === "multi_value" ? value("input_type") : "";
  const requested = identifier.test(value("specification")) ? value("specification") : "";
  let initial;
  try {
    initial = await getStoreSpecificationAdministration(search, category, inputType, page);
  } catch (error) {
    if (error instanceof StoreSpecificationAdministrationError && (error.status === 401 || error.status === 403)) {
      return <DiscoveryShell activeModule="store-specifications-admin"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">La permission d’administrer les spécifications boutique est nécessaire.</p></section></DiscoveryShell>;
    }
    throw error;
  }
  return <DiscoveryShell activeModule="store-specifications-admin" railIcon="task-square" railItems={[{ href: "/panel/admin/store-categories", title: "Catégories boutique", meta: "Gérer la taxonomie" }, { href: "/panel/admin/store-filters", title: "Filtres boutique", meta: "Affiner la recherche" }, { href: "/store", title: "Boutique", meta: "Voir la vitrine publique" }]} railTitle="Fiches techniques" searchAction="/panel/admin/store-specifications" searchPlaceholder="Rechercher une spécification">
    <StoreSpecificationAdministrationWorkspace category={category} initial={initial} initialMode={mode} initialSpecification={requested} inputType={inputType} search={search}/>
  </DiscoveryShell>;
}
