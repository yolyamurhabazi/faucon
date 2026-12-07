import type { Route } from "next";
import Form from "next/form";
import Link from "next/link";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { ResilientImage } from "@/components/theme/ResilientImage";
import { getPublicPeople, peopleAssetURL, type PeopleSearchParameters, type PublicPeopleRole, type PublicPerson } from "@/lib/people-api";

export async function PeopleDirectory({ basePath: requestedBasePath, role, searchParams }: { basePath?: string; role: PublicPeopleRole; searchParams: PeopleSearchParameters }) {
  const catalog = await getPublicPeople(role, searchParams);
  const instructors = role === "teacher";
  const basePath = requestedBasePath ?? (instructors ? "/instructors" : "/organizations");
  const title = instructors ? "Formateurs" : "Organisations";
  const description = instructors ? "Explorez les formateurs actifs et leurs cours publics." : "Découvrez les organisations, leurs équipes et leurs formations.";
  return <DiscoveryShell activeModule="people" railIcon={instructors ? "teacher" : "building-4"} railItems={[
    ...(basePath === "/instructor-finder" ? [{ href: "/instructor-finder/wizard", title: "Recherche guidée", meta: "Définir le besoin en quatre étapes" }] : []),
    { href: instructors ? "/organizations" : "/instructors", title: instructors ? "Organisations" : "Formateurs", meta: "Explorer l’annuaire" },
    { href: "/classes", title: "Catalogue des cours", meta: "Commencer à apprendre" },
    { href: "/portfolios", title: "Portfolios", meta: "Découvrir les talents" },
  ]} railTitle="À découvrir" searchAction={basePath} searchPlaceholder={`Rechercher ${instructors ? "un formateur" : "une organisation"}`}>
    <main className="professional-directory people-directory pb-80">
      <section className="professional-directory__hero bg-white rounded-24 p-24"><span className="professional-directory__hero-icon"><Icon name={instructors ? "teacher" : "building-4"} size={28}/></span><div><span className="font-10 text-primary text-uppercase">Apprendre avec les meilleurs</span><h1 className="font-24 font-weight-bold mt-4 mb-0">{title}</h1><p className="font-12 text-gray-500 mt-7 mb-0">{description}</p></div>{basePath === "/instructor-finder" ? <Link className="btn btn-outline-primary people-directory__wizard-link" href="/instructor-finder/wizard"><Icon name="magic-star" size={18}/><span>Recherche guidée</span></Link> : null}</section>
      <Filters basePath={basePath} parameters={catalog.parameters}/>
      <div aria-live="polite" className="professional-directory__result-count mt-14"><strong>{catalog.pagination.total.toLocaleString("fr-FR")}</strong> {instructors ? `formateur${catalog.pagination.total > 1 ? "s" : ""}` : `organisation${catalog.pagination.total > 1 ? "s" : ""}`}</div>
      {catalog.items.length ? <section aria-label={title} className="professional-directory__grid mt-10">{catalog.items.map((person) => <PeopleCard key={person.public_id} person={person}/>)}</section> : <section className="bg-white rounded-16 p-40 mt-16 text-center text-gray-500"><Icon className="text-primary" name="search-status" size={34}/><h2 className="font-17 mt-12">Aucun résultat public</h2><p className="font-11 mt-6 mb-0">Modifiez les filtres pour élargir votre recherche.</p></section>}
      <Pagination basePath={basePath} current={catalog.pagination.current_page} last={catalog.pagination.last_page} parameters={catalog.parameters}/>
    </main>
  </DiscoveryShell>;
}

function Filters({ basePath, parameters }: { basePath: string; parameters: URLSearchParams }) {
  return <Form action={basePath as Route} className="professional-directory__filters people-directory__filters bg-white rounded-16 p-14 mt-16" role="search">
    {(["category", "country", "province", "city", "district", "meeting_type", "population", "day", "min_time", "max_time"] as const).map((key) => parameters.get(key) ? <input key={key} name={key} type="hidden" value={parameters.get(key) ?? ""}/> : null)}
    <label className="professional-directory__search"><Icon name="search-normal" size={19}/><span className="sr-only">Rechercher</span><input defaultValue={parameters.get("search") ?? ""} maxLength={200} name="search" placeholder="Nom, spécialité ou cours…" type="search"/></label>
    <label className="people-directory__check"><input defaultChecked={["1", "true", "on"].includes(parameters.get("verified") ?? "")} name="verified" type="checkbox" value="1"/><span>Contact vérifié</span></label>
    <label className="people-directory__check"><input defaultChecked={["1", "true", "on"].includes(parameters.get("with_courses") ?? "")} name="with_courses" type="checkbox" value="1"/><span>Avec cours</span></label>
    <label><span className="sr-only">Tri</span><select defaultValue={parameters.get("sort") ?? "newest"} name="sort"><option value="newest">Plus récents</option><option value="title">Ordre alphabétique</option></select></label>
    <button className="btn btn-primary" type="submit"><Icon name="search-normal" size={18}/><span>Filtrer</span></button>
    {parameters.size > 2 ? <Link className="professional-directory__reset" href={basePath as Route}><Icon name="close-circle" size={18}/><span>Réinitialiser</span></Link> : null}
  </Form>;
}

function PeopleCard({ person }: { person: PublicPerson }) {
  const href = `/users/${person.username}/profile` as Route;
  const avatar = peopleAssetURL(person.avatar);
  const organization = person.role === "organization";
  return <article className="people-card bg-white rounded-20 p-18">
    <div className="people-card__identity"><Link aria-label={`Voir ${person.display_name}`} className="people-card__avatar" href={href}><ResilientImage alt="" fallback={<Icon name={organization ? "building-4" : "profile-circle"} size={34}/>} fill sizes="64px" src={avatar} unoptimized/></Link><div><h2><Link href={href}>{person.display_name}</Link>{person.contact_verified ? <span aria-label="Contact vérifié" title="Contact vérifié"><Icon name="tick-circle" size={15}/></span> : null}</h2><p>{person.headline || person.bio || (organization ? "Organisation de formation" : "Formateur")}</p></div></div>
    <div className="people-card__stats"><span><Icon name="video-play" size={16}/><strong>{person.metrics.courses}</strong><small>Cours</small></span><span><Icon name="people" size={16}/><strong>{organization ? person.metrics.instructors : person.metrics.students}</strong><small>{organization ? "Formateurs" : "Apprenants"}</small></span><span><Icon name="shopping-bag" size={16}/><strong>{person.metrics.products}</strong><small>Produits</small></span></div>
    <Link className="btn btn-outline-primary btn-block mt-14" href={href}><Icon name="eye" size={18}/><span>Voir le profil</span></Link>
  </article>;
}

function Pagination({ basePath, current, last, parameters }: { basePath: string; current: number; last: number; parameters: URLSearchParams }) {
  if (last <= 1) return null;
  const hrefFor = (page: number) => { const next = new URLSearchParams(parameters); next.set("page", String(page)); next.delete("locale"); next.delete("per_page"); return `${basePath}?${next}` as Route; };
  return <nav aria-label="Pagination" className="professional-directory__pagination mt-20"><Link aria-disabled={current === 1} className={current === 1 ? "is-disabled" : ""} href={current === 1 ? basePath as Route : hrefFor(current - 1)}>‹</Link><span>Page {current} sur {last}</span><Link aria-disabled={current === last} className={current === last ? "is-disabled" : ""} href={current === last ? basePath as Route : hrefFor(current + 1)}>›</Link></nav>;
}
