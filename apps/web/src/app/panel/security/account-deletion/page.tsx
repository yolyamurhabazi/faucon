import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { AccountDeletionWorkspace } from "@/components/security/AccountDeletionWorkspace";
import { AccountDeletionError, getMyAccountDeletionRequest } from "@/lib/account-deletion-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Suppression du compte", robots: { index: false, follow: false } };

export default async function AccountDeletionPage() {
  let initial;
  try { initial = await getMyAccountDeletionRequest(); }
  catch (error) {
    if (error instanceof AccountDeletionError && error.status === 401) return <LoginRequired redirect="/panel/security/account-deletion"/>;
    throw error;
  }
  return <DiscoveryShell activeModule="account-deletion" railIcon="shield-security" railItems={[{ href: "/panel/security/sessions", title: "Appareils et sessions", meta: "Sécurité personnelle" }, { href: "/panel/notifications", title: "Notifications", meta: "Préférences du compte" }]} railTitle="Compte et confidentialité" searchAction="/search" searchPlaceholder="Rechercher sur la plateforme"><AccountDeletionWorkspace initial={initial}/></DiscoveryShell>;
}
