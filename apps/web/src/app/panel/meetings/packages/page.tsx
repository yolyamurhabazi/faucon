import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { MeetingPackageWorkspace } from "@/components/meetings/MeetingPackageWorkspace";
import { getMeetingPackages, MeetingPackageSessionError } from "@/lib/meeting-packages-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Forfaits de rendez-vous", robots: { index: false, follow: false } };

export default async function MeetingPackagesPage() {
  let initial: Awaited<ReturnType<typeof getMeetingPackages>> | null = null;
  let sessionStatus: number | null = null;
  try {
    initial = await getMeetingPackages();
  } catch (error) {
    if (error instanceof MeetingPackageSessionError && (error.status === 401 || error.status === 403)) sessionStatus = error.status;
    else throw error;
  }
  if (sessionStatus !== null) return <LoginRequired redirect="/panel/meetings/packages" verification={sessionStatus === 403}/>;
  if (!initial) throw new Error("Meeting packages could not be loaded.");
  return <DiscoveryShell activeModule="meeting-packages" railIcon="calendar-tick" railTitle="Rendez-vous" railItems={[{ href: "/panel/meetings/settings", title: "Configuration", meta: "Tarifs et disponibilités" }, { href: "/panel/meetings/requests", title: "Demandes reçues", meta: "Réservations directes" }, { href: "/panel/meetings/sold-packages", title: "Forfaits vendus", meta: "Suivre les séances" }]}><MeetingPackageWorkspace initial={initial}/></DiscoveryShell>;
}
