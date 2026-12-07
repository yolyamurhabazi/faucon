import type { Metadata } from "next";

import { MigrationDashboardWorkspace } from "@/components/admin/MigrationDashboardWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { Icon } from "@/components/theme/Icon";
import { getMigrationDashboardSnapshot } from "@/lib/migration-dashboard";
import { getOperationalHealth, OperationsSessionError } from "@/lib/operations-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Suivi de la migration", robots: { index: false, follow: false } };

export default async function MigrationDashboardPage() {
  try { await getOperationalHealth(); }
  catch (error) {
    if (error instanceof OperationsSessionError && error.status === 401) return <LoginRequired redirect="/panel/admin/migration" />;
    if (error instanceof OperationsSessionError && error.status === 403) return <DiscoveryShell activeModule="operations"><section className="bg-white rounded-16 p-40 text-center"><Icon name="shield-tick" size={44} /><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="text-gray-500 mb-0">Le suivi de la migration est réservé au propriétaire et aux administrateurs autorisés.</p></section></DiscoveryShell>;
    throw error;
  }

  return <DiscoveryShell
    activeModule="operations"
    railIcon="status-up"
    railItems={[
      { href: "/panel/admin/operations", title: "État de la plateforme", meta: "PostgreSQL, Redis et workers" },
      { href: "/panel/admin/migration", title: "Migration hybride", meta: "Routes, fichiers, preuves et progression" },
    ]}
    railTitle="Pilotage technique"
  ><MigrationDashboardWorkspace initial={getMigrationDashboardSnapshot()} /></DiscoveryShell>;
}
