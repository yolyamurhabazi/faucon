import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { CategoryAdministrationWorkspace } from "@/components/learning/CategoryAdministrationWorkspace";
import { Icon } from "@/components/theme/Icon";
import { CategoryAdministrationError, getCategoryAdministration } from "@/lib/category-administration-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Administration des catégories", robots: { index: false, follow: false } };

export default async function CategoryAdministrationPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams;
  const value = (key: string) => (Array.isArray(values[key]) ? values[key][0] : values[key] ?? "").trim();
  const search = value("search").slice(0, 160);
  const enabled = new Set(["true", "false"]).has(value("enabled")) ? value("enabled") as "true" | "false" : "";
  const page = /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1;
  const mode = value("mode") === "create" ? "create" : "edit";
  const requestedCategory = /^(?:-?[1-9][0-9]{0,18}|[0-9a-f-]{36})$/i.test(value("category")) ? value("category") : "";
  let initial;
  try { initial = await getCategoryAdministration(search, enabled, page); }
  catch (error) {
    if (error instanceof CategoryAdministrationError && (error.status === 401 || error.status === 403)) {
      return <DiscoveryShell activeModule="categories-admin"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">La permission d’administrer les catégories pédagogiques est nécessaire.</p></section></DiscoveryShell>;
    }
    throw error;
  }
  return <DiscoveryShell activeModule="categories-admin" railIcon="category-2" railItems={[{ href: "/panel/admin/configuration", title: "Configuration", meta: "Paramètres publics et pédagogiques" }, { href: "/classes", title: "Catalogue des cours", meta: "Vérifier les catégories visibles" }, { href: "/panel/admin/product-badges", title: "Badges de contenu", meta: "Mettre en avant les parcours" }]} railTitle="Structure pédagogique" searchAction="/panel/admin/categories" searchPlaceholder="Rechercher une catégorie"><CategoryAdministrationWorkspace enabled={enabled} initial={initial} initialCategory={requestedCategory} initialMode={mode} search={search}/></DiscoveryShell>;
}
