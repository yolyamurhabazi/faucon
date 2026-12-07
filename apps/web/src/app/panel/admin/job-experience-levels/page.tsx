import type { Metadata } from "next";

import { JobReferentialAdministrationScreen } from "@/components/content/JobReferentialAdministrationScreen";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Niveaux d’expérience", robots: { index: false, follow: false } };

export default async function JobExperienceLevelAdministrationPage({ searchParams }: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  return <JobReferentialAdministrationScreen searchParams={searchParams} slug="experience-levels"/>;
}
