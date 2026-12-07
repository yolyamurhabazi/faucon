import type { ReactNode } from "react";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { getProductCategories } from "@/lib/store-api";

export default async function ProductsLayout({ children }: { children: ReactNode }) {
  const categories = await getProductCategories();
  return <DiscoveryShell activeModule="store" railIcon="shopping-bag" railItems={categories.slice(0, 8).map((category) => ({ href: `/products?category=${encodeURIComponent(category.slug)}`, title: category.title, meta: `${category.product_count} produit${category.product_count > 1 ? "s" : ""}` }))} railTitle="Catégories de la boutique" searchAction="/products" searchPlaceholder="Rechercher un produit">{children}</DiscoveryShell>;
}
