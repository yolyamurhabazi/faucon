import { notFound, redirect } from "next/navigation";

import { AccountAdministrationError, getAdminAccountByLegacyID } from "@/lib/account-administration-api";

export const dynamic = "force-dynamic";

export default async function LegacyAccountAdministrationRedirect({ params }: { params: Promise<{ legacyId: string }> }) {
  const { legacyId } = await params;
  if (!/^[1-9][0-9]{0,18}$/.test(legacyId)) notFound();
  try {
    const account = await getAdminAccountByLegacyID(legacyId);
    redirect(`/panel/admin/accounts?account=${encodeURIComponent(account.public_id)}`);
  } catch (error) {
    if (error instanceof AccountAdministrationError && error.status === 404) notFound();
    if (error instanceof AccountAdministrationError && (error.status === 401 || error.status === 403)) redirect("/panel/admin/accounts");
    throw error;
  }
}
