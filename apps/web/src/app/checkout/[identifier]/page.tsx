import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { CheckoutWorkspace } from "@/components/commerce/CheckoutWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { CommerceSessionError, getCommerceOrder, getOnlinePaymentAvailability } from "@/lib/commerce-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Vérifier ma commande", robots: { index: false, follow: false } };
interface PageProps { params: Promise<{ identifier: string }>; }

export default async function CheckoutPage({ params }: PageProps) {
  const { identifier } = await params;
  let order, onlinePayment = { enabled: false };
  try { [order, onlinePayment] = await Promise.all([getCommerceOrder(identifier), getOnlinePaymentAvailability()]); }
  catch (error) {
    if (error instanceof CommerceSessionError && (error.status === 401 || error.status === 403)) return <LoginRequired redirect={`/checkout/${encodeURIComponent(identifier)}`} verification={error.status === 403} />;
    if (error instanceof CommerceSessionError && (error.status === 404 || error.status === 422)) notFound();
    throw error;
  }
  return <DiscoveryShell activeModule="store" railIcon="shield-tick" railItems={[{ href: "/cart", title: "Mon panier", meta: "Modifier ma sélection" }, { href: "/products", title: "Boutique", meta: "Continuer mes achats" }, { href: "/panel/courses", title: "Mes cours", meta: "Accès déjà disponibles" }]} railTitle="Achat sécurisé" searchAction="/products" searchPlaceholder="Rechercher dans la boutique"><CheckoutWorkspace onlinePayment={onlinePayment} order={order} /></DiscoveryShell>;
}
