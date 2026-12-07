import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { InstructorFinderWizard } from "@/components/people/InstructorFinderWizard";
import { Icon } from "@/components/theme/Icon";
import { getCourseCategories } from "@/lib/learning-api";
import { getRegionCountries } from "@/lib/region-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = {
  title: "Trouver le bon formateur",
  description: "Définissez votre besoin en quatre étapes et obtenez une sélection de formateurs réellement filtrée.",
  alternates: { canonical: "/instructor-finder/wizard" },
};

export default async function InstructorFinderWizardPage() {
  const [categories, countries] = await Promise.all([getCourseCategories(), getRegionCountries()]);
  return <DiscoveryShell activeModule="people" railIcon="teacher" railTitle="Pourquoi cet assistant ?" railItems={[
    { href: "/instructor-finder", title: "Annuaire complet", meta: "Explorer tous les formateurs" },
    { href: "/classes", title: "Cours disponibles", meta: "Comparer les formations" },
    { href: "/organizations", title: "Organisations", meta: "Découvrir les équipes pédagogiques" },
  ]} searchAction="/instructor-finder" searchPlaceholder="Rechercher un formateur">
    <main className="instructor-wizard-page pb-80">
      <header className="professional-directory__hero bg-white rounded-24 p-24">
        <span className="professional-directory__hero-icon"><Icon name="teacher" size={28}/></span>
        <div><span className="font-10 text-primary text-uppercase">Recherche guidée</span><h1 className="font-24 font-weight-bold mt-4 mb-0">Trouver le formateur adapté</h1><p className="font-12 text-gray-500 mt-7 mb-0">Quatre étapes courtes pour transformer votre besoin en filtres précis et partageables.</p></div>
      </header>
      <InstructorFinderWizard categories={categories} countries={countries}/>
    </main>
  </DiscoveryShell>;
}
