import type { ReactNode } from "react";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { getBundleCatalog } from "@/lib/bundle-api";

export default async function BundlesLayout({ children }: Readonly<{ children: ReactNode }>) {
  const catalog = await getBundleCatalog({ sort: "newest", per_page: "4" });
  const railItems = catalog.bundles.slice(0, 4).map((bundle) => ({
    href: `/bundles/${bundle.slug}`,
    title: bundle.title,
    meta: `${bundle.metrics.courses} cours · ${bundle.teacher.display_name}`,
  }));

  return <>
    <link rel="stylesheet" href="/assets/design_1/css/parts/courses_lists.min.css" />
    <DiscoveryShell activeModule="bundles" railIcon="category-2" railItems={railItems} railTitle="Packs recommandés" searchAction="/bundles" searchPlaceholder="Rechercher un pack">
      {children}
    </DiscoveryShell>
  </>;
}
