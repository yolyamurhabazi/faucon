import type { Route } from "next";
import Form from "next/form";
import Image from "next/image";
import Link from "next/link";
import type { ReactNode } from "react";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { ecosystemAssetURL, getProjects, getStartups, type EcosystemProject, type EcosystemSearchParameters, type EcosystemStartup } from "@/lib/ecosystem-api";

const originLabels = { startup: "Startup", freelance: "Freelance", personal: "Personnel" } as const;
const stageLabels: Record<string, string> = { idea: "Idée", prototype: "Prototype", mvp: "MVP", early: "Démarrage", growth: "Croissance", scale: "Expansion" };

export async function EcosystemDirectory({ searchParams, kind }: { searchParams: EcosystemSearchParameters; kind: "projects" | "startups" }) {
  if (kind === "projects") {
    const catalog = await getProjects(searchParams);
    return <DirectoryShell kind={kind} pagination={catalog.pagination} parameters={catalog.parameters}>
      {catalog.items.map((item) => <ProjectCard item={item} key={item.public_id} />)}
    </DirectoryShell>;
  }
  const catalog = await getStartups(searchParams);
  return <DirectoryShell kind={kind} pagination={catalog.pagination} parameters={catalog.parameters}>
    {catalog.items.map((item) => <StartupCard item={item} key={item.public_id} />)}
  </DirectoryShell>;
}

function DirectoryShell({ children, kind, pagination, parameters }: { children: ReactNode; kind: "projects" | "startups"; pagination: { current_page: number; last_page: number; total: number }; parameters: URLSearchParams }) {
  const projects = kind === "projects";
  const basePath = projects ? "/projects" : "/startups";
  const title = projects ? "Projets" : "Startups";
  const description = projects ? "Explorez les réalisations publiques des talents, freelances et startups." : "Découvrez les startups publiées, leurs équipes, projets et opportunités.";
  const hasItems = pagination.total > 0;
  return <DiscoveryShell activeModule="ecosystem" railIcon={projects ? "people" : "folder-open"} railItems={projects ? [{ href: "/freelancers", title: "Talents disponibles", meta: "Trouver un collaborateur" }, { href: "/startups", title: "Startups", meta: "Découvrir les équipes" }] : [{ href: "/projects", title: "Projets publics", meta: "Voir les réalisations" }, { href: "/portfolios", title: "Portfolios", meta: "Explorer les talents" }]} railTitle={projects ? "Collaborer" : "Innovation"} searchAction={basePath} searchPlaceholder={projects ? "Rechercher un projet" : "Rechercher une startup"}>
    <main className="professional-directory ecosystem-directory pb-80">
      <section className="professional-directory__hero bg-white rounded-24 p-24"><span className="professional-directory__hero-icon"><Icon name={projects ? "folder-open" : "building-4"} size={28} /></span><div><span className="font-10 text-primary text-uppercase">Écosystème professionnel</span><h1 className="font-24 font-weight-bold mt-4 mb-0">{title}</h1><p className="font-12 text-gray-500 mt-7 mb-0">{description}</p></div></section>
      <Filters kind={kind} parameters={parameters} />
      <div aria-live="polite" className="professional-directory__result-count mt-14"><strong>{pagination.total.toLocaleString("fr-FR")}</strong> {projects ? `projet${pagination.total > 1 ? "s" : ""}` : `startup${pagination.total > 1 ? "s" : ""}`}</div>
      {hasItems ? <section aria-label={title} className="professional-directory__grid mt-10">{children}</section> : <section className="bg-white rounded-16 p-40 mt-16 text-center text-gray-500"><Icon className="text-primary" name="search-status" size={34} /><h2 className="font-17 mt-12">Aucun résultat public</h2><p className="font-11 mt-6 mb-0">Modifiez les filtres pour élargir votre recherche.</p></section>}
      <Pagination basePath={basePath} current={pagination.current_page} last={pagination.last_page} parameters={parameters} />
    </main>
  </DiscoveryShell>;
}

function Filters({ kind, parameters }: { kind: "projects" | "startups"; parameters: URLSearchParams }) {
  const projects = kind === "projects";
  const basePath = projects ? "/projects" : "/startups";
  return <Form action={basePath} className="professional-directory__filters bg-white rounded-16 p-14 mt-16" role="search">
    <label className="professional-directory__search"><Icon name="search-normal" size={19} /><span className="sr-only">Rechercher</span><input defaultValue={parameters.get("search") ?? ""} maxLength={200} name="search" placeholder={projects ? "Titre, description ou compétence…" : "Nom, secteur, pitch ou membre…"} type="search" /></label>
    {projects ? <><label><span className="sr-only">Compétence</span><input defaultValue={parameters.get("skill") ?? ""} maxLength={140} name="skill" placeholder="Compétence" /></label><label><span className="sr-only">Origine</span><select defaultValue={parameters.get("origin") ?? ""} name="origin"><option value="">Toutes origines</option><option value="startup">Startup</option><option value="freelance">Freelance</option><option value="personal">Personnel</option></select></label><label className="ecosystem-directory__checkbox"><input defaultChecked={parameters.get("collaborators") === "true" || parameters.get("collaborators") === "1"} name="collaborators" type="checkbox" value="true" /><span>Recherche des collaborateurs</span></label></> : <><label><span className="sr-only">Secteur</span><input defaultValue={parameters.get("sector") ?? ""} maxLength={120} name="sector" placeholder="Secteur" /></label><label><span className="sr-only">Stade</span><select defaultValue={parameters.get("stage") ?? ""} name="stage"><option value="">Tous stades</option><option value="idea">Idée</option><option value="prototype">Prototype</option><option value="mvp">MVP</option><option value="early">Démarrage</option><option value="growth">Croissance</option><option value="scale">Expansion</option></select></label><label><span className="sr-only">Pays</span><input defaultValue={parameters.get("country") ?? ""} maxLength={2} name="country" placeholder="Pays (ex. ZA)" /></label></>}
    <label><span className="sr-only">Tri</span><select defaultValue={parameters.get("sort") ?? "newest"} name="sort"><option value="newest">Plus récents</option><option value="title">Ordre alphabétique</option></select></label>
    <button className="btn btn-primary" type="submit"><Icon name="search-normal" size={18} /><span>Filtrer</span></button>
    {parameters.size > 2 ? <Link className="professional-directory__reset" href={basePath as Route}><Icon name="close-circle" size={18} /><span>Réinitialiser</span></Link> : null}
  </Form>;
}

function ProjectCard({ item }: { item: EcosystemProject }) {
  const href = `/projects/${item.slug}` as Route;
  const cover = ecosystemAssetURL(item.cover);
  const avatar = ecosystemAssetURL(item.owner.avatar);
  return <article className="ecosystem-card bg-white rounded-20">
    <Link aria-label={`Voir ${item.title}`} className="ecosystem-card__cover" href={href}>{cover ? <Image alt="" fill sizes="(max-width: 767px) 100vw, 380px" src={cover} unoptimized /> : <Icon name="folder-open" size={46} />}</Link>
    <div className="ecosystem-card__body"><div className="ecosystem-card__badges"><span className={`is-${item.origin}`}>{originLabels[item.origin]}</span>{item.looking_for_collaborators ? <span className="is-collaborating"><Icon name="people" size={14} />Collaborateurs recherchés</span> : null}</div><h2><Link href={href}>{item.title}</Link></h2><p className="ecosystem-card__summary">{item.summary || item.description || "Ce projet n’a pas encore ajouté de description."}</p><div className="ecosystem-card__skills">{item.skills.slice(0, 3).map((skill) => <span key={skill.public_id}>{skill.title}</span>)}</div><div className="ecosystem-card__footer"><span className="ecosystem-card__owner">{avatar ? <Image alt="" height={28} src={avatar} unoptimized width={28} /> : <Icon name="profile-circle" size={25} />}{item.owner.display_name}</span><span><Icon name="heart" size={14} />{item.metrics.reactions}<Icon name="message-text" size={14} />{item.metrics.comments}<Icon name="people" size={14} />{item.metrics.members}</span></div><Link className="btn btn-outline-primary btn-block" href={href}><Icon name="eye" size={18} />Voir les détails</Link></div>
  </article>;
}

function StartupCard({ item }: { item: EcosystemStartup }) {
  const href = `/startups/${item.slug}` as Route;
  const logo = ecosystemAssetURL(item.logo);
  return <article className="ecosystem-card ecosystem-card--startup bg-white rounded-20 p-18"><div className="ecosystem-startup-card__identity"><Link aria-label={`Voir ${item.name}`} className="ecosystem-startup-card__logo" href={href}>{logo ? <Image alt="" fill sizes="64px" src={logo} unoptimized /> : <Icon name="building-4" size={34} />}</Link><div><div className="ecosystem-card__badges"><span className="is-startup">{stageLabels[item.stage] ?? item.stage}</span>{item.sector ? <span>{item.sector}</span> : null}</div><h2><Link href={href}>{item.name}</Link></h2></div></div><p className="ecosystem-card__summary">{item.tagline || item.pitch || "Cette startup n’a pas encore ajouté de présentation."}</p>{item.country ? <p className="ecosystem-startup-card__country"><Icon name="location" size={15} />{item.country}</p> : null}<div className="ecosystem-card__stats"><span><Icon name="people" size={15} />{item.metrics.members} membres</span><span><Icon name="folder-open" size={15} />{item.metrics.projects} projets</span><span><Icon name="briefcase" size={15} />{item.metrics.opportunities} opportunités</span></div><Link className="btn btn-outline-primary btn-block mt-14" href={href}><Icon name="eye" size={18} />Voir les détails</Link></article>;
}

function Pagination({ basePath, current, last, parameters }: { basePath: string; current: number; last: number; parameters: URLSearchParams }) {
  if (last <= 1) return null;
  const hrefFor = (page: number) => { const next = new URLSearchParams(parameters); next.set("page", String(page)); next.delete("locale"); next.delete("per_page"); return `${basePath}?${next.toString()}` as Route; };
  return <nav aria-label="Pagination" className="professional-directory__pagination mt-20"><Link aria-disabled={current === 1} className={current === 1 ? "is-disabled" : ""} href={current === 1 ? basePath as Route : hrefFor(current - 1)}>‹</Link><span>Page {current} sur {last}</span><Link aria-disabled={current === last} className={current === last ? "is-disabled" : ""} href={current === last ? basePath as Route : hrefFor(current + 1)}>›</Link></nav>;
}
