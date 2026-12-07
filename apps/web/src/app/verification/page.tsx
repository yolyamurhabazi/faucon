import { redirect } from "next/navigation";

import { authEntryURL } from "@/lib/auth-entry";

type PageProps = { searchParams: Promise<Record<string, string | string[] | undefined>> };

export default async function VerificationEntryPage({ searchParams }: PageProps) {
  redirect(authEntryURL("verification", await searchParams));
}
