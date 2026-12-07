import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { TaxReceiptWorkspace } from "@/components/commerce/TaxReceiptWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { CommerceSessionError, getOrderTaxDocuments } from "@/lib/commerce-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Reçu de transaction", robots: { index: false, follow: false } };

export default async function OrderReceiptPage({ params }: { params: Promise<{ identifier: string }> }) {
  const identifier = (await params).identifier;
  let documents;
  try { documents = await getOrderTaxDocuments(identifier); }
  catch (error) {
    if (error instanceof CommerceSessionError && error.status === 401) return <LoginRequired redirect={`/panel/orders/${encodeURIComponent(identifier)}/receipt`} />;
    if (error instanceof CommerceSessionError && (error.status === 404 || error.status === 422)) notFound();
    throw error;
  }
  return <DiscoveryShell activeModule="store" railIcon="receipt-item" railItems={[{ href: "/panel/purchases", title: "Mes achats", meta: "Historique financier" }, { href: "/cart", title: "Mon panier", meta: "Préparer un achat" }, { href: "/panel/courses", title: "Mes cours", meta: "Accès pédagogiques" }]} railTitle="Documents financiers" searchAction="/panel/purchases" searchPlaceholder="Rechercher un achat"><TaxReceiptWorkspace documents={documents} /></DiscoveryShell>;
}
