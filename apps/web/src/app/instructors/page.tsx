import type { Metadata } from "next";

import { PeopleDirectory } from "@/components/people/PeopleDirectory";
import type { PeopleSearchParameters } from "@/lib/people-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Formateurs", description: "Découvrez les formateurs actifs et leurs cours publics.", alternates: { canonical: "/instructors" } };

export default async function InstructorsPage({ searchParams }: { searchParams: Promise<PeopleSearchParameters> }) {
  return <PeopleDirectory role="teacher" searchParams={await searchParams}/>;
}
