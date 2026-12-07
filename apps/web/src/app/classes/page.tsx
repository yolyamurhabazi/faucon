import type { Metadata } from "next";

import { CourseCatalog } from "@/components/learning/CourseCatalog";
import type { LearningSearchParameters } from "@/lib/learning-api";

export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: "Cours",
  description: "Découvrez les cours publics de la plateforme et développez des compétences vérifiables.",
  alternates: { canonical: "/classes" },
};

export default async function CourseCatalogPage({ searchParams }: { searchParams: Promise<LearningSearchParameters> }) {
  return <CourseCatalog basePath="/classes" searchParams={await searchParams} />;
}
