/* eslint-disable @next/next/no-img-element -- imported LMS avatars may use the existing media store or an external storage adapter */

import type { Route } from "next";
import Link from "next/link";

import { Icon, type IconName } from "@/components/theme/Icon";
import type { ProfessionalDashboardData } from "@/lib/professional-dashboard-types";

const countCards: Array<{ key: keyof ProfessionalDashboardData["counts"]; label: string; href: Route; icon: IconName }> = [
  { key: "projects", label: "Projets", href: "/panel/professional/projects", icon: "folder-open" },
  { key: "applications", label: "Candidatures", href: "/panel/jobs/applications", icon: "document" },
  { key: "contracts", label: "Contrats", href: "/panel/freelance", icon: "briefcase" },
  { key: "certificates", label: "Certificats", href: "/panel/certificates/my-achievements", icon: "medal" },
  { key: "posts", label: "Publications", href: "/", icon: "note-2" },
  { key: "unread_messages", label: "Messages non lus", href: "/panel/professional/messages", icon: "message-notif" },
];

const checklistLabels: Record<keyof ProfessionalDashboardData["profile"]["checklist"], string> = {
  profile: "Créer le portfolio", title: "Ajouter un titre professionnel", summary: "Présenter votre profil", availability: "Préciser votre disponibilité", location: "Ajouter votre localisation", skill: "Ajouter une compétence", avatar: "Ajouter une photo",
};

export function ProfessionalDashboard({ initial }: { initial: ProfessionalDashboardData }) {
  const pendingTotal = initial.pending_actions.proposals_to_review + initial.pending_actions.contracts_to_accept + initial.pending_actions.milestones_to_review;
  const missing = Object.entries(initial.profile.checklist).filter(([, complete]) => !complete) as Array<[keyof typeof initial.profile.checklist, boolean]>;
  return <section className="professional-dashboard">
    <header className="professional-dashboard__hero">
      <div className="professional-dashboard__identity"><Avatar name={initial.account.display_name} path={initial.account.avatar}/><div><span>ESPACE PROFESSIONNEL</span><h1>Bonjour, {initial.account.display_name}</h1><p>{initial.profile.professional_title || "Pilotez votre profil, vos preuves et vos opportunités depuis un seul espace."}</p></div></div>
      <div className="professional-dashboard__hero-actions"><Link className="btn btn-outline-primary" href="/panel/professional/impact"><Icon name="status-up" size={18}/>Mon objectif</Link><Link className="btn btn-outline-primary" href="/panel/professional/network"><Icon name="people" size={18}/>Mon réseau</Link>{initial.profile.url ? <a className="btn btn-outline-primary" href={initial.profile.url}><Icon name="eye" size={18}/>Voir mon portfolio</a> : null}<Link className="btn btn-primary" href="/panel/professional/projects"><Icon name="add-square" size={18}/>Ajouter un projet</Link></div>
    </header>

    <div className="professional-dashboard__metrics">{countCards.map((card) => <Link className="professional-dashboard__metric" href={card.href} key={card.key}><span><Icon name={card.icon} size={21}/></span><div><strong>{initial.counts[card.key]}</strong><small>{card.label}</small></div><Icon name="arrow-right" size={17}/></Link>)}</div>

    <div className="professional-dashboard__grid">
      <article className="professional-dashboard__card professional-dashboard__completion"><div className="professional-dashboard__card-title"><div><Icon name="profile-circle" size={21}/><h2>Complétude du profil</h2></div><strong>{initial.profile.completion}%</strong></div><progress max="100" value={initial.profile.completion}/>{missing.length ? <ul>{missing.slice(0, 4).map(([key]) => <li key={key}><Icon name="arrow-right" size={15}/>{checklistLabels[key]}</li>)}</ul> : <p className="professional-dashboard__success"><Icon name="tick-circle" size={18}/>Votre profil essentiel est complet.</p>}<a href="/panel/professional/portfolio">Mettre à jour le portfolio</a></article>
      <article className="professional-dashboard__card"><div className="professional-dashboard__card-title"><div><Icon name="task-square" size={21}/><h2>Actions en attente</h2></div>{pendingTotal ? <strong>{pendingTotal}</strong> : null}</div><ActionRow count={initial.pending_actions.proposals_to_review} label="Propositions à examiner"/><ActionRow count={initial.pending_actions.contracts_to_accept} label="Contrats à accepter"/><ActionRow count={initial.pending_actions.milestones_to_review} label="Jalons à valider"/><Link className="professional-dashboard__card-link" href="/panel/freelance">Ouvrir l’espace freelance<Icon name="arrow-right" size={16}/></Link></article>
    </div>

    <div className="professional-dashboard__grid professional-dashboard__grid--wide">
      <article className="professional-dashboard__card"><div className="professional-dashboard__card-title"><div><Icon name="status-up" size={21}/><h2>Compétences visibles</h2></div><span>{initial.counts.verified_evidence} preuve{initial.counts.verified_evidence > 1 ? "s" : ""} vérifiée{initial.counts.verified_evidence > 1 ? "s" : ""}</span></div>{initial.skills.length ? <div className="professional-dashboard__skills">{initial.skills.map((skill) => <div key={skill.public_id}><div><strong>{skill.title}{skill.verified ? <Icon name="shield-tick" size={15}/> : null}</strong><small>Niveau {skill.level} · {skill.evidence_count} preuve{skill.evidence_count > 1 ? "s" : ""}</small></div><span>{skill.progress}%</span><progress max="100" value={skill.progress}/></div>)}</div> : <Empty icon="status-up" text="Ajoutez des compétences pour obtenir des recommandations plus précises."/>}</article>
      <article className="professional-dashboard__card"><div className="professional-dashboard__card-title"><div><Icon name="briefcase" size={21}/><h2>Emplois liés à vos compétences</h2></div><Link href="/jobs">Voir tout</Link></div>{initial.job_suggestions.length ? <div className="professional-dashboard__jobs">{initial.job_suggestions.map((job) => <a href={job.url} key={job.public_id}><div><strong>{job.title}</strong><small>{arrangement(job.work_arrangement)}{job.country ? ` · ${job.country}` : ""} · {job.matched_skills} compétence{job.matched_skills > 1 ? "s" : ""} reliée{job.matched_skills > 1 ? "s" : ""}</small></div><span>{job.skill_score}%<small>correspondance compétences</small></span></a>)}</div> : <Empty icon="briefcase" text="Les nouvelles opportunités compatibles apparaîtront ici."/>}</article>
    </div>

    <article className="professional-dashboard__card"><div className="professional-dashboard__card-title"><div><Icon name="folder-open" size={21}/><h2>Projets récents</h2></div><Link href="/panel/professional/projects">Gérer mes projets</Link></div>{initial.projects.length ? <div className="professional-dashboard__projects">{initial.projects.map((project) => <a href={project.url} key={project.public_id}><span>{project.visibility === "public" ? <Icon name="eye" size={18}/> : <Icon name="eye-slash" size={18}/>}</span><div><strong>{project.title}</strong><small>{project.status === "published" ? "Publié" : project.status === "archived" ? "Archivé" : "Brouillon"}{project.looking_for_collaborators ? " · Recherche des collaborateurs" : ""}</small></div><Icon name="arrow-right" size={17}/></a>)}</div> : <Empty icon="folder-open" text="Publiez votre première réalisation pour enrichir votre portfolio."/>}</article>
  </section>;
}

function ActionRow({ count, label }: { count: number; label: string }) { return <div className="professional-dashboard__action-row"><span>{label}</span><strong>{count}</strong></div>; }
function Empty({ icon, text }: { icon: IconName; text: string }) { return <div className="professional-dashboard__empty"><Icon name={icon} size={28}/><span>{text}</span></div>; }
function arrangement(value: string) { return value === "remote" ? "À distance" : value === "hybrid" ? "Hybride" : "Sur site"; }
function Avatar({ name, path }: { name: string; path?: string }) { return path ? <span className="professional-dashboard__avatar"><img alt="" src={assetURL(path)}/></span> : <span className="professional-dashboard__avatar professional-dashboard__avatar--initials">{name.split(/\s+/).slice(0, 2).map((part) => part[0]?.toUpperCase()).join("")}</span>; }
function assetURL(value: string) { return /^https?:\/\//i.test(value) ? value : `/${value.replace(/^\/+/, "")}`; }
