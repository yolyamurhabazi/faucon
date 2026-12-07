import type { Metadata } from "next";

import { TagAdministrationWorkspace } from "@/components/content/TagAdministrationWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { getTagAdministration, TagAdministrationError } from "@/lib/tag-administration-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Administration des tags", robots: { index: false, follow: false } };

export default async function TagAdministrationPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams;
  const value = (key: string) => (Array.isArray(values[key]) ? values[key][0] : values[key] ?? "").trim();
  const search = value("search").slice(0, 160);
  const page = /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1;
  const mode = value("mode") === "create" ? "create" : "edit";
  const requestedTag = /^(?:-?[1-9][0-9]{0,18}|[0-9a-f-]{36})$/i.test(value("tag")) ? value("tag") : "";
  let initial;
  try { initial = await getTagAdministration(search, page); }
  catch (error) {
    if (error instanceof TagAdministrationError && (error.status === 401 || error.status === 403)) {
      return <DiscoveryShell activeModule="tags-admin"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">La permission d’administrer les tags de contenu est nécessaire.</p></section></DiscoveryShell>;
    }
    throw error;
  }
  return <DiscoveryShell activeModule="tags-admin" railIcon="ticket" railItems={[{ href: "/panel/admin/categories", title: "Catégories", meta: "Structurer les domaines pédagogiques" }, { href: "/panel/admin/course-filters", title: "Filtres", meta: "Administrer les options de découverte" }, { href: "/classes", title: "Catalogue des cours", meta: "Vérifier les contenus associés" }]} railTitle="Tags de contenu" searchAction="/panel/admin/tags" searchPlaceholder="Rechercher un tag"><TagAdministrationWorkspace initial={initial} initialMode={mode} initialTag={requestedTag} search={search}/></DiscoveryShell>;
}
