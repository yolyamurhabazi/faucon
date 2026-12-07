import type { Metadata } from "next";

import { ProductBadgeAdministrationWorkspace } from "@/components/commerce/ProductBadgeAdministrationWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { ProductBadgeAdministrationError, getProductBadgeAdministration } from "@/lib/product-badge-administration-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Badges produits", robots: { index: false, follow: false } };

export default async function ProductBadgeAdministrationPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams;
  const value = (key: string) => (Array.isArray(values[key]) ? values[key][0] : values[key] ?? "").trim();
  const search = value("search").slice(0, 160);
  const enabled = new Set(["true", "false"]).has(value("enabled")) ? value("enabled") : "";
  const page = /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1;
  const mode = value("mode") === "create" ? "create" : "edit";
  const requestedBadge = /^[0-9a-f-]{36}$/i.test(value("badge")) ? value("badge") : "";
  let initial;
  try { initial = await getProductBadgeAdministration(search, enabled, page); }
  catch (error) {
    if (error instanceof ProductBadgeAdministrationError && (error.status === 401 || error.status === 403)) {
      return <DiscoveryShell activeModule="product-badges-admin"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">La permission de consulter les badges produits est nécessaire.</p></section></DiscoveryShell>;
    }
    throw error;
  }
  return <DiscoveryShell activeModule="product-badges-admin" railIcon="ticket" railItems={[{ href: "/panel/admin/badges", title: "Badges et seuils", meta: "Reconnaissance des utilisateurs" }, { href: "/panel/admin/products/moderation", title: "Modération boutique", meta: "Contrôler les produits" }, { href: "/panel/admin/configuration", title: "Configuration", meta: "Piloter les modules" }]} railTitle="Catalogue et visibilité" searchAction="/panel/admin/product-badges" searchPlaceholder="Rechercher un badge produit"><ProductBadgeAdministrationWorkspace enabled={enabled} initial={initial} initialBadge={requestedBadge} initialMode={mode} search={search}/></DiscoveryShell>;
}
