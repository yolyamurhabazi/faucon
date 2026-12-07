import type { Metadata } from "next";

import { JobCategoryAdministrationWorkspace } from "@/components/content/JobCategoryAdministrationWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { getJobCategoryAdministration, JobCategoryAdministrationError } from "@/lib/job-category-administration-api";

const identifier = /^(?:-?[1-9][0-9]{0,18}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/i;

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Catégories d’offres d’emploi", robots: { index: false, follow: false } };

export default async function JobCategoryAdministrationPage({ searchParams }: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const values = await searchParams;
  const value = (key: string) => (Array.isArray(values[key]) ? values[key][0] : values[key] ?? "").trim();
  const search = value("search").slice(0, 160);
  const page = /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1;
  const detailID = identifier.test(value("category")) ? value("category") : "";
  const mode = value("mode") === "create" ? "create" : "";
  let initial;
  try {
    initial = await getJobCategoryAdministration(search, page, detailID, mode);
  } catch (error) {
    if (error instanceof JobCategoryAdministrationError && (error.status === 401 || error.status === 403)) {
      return <DiscoveryShell activeModule="job-categories-admin"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">La permission d’administrer les catégories d’offres est nécessaire.</p></section></DiscoveryShell>;
    }
    throw error;
  }
  return <DiscoveryShell activeModule="job-categories-admin" railIcon="hierarchy" railItems={[
    { href: "/panel/admin/categories", title: "Catégories de cours", meta: "Gérer le catalogue" },
    { href: "/panel/admin/tags", title: "Étiquettes", meta: "Gérer les mots-clés" },
    { href: "/panel/admin/regions", title: "Régions", meta: "Gérer les zones" },
  ]} railTitle="Catégories d’offres" searchAction="/panel/admin/job-categories" searchPlaceholder="Rechercher une catégorie">
    <JobCategoryAdministrationWorkspace initial={initial}/>
  </DiscoveryShell>;
}
