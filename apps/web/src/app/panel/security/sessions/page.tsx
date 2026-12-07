import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { AccountSessionsWorkspace } from "@/components/security/AccountSessionsWorkspace";
import { getAccountSessions, getMFAStatus, SecuritySessionError } from "@/lib/security-session-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Appareils et sessions", robots: { index: false, follow: false } };

export default async function AccountSessionsPage() {
  let sessions;
  let mfa;
  try { [sessions, mfa] = await Promise.all([getAccountSessions(), getMFAStatus()]); }
  catch (error) {
    if (error instanceof SecuritySessionError && error.status === 401) return <LoginRequired redirect="/panel/security/sessions"/>;
    throw error;
  }
  return <DiscoveryShell activeModule="account-security" railIcon="shield-tick" railItems={[{ href: "/panel/professional/portfolio", title: "Mon portfolio", meta: "Identité publique" }, { href: "/panel/professional/messages", title: "Messagerie", meta: "Conversations privées" }]} railTitle="Compte" searchAction="/search" searchPlaceholder="Rechercher sur la plateforme"><AccountSessionsWorkspace initial={sessions} initialMFA={mfa}/></DiscoveryShell>;
}
