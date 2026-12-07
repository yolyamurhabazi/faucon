import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { MeetingSettingsWorkspace } from "@/components/meetings/MeetingSettingsWorkspace";
import { getMeetingSettings, MeetingSettingsSessionError } from "@/lib/meeting-settings-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Configuration des rendez-vous", robots: { index: false, follow: false } };

export default async function MeetingSettingsPage() {
  let initial: Awaited<ReturnType<typeof getMeetingSettings>> | null = null;
  let sessionStatus: number | null = null;
  try {
    initial = await getMeetingSettings();
  } catch (error) {
    if (error instanceof MeetingSettingsSessionError && (error.status === 401 || error.status === 403)) sessionStatus = error.status;
    else throw error;
  }
  if (sessionStatus !== null) return <LoginRequired redirect="/panel/meetings/settings" verification={sessionStatus === 403}/>;
  if (!initial) throw new Error("Meeting settings could not be loaded.");
  return <DiscoveryShell activeModule="meeting-settings" railIcon="setting" railTitle="Rendez-vous" railItems={[{ href: "/panel/meetings/packages", title: "Mes forfaits", meta: "Créer des offres de séances" }, { href: "/panel/meetings/requests", title: "Demandes reçues", meta: "Suivre les réservations" }, { href: "/panel/meetings/reservation", title: "Mes réservations", meta: "Séances achetées" }]}><MeetingSettingsWorkspace initial={initial}/></DiscoveryShell>;
}
