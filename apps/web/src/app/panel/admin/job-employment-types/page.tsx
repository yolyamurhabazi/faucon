import type { Metadata } from "next";

import { JobReferentialAdministrationScreen } from "@/components/content/JobReferentialAdministrationScreen";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Types de contrat", robots: { index: false, follow: false } };

export default async function JobEmploymentTypeAdministrationPage({ searchParams }: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  return <JobReferentialAdministrationScreen searchParams={searchParams} slug="employment-types"/>;
}
