import type { Route } from "next";
import Image from "next/image";
import Link from "next/link";

import { ProfileActions } from "@/components/professional/ProfileActions";
import { Icon } from "@/components/theme/Icon";
import { professionalAssetURL, type ProfessionalProfile } from "@/lib/professional-api";

const availabilityLabels: Record<ProfessionalProfile["availability"], string> = {
  unavailable: "Indisponible",
  open_to_work: "Ouvert aux emplois",
  open_to_freelance: "Ouvert aux missions",
  open_to_both: "Emplois et missions",
};
const statusLabels: Record<string, string> = { declared: "Déclarée", learning: "En apprentissage", acquired: "Acquise", assessed: "Évaluée", demonstrated: "Démontrée", endorsed: "Recommandée", verified: "Vérifiée" };

export function PortfolioWorkspace({ profile }: { profile: ProfessionalProfile }) {
  const avatar = professionalAssetURL(profile.avatar);
  const profilePath = `/portfolio/${profile.slug}`;
  return <div className="professional-portfolio">
    <aside className="professional-portfolio__identity bg-white rounded-24 p-22">
      <div className="professional-portfolio__avatar">{avatar ? <Image alt={profile.display_name} fill priority sizes="112px" src={avatar} unoptimized /> : <Icon name="profile-circle" size={58} />}</div>
      <h1>{profile.display_name}{profile.contact_verified ? <span aria-label="Contact vérifié" title="Contact vérifié"><Icon name="tick-circle" size={18} /></span> : null}</h1>
      <p className="professional-portfolio__title">{profile.professional_title || "Profil professionnel"}</p>
      {profile.location ? <p className="professional-portfolio__location"><Icon name="location" size={16} />{profile.location}</p> : null}
      <span className="professional-portfolio__availability"><Icon name="tick-circle" size={15} />{availabilityLabels[profile.availability]}</span>
      <div className="professional-portfolio__qr"><Image alt={`QR du portfolio de ${profile.display_name}`} height={128} src={`/qr/${profile.public_id}/image.svg`} unoptimized width={128} /></div>
      <p className="font-9 text-gray-500 mt-7">Ce QR conserve l’identifiant public même si le slug change.</p>
      <div className="professional-portfolio__documents"><a className="btn btn-outline-primary" href={`/portfolio/${profile.slug}/print`} rel="noopener" target="_blank"><Icon name="document" size={17} />Imprimer</a><a className="btn btn-outline-primary" href={`/portfolio/${profile.slug}/pdf`}><Icon name="document-download" size={17} />PDF</a></div>
      <ProfileActions accountPublicID={profile.account_public_id} profilePath={profilePath} profilePublicID={profile.public_id} />
    </aside>

    <main className="professional-portfolio__content">
      <section className="bg-white rounded-20 p-22"><h2><Icon name="profile-circle" size={21} />À propos</h2><p className="professional-portfolio__summary">{profile.summary || "Ce profil n’a pas encore ajouté de présentation."}</p></section>
      <section className="bg-white rounded-20 p-22 mt-14"><div className="professional-portfolio__section-heading"><h2><Icon name="award" size={21} />Compétences</h2><span>{profile.metrics.visible_skills} visibles</span></div>{profile.skills.length ? <div className="professional-portfolio__skills">{profile.skills.map((skill) => <article key={skill.public_id}><div><strong>{skill.title}</strong>{skill.verified ? <span aria-label="Preuve vérifiée" title="Preuve vérifiée"><Icon name="shield-tick" size={15} /></span> : null}</div><p>{statusLabels[skill.status] ?? skill.status} · Niveau {skill.level}/4 · {skill.evidence_count} preuve{skill.evidence_count > 1 ? "s" : ""}</p><div aria-label={`Progression ${skill.progress}%`} className="professional-portfolio__progress"><span style={{ width: `${skill.progress}%` }} /></div></article>)}</div> : <p className="font-11 text-gray-500 mt-12">Aucune compétence publique pour le moment.</p>}</section>
      <section aria-label="Preuves et réalisations" className="professional-portfolio__metrics mt-14"><article><Icon name="shield-tick" size={22} /><strong>{profile.metrics.verified_evidence}</strong><span>preuves vérifiées</span></article><article><Icon name="medal" size={22} /><strong>{profile.metrics.certificates}</strong><span>certificats actifs</span></article><article><Icon name="archive-book" size={22} /><strong>{profile.metrics.publications}</strong><span>publications</span></article></section>
      {profile.metrics.publications > 0 ? <section className="bg-white rounded-20 p-22 mt-14"><div className="professional-portfolio__section-heading"><h2><Icon name="archive-book" size={21} />Recherche</h2><Link href={`/research?author=${encodeURIComponent(profile.display_name)}` as Route}>Voir les publications <Icon name="arrow-right-1" size={16} /></Link></div></section> : null}
    </main>
  </div>;
}
