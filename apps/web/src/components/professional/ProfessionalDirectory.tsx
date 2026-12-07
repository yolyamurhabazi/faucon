import type { Route } from "next";
import Form from "next/form";
import Image from "next/image";
import Link from "next/link";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { getProfessionalDirectory, professionalAssetURL, type ProfessionalProfile, type ProfessionalSearchParameters } from "@/lib/professional-api";

const availabilityLabels: Record<ProfessionalProfile["availability"], string> = {
  unavailable: "Indisponible",
  open_to_work: "Ouvert aux emplois",
  open_to_freelance: "Ouvert aux missions",
  open_to_both: "Emplois et missions",
};
const arrangementLabels = { on_site: "Sur site", remote: "À distance", hybrid: "Hybride" } as const;

export async function ProfessionalDirectory({ searchParams, freelancersOnly }: { searchParams: ProfessionalSearchParameters; freelancersOnly: boolean }) {
  const catalog = await getProfessionalDirectory(searchParams, freelancersOnly);
  const basePath = freelancersOnly ? "/freelancers" : "/portfolios";
  const title = freelancersOnly ? "Freelances" : "Portfolios professionnels";
  const description = freelancersOnly
    ? "Trouvez des talents ouverts aux missions grâce à leurs compétences et preuves visibles."
    : "Découvrez les profils professionnels, leurs compétences et leurs preuves d’apprentissage.";
  const search = catalog.parameters.get("search") ?? "";

  return <DiscoveryShell activeModule="ecosystem" railIcon={freelancersOnly ? "briefcase" : "profile-2user"} railItems={[{ href: "/classes", title: "Développer une compétence", meta: "Cours et parcours" }, { href: "/research", title: "Explorer les recherches", meta: "Publications vérifiables" }]} railTitle="À découvrir" searchAction={basePath} searchPlaceholder="Rechercher un profil">
    <main className="professional-directory pb-80">
      <section className="professional-directory__hero bg-white rounded-24 p-24">
        <span className="professional-directory__hero-icon"><Icon name={freelancersOnly ? "briefcase" : "profile-2user"} size={28} /></span>
        <div><span className="font-10 text-primary text-uppercase">Écosystème professionnel</span><h1 className="font-24 font-weight-bold mt-4 mb-0">{title}</h1><p className="font-12 text-gray-500 mt-7 mb-0">{description}</p></div>
      </section>

      <Form action={basePath} className="professional-directory__filters bg-white rounded-16 p-14 mt-16" role="search">
        <label className="professional-directory__search"><Icon name="search-normal" size={19} /><span className="sr-only">Rechercher</span><input defaultValue={search} maxLength={200} name="search" placeholder="Nom, titre, tâche ou compétence…" type="search" /></label>
        <label><span className="sr-only">Compétence</span><input defaultValue={catalog.parameters.get("skill") ?? ""} maxLength={140} name="skill" placeholder="Compétence" /></label>
        <label><span className="sr-only">Lieu</span><input defaultValue={catalog.parameters.get("location") ?? ""} maxLength={160} name="location" placeholder="Ville ou pays" /></label>
        {!freelancersOnly ? <label><span className="sr-only">Disponibilité</span><select defaultValue={catalog.parameters.get("availability") ?? ""} name="availability"><option value="">Toutes disponibilités</option><option value="open_to_work">Emploi</option><option value="open_to_freelance">Freelance</option><option value="open_to_both">Emploi et freelance</option><option value="unavailable">Indisponible</option></select></label> : null}
        <label><span className="sr-only">Mode de travail</span><select defaultValue={catalog.parameters.get("work_arrangement") ?? ""} name="work_arrangement"><option value="">Tous modes</option><option value="remote">À distance</option><option value="hybrid">Hybride</option><option value="on_site">Sur site</option></select></label>
        <label><span className="sr-only">Tri</span><select defaultValue={catalog.parameters.get("sort") ?? "newest"} name="sort"><option value="newest">Plus récents</option><option value="title">Ordre alphabétique</option></select></label>
        <button className="btn btn-primary" type="submit"><Icon name="search-normal" size={18} /><span>Filtrer</span></button>
        {catalog.parameters.size > 2 ? <Link className="professional-directory__reset" href={basePath as Route}><Icon name="close-circle" size={18} /><span>Réinitialiser</span></Link> : null}
      </Form>

      <div aria-live="polite" className="professional-directory__result-count mt-14"><strong>{catalog.pagination.total.toLocaleString("fr-FR")}</strong> profil{catalog.pagination.total > 1 ? "s" : ""}</div>
      {catalog.profiles.length ? <section aria-label={title} className="professional-directory__grid mt-10">{catalog.profiles.map((profile) => <ProfileCard key={profile.public_id} profile={profile} />)}</section> : <section className="bg-white rounded-16 p-40 mt-16 text-center text-gray-500"><Icon className="text-primary" name="search-status" size={34} /><h2 className="font-17 mt-12">Aucun profil public</h2><p className="font-11 mt-6 mb-0">Modifiez les filtres pour élargir votre recherche.</p></section>}
      <Pagination basePath={basePath} current={catalog.pagination.current_page} last={catalog.pagination.last_page} parameters={catalog.parameters} />
    </main>
  </DiscoveryShell>;
}

function ProfileCard({ profile }: { profile: ProfessionalProfile }) {
  const href = `/portfolio/${profile.slug}` as Route;
  const avatar = professionalAssetURL(profile.avatar);
  return <article className="professional-profile-card bg-white rounded-20 p-18">
    <div className="professional-profile-card__identity">
      <Link aria-label={`Voir ${profile.display_name}`} className="professional-profile-card__avatar" href={href}>{avatar ? <Image alt="" fill sizes="64px" src={avatar} unoptimized /> : <Icon name="profile-circle" size={34} />}</Link>
      <div><h2><Link href={href}>{profile.display_name}</Link>{profile.contact_verified ? <span aria-label="Contact vérifié" title="Contact vérifié"><Icon name="tick-circle" size={15} /></span> : null}</h2><p>{profile.professional_title || "Profil professionnel"}</p></div>
    </div>
    <div className="professional-profile-card__meta"><span className="is-available"><Icon name="tick-circle" size={14} />{availabilityLabels[profile.availability]}</span>{profile.location ? <span><Icon name="location" size={14} />{profile.location}</span> : null}{profile.preferred_work_arrangement ? <span><Icon name="briefcase" size={14} />{arrangementLabels[profile.preferred_work_arrangement]}</span> : null}</div>
    {profile.summary ? <p className="professional-profile-card__summary">{profile.summary}</p> : null}
    <div className="professional-profile-card__skills">{profile.skills.slice(0, 4).map((skill) => <span key={skill.public_id}>{skill.verified ? <Icon name="shield-tick" size={13} /> : null}{skill.title}</span>)}</div>
    <div className="professional-profile-card__stats"><span><Icon name="award" size={15} />{profile.metrics.visible_skills} compétences</span><span><Icon name="shield-tick" size={15} />{profile.metrics.verified_evidence} preuves</span><span><Icon name="medal" size={15} />{profile.metrics.certificates} certificats</span></div>
    <Link className="btn btn-outline-primary btn-block mt-14" href={href}><Icon name="eye" size={18} /><span className="ml-6">Voir le profil</span></Link>
  </article>;
}

function Pagination({ basePath, current, last, parameters }: { basePath: string; current: number; last: number; parameters: URLSearchParams }) {
  if (last <= 1) return null;
  const hrefFor = (page: number) => { const next = new URLSearchParams(parameters); next.set("page", String(page)); next.delete("locale"); next.delete("per_page"); return `${basePath}?${next.toString()}` as Route; };
  return <nav aria-label="Pagination" className="professional-directory__pagination mt-20"><Link aria-disabled={current === 1} className={current === 1 ? "is-disabled" : ""} href={current === 1 ? basePath as Route : hrefFor(current - 1)}>‹</Link><span>Page {current} sur {last}</span><Link aria-disabled={current === last} className={current === last ? "is-disabled" : ""} href={current === last ? basePath as Route : hrefFor(current + 1)}>›</Link></nav>;
}
