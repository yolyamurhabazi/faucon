import type { Metadata } from "next";

import { CartWorkspace } from "@/components/commerce/CartWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { CommerceSessionError, getCommerceCart } from "@/lib/commerce-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Mon panier", robots: { index: false, follow: false } };

export default async function CartPage() {
  let cart;
  try { cart = await getCommerceCart(); }
  catch (error) {
    if (error instanceof CommerceSessionError && (error.status === 401 || error.status === 403)) return <LoginRequired redirect="/cart" verification={error.status === 403} />;
    throw error;
  }
  return <DiscoveryShell activeModule="store" railIcon="shopping-bag" railItems={[{ href: "/classes", title: "Catalogue des cours", meta: "Continuer mes achats" }, { href: "/products", title: "Boutique", meta: "Ressources et produits" }, { href: "/panel/courses", title: "Mes cours", meta: "Accès déjà disponibles" }]} railTitle="Votre parcours" searchAction="/products" searchPlaceholder="Rechercher dans la boutique"><CartWorkspace initial={cart} /></DiscoveryShell>;
}
