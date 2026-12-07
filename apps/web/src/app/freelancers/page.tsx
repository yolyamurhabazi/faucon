import type { Metadata } from "next";

import { ProfessionalDirectory } from "@/components/professional/ProfessionalDirectory";
import type { ProfessionalSearchParameters } from "@/lib/professional-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Freelances", description: "Trouvez des profils publics ouverts aux missions freelance.", alternates: { canonical: "/freelancers" } };

export default async function FreelancersPage({ searchParams }: { searchParams: Promise<ProfessionalSearchParameters> }) {
  return <ProfessionalDirectory freelancersOnly searchParams={await searchParams} />;
}
