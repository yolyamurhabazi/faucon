import type { Route } from "next";
import Image from "next/image";
import Link from "next/link";

import { EcosystemActions } from "@/components/ecosystem/EcosystemActions";
import { Icon } from "@/components/theme/Icon";
import { ecosystemAssetURL, safeExternalURL, type EcosystemStartup } from "@/lib/ecosystem-api";

const stageLabels: Record<string, string> = { idea: "Idée", prototype: "Prototype", mvp: "MVP", early: "Démarrage", growth: "Croissance", scale: "Expansion" };
const tractionLabels: Record<string, string> = { learners: "apprenants", users: "utilisateurs", customers: "clients", pilot_partners: "partenaires pilotes", partners: "partenaires", revenue: "revenus" };

export function StartupWorkspace({ startup }: { startup: EcosystemStartup }) {
  const cover = ecosystemAssetURL(startup.cover);
  const logo = ecosystemAssetURL(startup.logo);
  const website = safeExternalURL(startup.website);
  const pitchDeck = startup.pitch_visibility === "public" ? safeExternalURL(startup.pitch_deck) || ecosystemAssetURL(startup.pitch_deck) : "";

  return <main className="ecosystem-detail ecosystem-detail--startup">
    <section className="ecosystem-detail__hero bg-white rounded-24">
      <div className="ecosystem-detail__cover">{cover ? <Image alt="" fill priority sizes="(max-width: 991px) 100vw, 760px" src={cover} unoptimized /> : <div className="ecosystem-detail__cover-fallback"><Icon name="building-4" size={64} /></div>}</div>
      <div className="ecosystem-detail__hero-body ecosystem-detail__startup-heading">
        <div className="ecosystem-detail__startup-logo">{logo ? <Image alt="" fill sizes="82px" src={logo} unoptimized /> : <Icon name="building-4" size={43} />}</div>
        <div className="ecosystem-detail__startup-title"><div className="ecosystem-card__badges"><span className="is-startup">{stageLabels[startup.stage] ?? startup.stage}</span>{startup.sector ? <span>{startup.sector}</span> : null}{startup.country ? <span><Icon name="location" size={13} />{startup.country}</span> : null}</div><h1>{startup.name}</h1>{startup.tagline ? <p>{startup.tagline}</p> : null}</div>
        <div className="ecosystem-detail__hero-actions"><EcosystemActions contactPublicID={startup.owner.public_id} path={`/startups/${startup.slug}`} />{website ? <a className="btn btn-outline-primary" href={website} rel="noopener noreferrer" target="_blank"><Icon name="link-21" size={18} />Site web</a> : null}{pitchDeck ? <a className="btn btn-outline-primary" href={pitchDeck} rel="noopener noreferrer" target="_blank"><Icon name="document-download" size={18} />Pitch deck</a> : null}</div>
      </div>
    </section>

    <section aria-label="Indicateurs de la startup" className="ecosystem-detail__summary-metrics mt-14"><article><Icon name="people" size={22} /><strong>{startup.metrics.members}</strong><span>membres</span></article><article><Icon name="folder-open" size={22} /><strong>{startup.metrics.projects}</strong><span>projets</span></article><article><Icon name="briefcase" size={22} /><strong>{startup.metrics.opportunities}</strong><span>opportunités</span></article></section>
    <div className="ecosystem-detail__layout mt-14">
      <div className="ecosystem-detail__main">
        <section className="bg-white rounded-20 p-22"><h2><Icon name="note-2" size={21} />Notre vision</h2><p className="ecosystem-detail__text">{startup.pitch || startup.tagline || "Cette startup n’a pas encore publié son pitch."}</p></section>
        {Object.keys(startup.traction).length ? <section className="bg-white rounded-20 p-22 mt-14"><h2><Icon name="award" size={21} />Traction</h2><div className="ecosystem-detail__traction">{Object.entries(startup.traction).map(([key, value]) => <article key={key}><strong>{formatTraction(value)}</strong><span>{tractionLabels[key] ?? key.replaceAll("_", " ")}</span></article>)}</div></section> : null}
        <section className="bg-white rounded-20 p-22 mt-14"><div className="ecosystem-detail__heading"><h2><Icon name="folder-open" size={21} />Projets</h2><span>{startup.projects.length}</span></div>{startup.projects.length ? <div className="ecosystem-detail__projects">{startup.projects.map((project) => { const projectCover = ecosystemAssetURL(project.cover); return <Link href={`/projects/${project.slug}` as Route} key={project.public_id}>{projectCover ? <Image alt="" height={92} src={projectCover} unoptimized width={150} /> : <span className="ecosystem-detail__project-icon"><Icon name="folder-open" size={30} /></span>}<div><strong>{project.title}</strong><small>{project.summary || "Découvrir ce projet"}</small></div><Icon name="arrow-right-1" size={17} /></Link>; })}</div> : <p className="ecosystem-detail__empty">Aucun projet public pour le moment.</p>}</section>
        {startup.jobs.length ? <section className="bg-white rounded-20 p-22 mt-14"><div className="ecosystem-detail__heading"><h2><Icon name="briefcase" size={21} />Emplois ouverts</h2><span>{startup.jobs.length}</span></div><div className="ecosystem-detail__projects">{startup.jobs.map((job) => <Link href={`/jobs/${job.slug}` as Route} key={job.public_id}><span className="ecosystem-detail__project-icon"><Icon name="briefcase" size={30} /></span><div><strong>{job.title}</strong><small>{job.summary || "Consulter cette opportunité"}</small></div><Icon name="arrow-right-1" size={17} /></Link>)}</div></section> : null}
        {startup.milestones.length ? <section className="bg-white rounded-20 p-22 mt-14"><div className="ecosystem-detail__heading"><h2><Icon name="calendar-tick" size={21} />Jalons</h2><span>{startup.milestones.length}</span></div><div className="ecosystem-detail__milestones">{startup.milestones.map((milestone) => <article key={milestone.public_id}><span className={milestone.completed_at ? "is-complete" : ""}><Icon name={milestone.completed_at ? "tick-circle" : "clock-1"} size={17} /></span><div><strong>{milestone.title}</strong>{milestone.description ? <p>{milestone.description}</p> : null}<small>{milestone.target_date || milestone.status}</small></div></article>)}</div></section> : null}
      </div>
      <aside className="ecosystem-detail__aside">
        <section className="bg-white rounded-20 p-18"><div className="ecosystem-detail__heading"><h2><Icon name="people" size={20} />Équipe</h2><span>{startup.members.length}</span></div>{startup.members.length ? <div className="ecosystem-detail__people ecosystem-detail__people--stacked">{startup.members.map((member) => <StartupPerson key={`${member.person.public_id}-${member.role}`} member={member} />)}</div> : <p className="ecosystem-detail__empty">Aucun membre public.</p>}</section>
        <section className="bg-white rounded-20 p-18 mt-14"><h2><Icon name="profile-circle" size={20} />Fondateur</h2><StartupPerson member={{ person: startup.owner, role: "Propriétaire" }} /></section>
      </aside>
    </div>
  </main>;
}

function StartupPerson({ member }: { member: EcosystemStartup["members"][number] }) {
  const avatar = ecosystemAssetURL(member.person.avatar);
  const content = <>{avatar ? <Image alt="" height={42} src={avatar} unoptimized width={42} /> : <span><Icon name="profile-circle" size={29} /></span>}<div><strong>{member.person.display_name}</strong><small>{member.title || member.role}</small></div></>;
  return member.person.portfolio_slug ? <Link href={`/portfolio/${member.person.portfolio_slug}` as Route}>{content}</Link> : <div>{content}</div>;
}

function formatTraction(value: unknown) {
  if (typeof value === "number") return new Intl.NumberFormat("fr-FR", { notation: value >= 10_000 ? "compact" : "standard" }).format(value);
  if (typeof value === "string") return value.slice(0, 80);
  if (typeof value === "boolean") return value ? "Oui" : "Non";
  return "—";
}
