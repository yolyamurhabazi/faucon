import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { ProfessionalDashboard } from "@/components/professional/ProfessionalDashboard";
import { getProfessionalDashboard, ProfessionalDashboardSessionError } from "@/lib/professional-dashboard-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Tableau de bord professionnel", robots: { index: false, follow: false } };

export default async function ProfessionalDashboardPage() {
  let dashboard;
  try { dashboard = await getProfessionalDashboard(); }
  catch (error) {
    if (error instanceof ProfessionalDashboardSessionError && (error.status === 401 || error.status === 403)) return <LoginRequired redirect="/panel/professional" verification={error.status === 403}/>;
    throw error;
  }
  return <DiscoveryShell activeModule="professional-dashboard" railIcon="status-up" railItems={[
    { href: "/panel/professional/projects", title: "Mes projets", meta: `${dashboard.counts.projects} réalisation${dashboard.counts.projects > 1 ? "s" : ""}` },
    { href: "/panel/freelance", title: "Espace freelance", meta: `${dashboard.counts.contracts} contrat${dashboard.counts.contracts > 1 ? "s" : ""}` },
    { href: "/panel/professional/messages", title: "Messagerie", meta: `${dashboard.counts.unread_messages} non lu${dashboard.counts.unread_messages > 1 ? "s" : ""}` },
  ]} railTitle="Actions professionnelles" searchAction="/jobs" searchPlaceholder="Rechercher une opportunité"><ProfessionalDashboard initial={dashboard}/></DiscoveryShell>;
}
