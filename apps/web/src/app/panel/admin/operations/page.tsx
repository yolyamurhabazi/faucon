import type { Metadata } from "next";

import { OperationsHealthWorkspace } from "@/components/admin/OperationsHealthWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { Icon } from "@/components/theme/Icon";
import { getOperationalHealth, OperationsSessionError } from "@/lib/operations-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "État de la plateforme", robots: { index: false, follow: false } };

export default async function OperationsPage() {
  let initial;
  try { initial = await getOperationalHealth(); }
  catch (error) {
    if (error instanceof OperationsSessionError && error.status === 401) return <LoginRequired redirect="/panel/admin/operations" />;
    if (error instanceof OperationsSessionError && error.status === 403) return <DiscoveryShell activeModule="operations"><section className="bg-white rounded-16 p-40 text-center"><Icon name="shield-tick" size={44} /><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="text-gray-500 mb-0">Cette page est réservée à l’exploitation de la plateforme.</p></section></DiscoveryShell>;
    throw error;
  }
  return <DiscoveryShell activeModule="operations" railIcon="shield-tick" railItems={[{ href: "/panel/admin/migration", title: "Migration hybride", meta: "Suivre routes, fichiers et preuves" }, { href: "/panel/admin/payment-reconciliation", title: "Rapprochement", meta: "Traiter les écarts de paiement" }, { href: "/panel/admin/financial-journal", title: "Journal financier", meta: "Contrôler les écritures" }, { href: "/panel/admin/tax", title: "Taxes et reçus", meta: "Vérifier les preuves fiscales" }]} railTitle="Contrôles opérationnels"><OperationsHealthWorkspace initial={initial} /></DiscoveryShell>;
}
