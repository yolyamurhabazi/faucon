import type { Route } from "next";
import Image from "next/image";
import Link from "next/link";

import { EcosystemActions } from "@/components/ecosystem/EcosystemActions";
import { Icon } from "@/components/theme/Icon";
import { ecosystemAssetURL, safeExternalURL, type EcosystemProject } from "@/lib/ecosystem-api";

const originLabels = { startup: "Startup", freelance: "Freelance", personal: "Personnel" } as const;

export function ProjectWorkspace({ project }: { project: EcosystemProject }) {
  const cover = ecosystemAssetURL(project.cover);
  const avatar = ecosystemAssetURL(project.owner.avatar);
  const demoURL = safeExternalURL(project.demo_url);
  const repositoryURL = safeExternalURL(project.repository_url);
  const profileURL = project.owner.portfolio_slug ? `/portfolio/${project.owner.portfolio_slug}` as Route : null;

  return <main className="ecosystem-detail">
    <section className="ecosystem-detail__hero bg-white rounded-24">
      <div className="ecosystem-detail__cover">
        {cover ? <Image alt="" fill priority sizes="(max-width: 991px) 100vw, 760px" src={cover} unoptimized /> : <div className="ecosystem-detail__cover-fallback"><Icon name="folder-open" size={64} /></div>}
      </div>
      <div className="ecosystem-detail__hero-body">
        <div className="ecosystem-card__badges"><span className={`is-${project.origin}`}>{originLabels[project.origin]}</span>{project.looking_for_collaborators ? <span className="is-collaborating"><Icon name="people" size={14} />Collaborateurs recherchés</span> : null}</div>
        <h1>{project.title}</h1>
        {project.summary ? <p>{project.summary}</p> : null}
        <div className="ecosystem-detail__hero-actions"><EcosystemActions contactPublicID={project.owner.public_id} path={`/projects/${project.slug}`} />{demoURL ? <a className="btn btn-outline-primary" href={demoURL} rel="noopener noreferrer" target="_blank"><Icon name="eye" size={18} />Voir la démonstration</a> : null}{repositoryURL ? <a className="btn btn-outline-primary" href={repositoryURL} rel="noopener noreferrer" target="_blank"><Icon name="link-21" size={18} />Dépôt du projet</a> : null}</div>
      </div>
    </section>

    <div className="ecosystem-detail__layout mt-14">
      <div className="ecosystem-detail__main">
        <section className="bg-white rounded-20 p-22"><h2><Icon name="document" size={21} />À propos du projet</h2><p className="ecosystem-detail__text">{project.description || project.summary || "Ce projet n’a pas encore ajouté de description détaillée."}</p></section>
        <section className="bg-white rounded-20 p-22 mt-14"><div className="ecosystem-detail__heading"><h2><Icon name="award" size={21} />Compétences démontrées</h2><span>{project.skills.length}</span></div>{project.skills.length ? <div className="ecosystem-detail__skills">{project.skills.map((skill) => <article key={skill.public_id}><strong>{skill.title}</strong><span>Niveau cible {skill.target_level}/4</span></article>)}</div> : <p className="ecosystem-detail__empty">Aucune compétence publique associée.</p>}</section>
        {project.media.length ? <section className="bg-white rounded-20 p-22 mt-14"><h2><Icon name="video-play" size={21} />Galerie</h2><div className="ecosystem-detail__gallery">{project.media.map((media) => { const url = ecosystemAssetURL(media.url); return media.type === "image" ? <a href={url} key={media.public_id} rel="noopener noreferrer" target="_blank"><Image alt={media.title || "Média du projet"} height={180} src={url} unoptimized width={280} /></a> : <a className="ecosystem-detail__media-link" href={safeExternalURL(media.url) || url} key={media.public_id} rel="noopener noreferrer" target="_blank"><Icon name={media.type === "video" ? "video-play" : "document"} size={24} /><span>{media.title || "Consulter le média"}</span></a>; })}</div></section> : null}
        {project.members.length ? <section className="bg-white rounded-20 p-22 mt-14"><div className="ecosystem-detail__heading"><h2><Icon name="people" size={21} />Équipe</h2><span>{project.members.length}</span></div><div className="ecosystem-detail__people">{project.members.map((member) => <PersonCard key={`${member.person.public_id}-${member.role}`} person={member.person} subtitle={member.title || member.role} />)}</div></section> : null}
      </div>

      <aside className="ecosystem-detail__aside">
        <section className="bg-white rounded-20 p-18"><h2><Icon name="profile-circle" size={20} />Porteur du projet</h2><div className="ecosystem-detail__owner">{avatar ? <Image alt="" height={52} src={avatar} unoptimized width={52} /> : <span><Icon name="profile-circle" size={34} /></span>}<div><strong>{project.owner.display_name}</strong><small>{project.owner.professional_title || "Membre de la plateforme"}</small></div></div>{profileURL ? <Link className="btn btn-outline-primary btn-block mt-12" href={profileURL}><Icon name="eye" size={17} />Voir le portfolio</Link> : null}</section>
        {project.startup ? <section className="bg-white rounded-20 p-18 mt-14"><h2><Icon name="building-4" size={20} />Startup associée</h2><Link className="ecosystem-detail__related-link" href={`/startups/${project.startup.slug}` as Route}><span>{project.startup.name}</span><Icon name="arrow-right-1" size={17} /></Link></section> : null}
        <section className="ecosystem-detail__metrics bg-white rounded-20 p-18 mt-14"><h2><Icon name="eye" size={20} />Activité publique</h2><div><span><Icon name="heart" size={17} /><strong>{project.metrics.reactions}</strong><small>réactions</small></span><span><Icon name="message-text" size={17} /><strong>{project.metrics.comments}</strong><small>commentaires</small></span><span><Icon name="people" size={17} /><strong>{project.metrics.members}</strong><small>membres</small></span></div></section>
      </aside>
    </div>
  </main>;
}

function PersonCard({ person, subtitle }: { person: EcosystemProject["owner"]; subtitle: string }) {
  const avatar = ecosystemAssetURL(person.avatar);
  const body = <>{avatar ? <Image alt="" height={42} src={avatar} unoptimized width={42} /> : <span><Icon name="profile-circle" size={29} /></span>}<div><strong>{person.display_name}</strong><small>{subtitle}</small></div></>;
  return person.portfolio_slug ? <Link href={`/portfolio/${person.portfolio_slug}` as Route}>{body}</Link> : <div>{body}</div>;
}
