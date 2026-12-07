import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { MeetingPackageSessionsWorkspace } from "@/components/meetings/MeetingPackageSessionsWorkspace";
import { getMeetingPackageSessions, MeetingPackageSessionError } from "@/lib/meeting-packages-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Séances du forfait vendu", robots: { index: false, follow: false } };

export default async function SoldMeetingPackageSessionsPage({ params }: { params: Promise<{ identifier: string }> }) {
  const { identifier } = await params;
  let initial: Awaited<ReturnType<typeof getMeetingPackageSessions>> | null = null;
  let sessionStatus: number | null = null;
  try { initial = await getMeetingPackageSessions("sold", identifier); }
  catch (error) { if (error instanceof MeetingPackageSessionError && (error.status === 401 || error.status === 403)) sessionStatus = error.status; else throw error; }
  if (sessionStatus !== null) return <LoginRequired redirect={`/panel/meetings/sold-packages/${identifier}/sessions`} verification={sessionStatus === 403}/>;
  if (!initial) throw new Error("Meeting package sessions could not be loaded.");
  return <DiscoveryShell activeModule="meeting-packages-sold" railIcon="calendar-tick" railTitle="Rendez-vous" railItems={[{ href: "/panel/meetings/sold-packages", title: "Forfaits vendus", meta: "Toutes les ventes" }, { href: "/panel/meetings/packages", title: "Mes forfaits", meta: "Gérer les offres" }, { href: "/panel/meetings/requests", title: "Demandes reçues", meta: "Réservations directes" }]}><MeetingPackageSessionsWorkspace initial={initial}/></DiscoveryShell>;
}
