import { PlatformConfigurationAdmin } from "@/components/configuration/PlatformConfigurationAdmin";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { getAdminPlatformConfiguration, PlatformConfigurationAdminError } from "@/lib/platform-configuration-admin-api";

export const dynamic = "force-dynamic";

export default async function PlatformConfigurationAdminPage() {
  let workspace: Awaited<ReturnType<typeof getAdminPlatformConfiguration>> | null = null;
  let denied = false;
  try { workspace = await getAdminPlatformConfiguration(); }
  catch (error) { if (error instanceof PlatformConfigurationAdminError && (error.status === 401 || error.status === 403)) denied = true; else throw error; }
  if (denied || !workspace) return <DiscoveryShell activeModule="configuration-admin"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">Les permissions de configuration générale et de thème sont nécessaires.</p></section></DiscoveryShell>;
  return <DiscoveryShell activeModule="configuration-admin" railIcon="setting" railItems={[
    { href: "/landings/faucon-tech-home", title: "Prévisualiser la landing", meta: "Contrôler le rendu public actuel" },
    { href: "/panel/admin/operations", title: "État de la plateforme", meta: "Vérifier les workers et dépendances" },
    { href: "/panel/admin/contact-messages", title: "Messages de contact", meta: "Gérer les retours des utilisateurs" },
  ]} railTitle="Administration"><PlatformConfigurationAdmin initial={workspace}/></DiscoveryShell>;
}
