import { redirect } from "next/navigation";

import { authEntryURL } from "@/lib/auth-entry";

type PageProps = { searchParams: Promise<Record<string, string | string[] | undefined>> };

export default async function LoginEntryPage({ searchParams }: PageProps) {
  redirect(authEntryURL("login", await searchParams));
}
