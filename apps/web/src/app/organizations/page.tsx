import type { Metadata } from "next";

import { PeopleDirectory } from "@/components/people/PeopleDirectory";
import type { PeopleSearchParameters } from "@/lib/people-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Organisations", description: "Découvrez les organisations, leurs équipes et leurs formations.", alternates: { canonical: "/organizations" } };

export default async function OrganizationsPage({ searchParams }: { searchParams: Promise<PeopleSearchParameters> }) {
  return <PeopleDirectory role="organization" searchParams={await searchParams}/>;
}
