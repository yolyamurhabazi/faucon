import type { Metadata } from "next";

import { PeopleDirectory } from "@/components/people/PeopleDirectory";
import type { PeopleSearchParameters } from "@/lib/people-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Trouver un formateur", description: "Recherchez un formateur actif selon son nom, sa spécialité ou ses cours.", alternates: { canonical: "/instructor-finder" } };

export default async function InstructorFinderPage({ searchParams }: { searchParams: Promise<PeopleSearchParameters> }) {
  return <PeopleDirectory basePath="/instructor-finder" role="teacher" searchParams={await searchParams}/>;
}
