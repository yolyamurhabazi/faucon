import { redirect } from "next/navigation";

import { authEntryURL } from "@/lib/auth-entry";

type PageProps = { searchParams: Promise<Record<string, string | string[] | undefined>> };

export default async function RegisterEntryPage({ searchParams }: PageProps) {
  redirect(authEntryURL("register", await searchParams));
}
