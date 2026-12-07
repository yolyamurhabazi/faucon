import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { CourseFilterAdministrationWorkspace } from "@/components/learning/CourseFilterAdministrationWorkspace";
import { Icon } from "@/components/theme/Icon";
import { CourseFilterAdministrationError, getCourseFilterAdministration } from "@/lib/course-filter-administration-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Administration des filtres pédagogiques", robots: { index: false, follow: false } };

export default async function CourseFilterAdministrationPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams;
  const value = (key: string) => (Array.isArray(values[key]) ? values[key][0] : values[key] ?? "").trim();
  const search = value("search").slice(0, 160);
  const category = /^(?:-?[1-9][0-9]{0,18}|[0-9a-f-]{36})$/i.test(value("category")) ? value("category") : "";
  const page = /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1;
  const mode = value("mode") === "create" ? "create" : "edit";
  const requestedFilter = /^(?:-?[1-9][0-9]{0,18}|[0-9a-f-]{36})$/i.test(value("filter")) ? value("filter") : "";
  let initial;
  try { initial = await getCourseFilterAdministration(search, category, page); }
  catch (error) {
    if (error instanceof CourseFilterAdministrationError && (error.status === 401 || error.status === 403)) {
      return <DiscoveryShell activeModule="course-filters-admin"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">La permission d’administrer les filtres pédagogiques est nécessaire.</p></section></DiscoveryShell>;
    }
    throw error;
  }
  return <DiscoveryShell activeModule="course-filters-admin" railIcon="menu-1" railItems={[{ href: "/panel/admin/categories", title: "Catégories", meta: "Structurer les domaines pédagogiques" }, { href: "/classes", title: "Catalogue des cours", meta: "Vérifier les filtres disponibles" }, { href: "/panel/admin/configuration", title: "Configuration", meta: "Paramètres publics et pédagogiques" }]} railTitle="Filtres pédagogiques" searchAction="/panel/admin/course-filters" searchPlaceholder="Rechercher un filtre"><CourseFilterAdministrationWorkspace category={category} initial={initial} initialFilter={requestedFilter} initialMode={mode} search={search}/></DiscoveryShell>;
}
