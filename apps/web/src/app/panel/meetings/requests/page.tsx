import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { MeetingBookingWorkspace } from "@/components/meetings/MeetingBookingWorkspace";
import { getMeetingBookings, MeetingBookingSessionError } from "@/lib/meeting-bookings-api";
import type { MeetingBookingFilters } from "@/lib/meeting-bookings-types";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Demandes de rendez-vous", robots: { index: false, follow: false } };
type Search = Promise<Record<string, string | string[] | undefined>>;

export default async function MeetingRequestsPage({ searchParams }: { searchParams: Search }) {
  const filters = filtersFrom(await searchParams);
  let initial: Awaited<ReturnType<typeof getMeetingBookings>> | null = null;
  let sessionStatus: number | null = null;

  try {
    initial = await getMeetingBookings("requests", filters);
  } catch (error) {
    if (error instanceof MeetingBookingSessionError && (error.status === 401 || error.status === 403)) sessionStatus = error.status;
    else throw error;
  }

  if (sessionStatus !== null) return <LoginRequired redirect="/panel/meetings/requests" verification={sessionStatus === 403}/>;
  if (!initial) throw new Error("Meeting requests could not be loaded.");

  return <DiscoveryShell activeModule="meeting-requests" railIcon="calendar-edit" railTitle="Espace formateur" railItems={[{ href: "/panel/meetings/reservation", title: "Mes réservations", meta: "Rendez-vous achetés" }, { href: "/panel/calendar", title: "Mon calendrier", meta: "Vue consolidée" }, { href: "/instructor-finder/wizard", title: "Annuaire formateurs", meta: "Découvrir les disponibilités" }]}><MeetingBookingWorkspace initial={initial} initialFilters={filters}/></DiscoveryShell>;
}

function filtersFrom(values: Record<string, string | string[] | undefined>): MeetingBookingFilters { const one = (value: string | string[] | undefined) => (Array.isArray(value) ? value[0] : value ?? "").trim(); return { search: one(values.search), status: one(values.status), meeting_type: one(values.meeting_type), from: one(values.from), to: one(values.to), page: Math.max(1, Number(one(values.page)) || 1) }; }
