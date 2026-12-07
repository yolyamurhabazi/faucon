import type { Metadata } from "next";

import { StoreSettingsAdministrationWorkspace } from "@/components/content/StoreSettingsAdministrationWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { getStoreSettingsAdministration, StoreSettingsAdministrationError } from "@/lib/store-settings-administration-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Réglages de la boutique", robots: { index: false, follow: false } };

export default async function StoreSettingsAdministrationPage() {
  let initial;
  try {
    initial = await getStoreSettingsAdministration();
  } catch (error) {
    if (error instanceof StoreSettingsAdministrationError && (error.status === 401 || error.status === 403)) {
      return <DiscoveryShell activeModule="store-settings-admin"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">La permission de régler la boutique est nécessaire.</p></section></DiscoveryShell>;
    }
    throw error;
  }
  return <DiscoveryShell activeModule="store-settings-admin" railIcon="setting" railItems={[
    { href: "/panel/admin/store-products", title: "Produits boutique", meta: "Gérer le catalogue" },
    { href: "/panel/admin/store-orders", title: "Commandes boutique", meta: "Suivre les ventes" },
    { href: "/store", title: "Boutique", meta: "Voir la vitrine publique" },
  ]} railTitle="Réglages de la boutique" searchAction="/panel/admin/store-products" searchPlaceholder="Rechercher un produit">
    <StoreSettingsAdministrationWorkspace initial={initial}/>
  </DiscoveryShell>;
}
