import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { MeetingPackageSessionsWorkspace } from "@/components/meetings/MeetingPackageSessionsWorkspace";
import { getMeetingPackageSessions, MeetingPackageSessionError } from "@/lib/meeting-packages-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Séances du forfait acheté", robots: { index: false, follow: false } };

export default async function PurchasedMeetingPackageSessionsPage({ params }: { params: Promise<{ identifier: string }> }) {
  const { identifier } = await params;
  let initial: Awaited<ReturnType<typeof getMeetingPackageSessions>> | null = null;
  let sessionStatus: number | null = null;
  try { initial = await getMeetingPackageSessions("purchased", identifier); }
  catch (error) { if (error instanceof MeetingPackageSessionError && (error.status === 401 || error.status === 403)) sessionStatus = error.status; else throw error; }
  if (sessionStatus !== null) return <LoginRequired redirect={`/panel/meetings/purchased-packages/${identifier}/sessions`} verification={sessionStatus === 403}/>;
  if (!initial) throw new Error("Meeting package sessions could not be loaded.");
  return <DiscoveryShell activeModule="meeting-packages-purchased" railIcon="calendar-tick" railTitle="Rendez-vous" railItems={[{ href: "/panel/meetings/purchased-packages", title: "Forfaits achetés", meta: "Tous les achats" }, { href: "/panel/meetings/reservation", title: "Mes réservations", meta: "Rendez-vous directs" }, { href: "/panel/calendar", title: "Mon calendrier", meta: "Vue consolidée" }]}><MeetingPackageSessionsWorkspace initial={initial}/></DiscoveryShell>;
}
