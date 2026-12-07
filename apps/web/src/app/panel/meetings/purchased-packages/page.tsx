import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { MeetingPackageSalesWorkspace } from "@/components/meetings/MeetingPackageSalesWorkspace";
import { getMeetingPackageSales, MeetingPackageSessionError } from "@/lib/meeting-packages-api";
import type { MeetingPackageSalesFilters } from "@/lib/meeting-packages-types";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Forfaits achetés", robots: { index: false, follow: false } };
type Search = Promise<Record<string, string | string[] | undefined>>;
export default async function PurchasedMeetingPackagesPage({ searchParams }: { searchParams: Search }) { const filters = filtersFrom(await searchParams); let initial: Awaited<ReturnType<typeof getMeetingPackageSales>> | null = null; let sessionStatus: number | null = null; try { initial = await getMeetingPackageSales("purchased", filters); } catch (error) { if (error instanceof MeetingPackageSessionError && (error.status === 401 || error.status === 403)) sessionStatus = error.status; else throw error; } if (sessionStatus !== null) return <LoginRequired redirect="/panel/meetings/purchased-packages" verification={sessionStatus === 403}/>; if (!initial) throw new Error("Purchased meeting packages could not be loaded."); return <DiscoveryShell activeModule="meeting-packages-purchased" railIcon="calendar-tick" railTitle="Rendez-vous" railItems={[{ href: "/panel/meetings/reservation", title: "Mes réservations", meta: "Rendez-vous directs" }, { href: "/instructor-finder/wizard", title: "Trouver un formateur", meta: "Recherche guidée" }, { href: "/panel/calendar", title: "Mon calendrier", meta: "Vue consolidée" }]}><MeetingPackageSalesWorkspace initial={initial} initialFilters={filters}/></DiscoveryShell>; }
function filtersFrom(values: Record<string, string | string[] | undefined>): MeetingPackageSalesFilters { const one = (value: string | string[] | undefined) => (Array.isArray(value) ? value[0] : value ?? "").trim(); return { search: one(values.search), status: one(values.status), package_id: one(values.package_id), from: one(values.from), to: one(values.to), sort: one(values.sort), page: Math.max(1, Number(one(values.page)) || 1) }; }
