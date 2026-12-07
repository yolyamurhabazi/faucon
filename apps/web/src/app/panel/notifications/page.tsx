import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { NotificationWorkspace } from "@/components/notifications/NotificationWorkspace";
import { getAccountNotifications, NotificationSessionError } from "@/lib/notification-session-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Notifications", robots: { index: false, follow: false } };

type Search = Promise<{ status?: string | string[]; page?: string | string[] }>;
type Status = "all" | "unread" | "read";

export default async function NotificationsPage({ searchParams }: { searchParams: Search }) {
  const query = await searchParams;
  const rawStatus = one(query.status);
  const status: Status = rawStatus === "unread" || rawStatus === "read" ? rawStatus : "all";
  const page = positive(one(query.page));
  let notifications;
  try {
    notifications = await getAccountNotifications(status, page);
  } catch (error) {
    if (error instanceof NotificationSessionError && (error.status === 401 || error.status === 403)) {
      return <LoginRequired redirect="/panel/notifications" verification={error.status === 403} />;
    }
    throw error;
  }
  return <DiscoveryShell activeModule="notifications" railIcon="notification" railItems={[
    { href: "/panel/professional/messages", title: "Messagerie", meta: "Ouvrir les conversations privées" },
    { href: "/panel/calendar", title: "Mon calendrier", meta: "Voir les prochaines échéances" },
    { href: "/panel/security/sessions", title: "Sécurité du compte", meta: "Contrôler les appareils connectés" },
  ]} railTitle="Raccourcis" searchAction="/search" searchPlaceholder="Rechercher sur la plateforme">
    <NotificationWorkspace initial={notifications} initialStatus={status} />
  </DiscoveryShell>;
}

function one(value: string | string[] | undefined) { return (Array.isArray(value) ? value[0] : value ?? "").trim(); }
function positive(value: string) { const parsed = Number(value); return Number.isSafeInteger(parsed) && parsed > 0 ? parsed : 1; }
