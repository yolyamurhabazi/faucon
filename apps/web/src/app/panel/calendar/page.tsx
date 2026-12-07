import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LearningCalendarWorkspace } from "@/components/learning/LearningCalendarWorkspace";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { getLearningCalendar, LearningSessionError } from "@/lib/learning-session-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Mon calendrier", robots: { index: false, follow: false } };

export default async function CalendarPage() {
  const now = new Date();
  const month = `${now.getUTCFullYear()}-${String(now.getUTCMonth() + 1).padStart(2, "0")}`;
  const next = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() + 1, 1));
  let initial;
  try {
    initial = await getLearningCalendar(`${month}-01`, `${next.getUTCFullYear()}-${String(next.getUTCMonth() + 1).padStart(2, "0")}-01`, "UTC");
  } catch (error) {
    if (error instanceof LearningSessionError && (error.status === 401 || error.status === 403)) return <LoginRequired redirect="/panel/calendar" verification={error.status === 403} />;
    throw error;
  }
  const railItems = initial.events.slice(0, 5).map((event) => ({ href: event.action_path, title: event.title, meta: new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: event.all_day ? undefined : "short", timeZone: "UTC" }).format(new Date(event.starts_at)) }));
  return <DiscoveryShell activeModule="courses" railIcon="calendar-tick" railItems={railItems} railTitle="Prochaines échéances" searchAction="/classes" searchPlaceholder="Rechercher un cours">
    <LearningCalendarWorkspace initial={initial} initialMonth={month} />
  </DiscoveryShell>;
}
