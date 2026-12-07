import type { Metadata, Route } from "next";
import Link from "next/link";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon, type IconName } from "@/components/theme/Icon";

export const metadata: Metadata = {
  title: "Écosystème professionnel",
  description: "Trouvez des emplois, startups, projets, freelances et portfolios reliés à vos compétences.",
  alternates: { canonical: "/ecosystem" },
};

const spaces: Array<{ href: Route; icon: IconName; title: string; description: string; eyebrow: string; action: string }> = [
  { href: "/jobs", icon: "briefcase", title: "Emplois", eyebrow: "Carrière", description: "Explorez les opportunités liées aux compétences, preuves et préférences professionnelles.", action: "Voir les emplois" },
  { href: "/startups", icon: "building-4", title: "Startups", eyebrow: "Innovation", description: "Découvrez les équipes, produits, jalons et besoins en talents des startups publiées.", action: "Découvrir les startups" },
  { href: "/projects", icon: "folder-open", title: "Projets", eyebrow: "Réalisations", description: "Parcourez les projets de startups, freelances et profils personnels, puis trouvez une équipe.", action: "Explorer les projets" },
  { href: "/freelancers", icon: "people", title: "Freelances", eyebrow: "Missions", description: "Identifiez les talents disponibles selon leurs compétences, services et modalités de travail.", action: "Trouver un freelance" },
  { href: "/portfolios", icon: "profile-2user", title: "Portfolios", eyebrow: "Talents", description: "Recherchez tous les profils professionnels publics, leurs preuves, certificats et réalisations.", action: "Parcourir les profils" },
];

export default function EcosystemPage() {
  return (
    <DiscoveryShell
      activeModule="ecosystem"
      railIcon="magic-star"
      railItems={[
        { href: "/panel/professional/portfolio", title: "Compléter mon portfolio", meta: "Présenter mes compétences" },
        { href: "/panel/professional/impact", title: "Définir mon objectif", meta: "Construire mon itinéraire" },
        { href: "/classes", title: "Renforcer mes compétences", meta: "Découvrir les cours" },
      ]}
      railTitle="Passer à l’action"
      searchAction="/search"
      searchPlaceholder="Rechercher une opportunité"
    >
      <main className="ecosystem-hub pb-80">
        <section className="ecosystem-hub__hero bg-white rounded-24 p-24">
          <span className="professional-directory__hero-icon"><Icon name="category-2" size={29} /></span>
          <div>
            <span className="font-10 text-primary text-uppercase">Learn-to-Impact</span>
            <h1 className="font-24 font-weight-bold mt-4 mb-0">Écosystème professionnel</h1>
            <p className="font-12 text-gray-500 mt-7 mb-0">Passez de l’apprentissage aux opportunités : emploi, collaboration, mission ou création d’entreprise.</p>
          </div>
        </section>

        <section aria-label="Espaces de l’écosystème" className="ecosystem-hub__grid mt-16">
          {spaces.map((space) => (
            <article className="ecosystem-hub-card bg-white rounded-20" key={space.href}>
              <div className="ecosystem-hub-card__top">
                <span className="ecosystem-hub-card__icon"><Icon name={space.icon} size={28} /></span>
                <span className="ecosystem-hub-card__eyebrow">{space.eyebrow}</span>
              </div>
              <h2>{space.title}</h2>
              <p>{space.description}</p>
              <Link className="ecosystem-hub-card__action" href={space.href}>
                <span>{space.action}</span><Icon name="arrow-right" size={18} />
              </Link>
            </article>
          ))}
        </section>

        <section className="ecosystem-hub__journey bg-white rounded-20 mt-16 p-20">
          <div><span className="ecosystem-hub-card__icon"><Icon name="status-up" size={25} /></span><div><strong>Un profil, toutes les possibilités</strong><p>Vos cours, certificats, compétences, recherches et projets enrichissent le même parcours professionnel.</p></div></div>
          <Link className="btn btn-primary" href="/panel/professional"><Icon name="arrow-right-1" size={18} /><span>Ouvrir mon tableau</span></Link>
        </section>
      </main>
    </DiscoveryShell>
  );
}
