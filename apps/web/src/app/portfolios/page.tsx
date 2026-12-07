import type { Metadata } from "next";

import { ProfessionalDirectory } from "@/components/professional/ProfessionalDirectory";
import type { ProfessionalSearchParameters } from "@/lib/professional-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Portfolios professionnels", description: "Découvrez les compétences et preuves visibles des talents de la plateforme.", alternates: { canonical: "/portfolios" } };

export default async function PortfoliosPage({ searchParams }: { searchParams: Promise<ProfessionalSearchParameters> }) {
  return <ProfessionalDirectory freelancersOnly={false} searchParams={await searchParams} />;
}
