import type { ReactNode } from "react";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { getResearchCatalog } from "@/lib/research-api";

export default async function ResearchLayout({ children }: Readonly<{ children: ReactNode }>) {
  const catalog = await getResearchCatalog({ sort: "newest", per_page: "4" });
  const railItems = catalog.records.slice(0, 4).map((record) => ({
    href: `/research/${record.public_id}/${record.slug}`,
    title: record.title,
    meta: record.type.replaceAll("_", " "),
  }));

  return <DiscoveryShell railItems={railItems}>{children}</DiscoveryShell>;
}
