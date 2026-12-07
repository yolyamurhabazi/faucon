import type { ReactNode } from "react";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { getBlogCategories } from "@/lib/blog-api";

export default async function BlogLayout({ children }: Readonly<{ children: ReactNode }>) {
  const categories = await getBlogCategories();
  return <DiscoveryShell
    activeModule="blog"
    railIcon="note-2"
    railItems={categories.slice(0, 8).map((category) => ({ href: `/blog?category=${encodeURIComponent(category.slug)}`, title: category.title, meta: `${category.posts} article${category.posts > 1 ? "s" : ""}` }))}
    railTitle="Catégories du blog"
    searchAction="/blog"
    searchPlaceholder="Rechercher un article"
  >{children}</DiscoveryShell>;
}
