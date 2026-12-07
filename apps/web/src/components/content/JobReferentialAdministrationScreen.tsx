import { JobReferentialAdministrationWorkspace } from "@/components/content/JobReferentialAdministrationWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import {
  getJobReferentialAdministration,
  JobReferentialAdministrationError,
  type JobReferentialSlug,
} from "@/lib/job-referential-administration-api";

const identifier = /^(?:-?[1-9][0-9]{0,18}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/i;

const screens = {
  "employment-types": {
    module: "job-employment-types-admin",
    title: "Types de contrat",
    basePath: "/panel/admin/job-employment-types",
    permission: "la permission d’administrer les types de contrat",
    other: { href: "/panel/admin/job-experience-levels", title: "Niveaux d’expérience", meta: "Gérer le référentiel jumeau" },
  },
  "experience-levels": {
    module: "job-experience-levels-admin",
    title: "Niveaux d’expérience",
    basePath: "/panel/admin/job-experience-levels",
    permission: "la permission d’administrer les niveaux d’expérience",
    other: { href: "/panel/admin/job-employment-types", title: "Types de contrat", meta: "Gérer le référentiel jumeau" },
  },
} as const;

// Les deux référentiels partagent cet écran, et rien d'autre : chaque page a
// sa route, son module de navigation et sa permission côté API.
export async function JobReferentialAdministrationScreen({ slug, searchParams }: {
  slug: JobReferentialSlug;
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const screen = screens[slug];
  const values = await searchParams;
  const value = (key: string) => (Array.isArray(values[key]) ? values[key][0] : values[key] ?? "").trim();
  const search = value("search").slice(0, 160);
  const page = /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1;
  const detailID = identifier.test(value("entry")) ? value("entry") : "";
  const mode = value("mode") === "create" ? "create" : "";
  let initial;
  try {
    initial = await getJobReferentialAdministration(slug, search, page, detailID, mode);
  } catch (error) {
    if (error instanceof JobReferentialAdministrationError && (error.status === 401 || error.status === 403)) {
      return <DiscoveryShell activeModule={screen.module}><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">{screen.permission.charAt(0).toUpperCase() + screen.permission.slice(1)} est nécessaire.</p></section></DiscoveryShell>;
    }
    throw error;
  }
  return <DiscoveryShell activeModule={screen.module} railIcon="briefcase" railItems={[
    screen.other,
    { href: "/panel/admin/job-categories", title: "Catégories d’offres", meta: "Gérer l’arbre des métiers" },
    { href: "/jobs", title: "Offres d’emploi", meta: "Voir la vitrine publique" },
  ]} railTitle={screen.title} searchAction={screen.basePath} searchPlaceholder="Rechercher une entrée">
    <JobReferentialAdministrationWorkspace initial={initial}/>
  </DiscoveryShell>;
}
