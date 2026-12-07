"use client";

/* eslint-disable @next/next/no-img-element -- startup media may come from the legacy file manager or an external HTTPS URL */

import { useState, type FormEvent } from "react";
import Link from "next/link";

import { Icon } from "@/components/theme/Icon";
import type { IncubationProgram, ManagedStartup, MentorshipSession, StartupMutation, StartupWorkspaceData, StartupWorkspaceEnvelope } from "@/lib/startup-workspace-types";

const emptyStartup = { name: "", tagline: "", pitch: "", sector: "", stage: "idea", country: "", website: "", logo: "", cover_image: "" };
const emptyProgram = { title: "", description: "", applications_open_at: "", applications_close_at: "", starts_at: "", ends_at: "", capacity: 0 };
const emptyMentorship = { startup_id: "", program_id: "", mentor_email: "", scheduled_at: "", duration_minutes: 60, meeting_link: "", agenda: "" };

function csrfToken() {
  const value = document.cookie.split("; ").find((item) => item.startsWith("lms_csrf_v3="));
  return value ? decodeURIComponent(value.slice(value.indexOf("=") + 1)) : "";
}

async function request<T>(path: string, init: RequestInit = {}) {
  const headers = new Headers(init.headers);
  headers.set("Accept", "application/json");
  if (init.method === "POST") {
    headers.set("Content-Type", "application/json");
    headers.set("X-CSRF-Token", csrfToken());
    headers.set("Idempotency-Key", crypto.randomUUID());
  }
  const response = await fetch(path, { ...init, headers, credentials: "same-origin", cache: "no-store" });
  const payload = await response.json() as StartupWorkspaceEnvelope<T>;
  if (response.status === 401) window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: location.pathname } }));
  if (!response.ok || !payload.success || payload.data === undefined) throw new Error(payload.error?.message ?? "Action impossible pour le moment.");
  return payload.data;
}

export function StartupWorkspace({ initial }: { initial: StartupWorkspaceData }) {
  const [workspace, setWorkspace] = useState(initial);
  const [form, setForm] = useState(emptyStartup);
  const [programForm, setProgramForm] = useState(emptyProgram);
  const [mentorshipForm, setMentorshipForm] = useState(emptyMentorship);
  const [busy, setBusy] = useState("");
  const [message, setMessage] = useState("");

  const refresh = async () => setWorkspace(await request<StartupWorkspaceData>("/api/v3/me/startups"));

  const mutate = async (key: string, path: string, body: object, success: string) => {
    if (busy) return false;
    setBusy(key); setMessage("");
    try {
      await request<StartupMutation>(path, { method: "POST", body: JSON.stringify(body) });
      await refresh();
      setMessage(success);
      return true;
    } catch (error) {
      setMessage(error instanceof Error ? error.message : "Action impossible.");
      return false;
    } finally { setBusy(""); }
  };

  const create = async (event: FormEvent) => {
    event.preventDefault();
    if (!form.name.trim()) return;
    const created = await mutate("create", "/api/v3/me/startups", { ...form, country: form.country.toUpperCase() }, "Votre startup est publiée et son équipe propriétaire est prête.");
    if (created) setForm(emptyStartup);
  };

  const createProgram = async (event: FormEvent) => {
    event.preventDefault();
    if (!programForm.title.trim()) return;
    const created = await mutate("program", "/api/v3/me/startups/programs", programForm, "Le programme d’incubation est ouvert aux candidatures.");
    if (created) setProgramForm(emptyProgram);
  };

  const createMentorship = async (event: FormEvent) => {
    event.preventDefault();
    if (!mentorshipForm.startup_id || !mentorshipForm.mentor_email.trim() || !mentorshipForm.scheduled_at) return;
    const scheduled = new Date(mentorshipForm.scheduled_at);
    if (Number.isNaN(scheduled.getTime())) return;
    const created = await mutate("mentorship", `/api/v3/me/startups/${mentorshipForm.startup_id}/mentorship-sessions`, { ...mentorshipForm, scheduled_at: scheduled.toISOString() }, "La session de mentorat est planifiée et visible par les participants.");
    if (created) setMentorshipForm(emptyMentorship);
  };

  const eligibleStartups = workspace.startups.filter((startup) => startup.can_manage_members);
  const mentorshipStartups = Array.from(new Map([
    ...eligibleStartups.map((startup) => [startup.public_id, { public_id: startup.public_id, name: startup.name }] as const),
    ...workspace.programs.flatMap((program) => program.can_manage ? program.applications.filter((application) => application.status === "accepted").map((application) => [application.startup_id, { public_id: application.startup_id, name: application.startup_name }] as const) : []),
  ]).values());
  const mentorshipPrograms = workspace.programs.filter((program) => [...program.my_applications, ...program.applications].some((application) => application.startup_id === mentorshipForm.startup_id && application.status === "accepted"));
  const selectedStartupIsManaged = eligibleStartups.some((startup) => startup.public_id === mentorshipForm.startup_id);

  return <section aria-busy={Boolean(busy)} className="startup-workspace">
    <header className="startup-workspace__heading"><div><span>ENTREPRENEURIAT ET ÉQUIPE</span><h1><Icon name="building-4" size={27}/>Mes startups</h1><p>Créez une startup, invitez votre équipe et suivez ses jalons sans quitter le tableau de bord.</p></div><Link className="btn btn-outline-primary" href="/startups"><Icon name="eye" size={18}/>Explorer les startups</Link></header>
    {message ? <p className="startup-workspace__notice" role="status">{message}</p> : null}
    {workspace.invitations.length ? <section className="startup-invitations"><div className="startup-workspace__section-title"><Icon name="user-add" size={21}/><div><strong>Invitations reçues</strong><small>Votre consentement est requis avant de rejoindre une équipe.</small></div></div><div>{workspace.invitations.map((startup) => <article key={startup.public_id}><div><strong>{startup.name}</strong><span>{roleLabel(startup.role)}{startup.sector ? ` · ${startup.sector}` : ""}</span></div><div><button className="btn btn-primary btn-sm" disabled={Boolean(busy)} onClick={() => void mutate(`accept-${startup.public_id}`, `/api/v3/me/startups/${startup.public_id}/invitation-response`, { action: "accept" }, `Vous avez rejoint ${startup.name}.`)} type="button"><Icon name="tick-circle" size={16}/>Accepter</button><button className="btn btn-outline-danger btn-sm" disabled={Boolean(busy)} onClick={() => void mutate(`decline-${startup.public_id}`, `/api/v3/me/startups/${startup.public_id}/invitation-response`, { action: "decline" }, `Invitation de ${startup.name} refusée.`)} type="button"><Icon name="close-circle" size={16}/>Refuser</button></div></article>)}</div></section> : null}
    <div className="startup-workspace__layout">
      <form className="startup-editor" onSubmit={(event) => void create(event)}>
        <div className="startup-workspace__section-title"><Icon name="add-square" size={22}/><div><strong>Nouvelle startup</strong><small>Le propriétaire est automatiquement ajouté comme membre actif.</small></div></div>
        <label><span>Nom *</span><input maxLength={160} onChange={(event) => setForm({ ...form, name: event.target.value })} required value={form.name}/></label>
        <label><span>Slogan</span><input maxLength={255} onChange={(event) => setForm({ ...form, tagline: event.target.value })} placeholder="Votre promesse en une phrase" value={form.tagline}/></label>
        <label><span>Pitch</span><textarea maxLength={20000} onChange={(event) => setForm({ ...form, pitch: event.target.value })} placeholder="Problème, solution, marché et impact" rows={6} value={form.pitch}/></label>
        <div className="startup-editor__two"><label><span>Secteur</span><input maxLength={120} onChange={(event) => setForm({ ...form, sector: event.target.value })} placeholder="EdTech" value={form.sector}/></label><label><span>Stade</span><select onChange={(event) => setForm({ ...form, stage: event.target.value })} value={form.stage}><option value="idea">Idée</option><option value="prototype">Prototype</option><option value="mvp">MVP</option><option value="early">Démarrage</option><option value="growth">Croissance</option><option value="scale">Passage à l’échelle</option></select></label></div>
        <div className="startup-editor__two"><label><span>Pays</span><input maxLength={2} onChange={(event) => setForm({ ...form, country: event.target.value.toUpperCase().replace(/[^A-Z]/g, "") })} placeholder="CD" value={form.country}/></label><label><span>Site Web</span><input maxLength={255} onChange={(event) => setForm({ ...form, website: event.target.value })} placeholder="https://…" type="url" value={form.website}/></label></div>
        <label><span>Logo</span><input maxLength={500} onChange={(event) => setForm({ ...form, logo: event.target.value })} placeholder="https://… ou /store/…" value={form.logo}/></label>
        <label><span>Image de couverture</span><input maxLength={500} onChange={(event) => setForm({ ...form, cover_image: event.target.value })} placeholder="https://… ou /store/…" value={form.cover_image}/></label>
        <button className="btn btn-primary" disabled={Boolean(busy) || !form.name.trim()} type="submit"><Icon name="send-2" size={18}/>{busy === "create" ? "Publication…" : "Créer la startup"}</button>
      </form>
      <div className="managed-startups"><div className="managed-startups__summary"><strong>{workspace.startups.length} startup{workspace.startups.length > 1 ? "s" : ""}</strong><span>Équipes et jalons privés</span></div>{workspace.startups.map((startup) => <StartupCard busy={Boolean(busy)} key={startup.public_id} mutate={mutate} startup={startup}/>) }{!workspace.startups.length ? <div className="managed-startups__empty"><Icon name="building-4" size={34}/><strong>Lancez votre première startup.</strong><span>Votre équipe, vos projets et vos opportunités seront reliés ici.</span></div> : null}</div>
    </div>
    <section className="incubation-workspace"><div className="startup-workspace__section-title"><Icon name="teacher" size={22}/><div><strong>Programmes d’incubation</strong><small>Candidatures reliées aux startups que vous administrez.</small></div></div>{workspace.can_create_programs ? <form className="incubation-program-editor" onSubmit={(event) => void createProgram(event)}><label><span>Titre *</span><input maxLength={160} onChange={(event) => setProgramForm({ ...programForm, title: event.target.value })} required value={programForm.title}/></label><label><span>Description</span><textarea maxLength={20000} onChange={(event) => setProgramForm({ ...programForm, description: event.target.value })} rows={3} value={programForm.description}/></label><div className="incubation-program-editor__dates"><label><span>Ouverture</span><input onChange={(event) => setProgramForm({ ...programForm, applications_open_at: event.target.value })} type="date" value={programForm.applications_open_at}/></label><label><span>Clôture</span><input min={programForm.applications_open_at} onChange={(event) => setProgramForm({ ...programForm, applications_close_at: event.target.value })} type="date" value={programForm.applications_close_at}/></label><label><span>Début</span><input onChange={(event) => setProgramForm({ ...programForm, starts_at: event.target.value })} type="date" value={programForm.starts_at}/></label><label><span>Fin</span><input min={programForm.starts_at} onChange={(event) => setProgramForm({ ...programForm, ends_at: event.target.value })} type="date" value={programForm.ends_at}/></label><label><span>Capacité</span><input max={10000} min={0} onChange={(event) => setProgramForm({ ...programForm, capacity: Number(event.target.value) || 0 })} type="number" value={programForm.capacity || ""}/></label></div><button className="btn btn-primary" disabled={Boolean(busy) || !programForm.title.trim()} type="submit"><Icon name="send-2" size={17}/>{busy === "program" ? "Ouverture…" : "Ouvrir le programme"}</button></form> : null}<div className="incubation-programs">{workspace.programs.map((program) => <ProgramCard busy={Boolean(busy)} eligible={eligibleStartups} key={program.public_id} mutate={mutate} program={program}/>)}{!workspace.programs.length ? <div className="managed-startups__empty"><Icon name="teacher" size={32}/><strong>Aucun programme ouvert.</strong><span>Les futurs appels à candidatures apparaîtront ici.</span></div> : null}</div></section>
    <section className="mentorship-workspace"><div className="startup-workspace__section-title"><Icon name="people" size={22}/><div><strong>Mentorat</strong><small>Planifiez et suivez les sessions réservées à votre équipe.</small></div></div>{mentorshipStartups.length ? <form className="mentorship-editor" onSubmit={(event) => void createMentorship(event)}><div className="startup-editor__two"><label><span>Startup *</span><select onChange={(event) => { const startupID = event.target.value; const managed = eligibleStartups.some((startup) => startup.public_id === startupID); const acceptedProgram = workspace.programs.find((program) => [...program.my_applications, ...program.applications].some((application) => application.startup_id === startupID && application.status === "accepted")); setMentorshipForm({ ...mentorshipForm, startup_id: startupID, program_id: managed ? "" : (acceptedProgram?.public_id ?? "") }); }} required value={mentorshipForm.startup_id}><option value="">Sélectionner</option>{mentorshipStartups.map((startup) => <option key={startup.public_id} value={startup.public_id}>{startup.name}</option>)}</select></label><label><span>Programme accepté</span><select onChange={(event) => setMentorshipForm({ ...mentorshipForm, program_id: event.target.value })} required={!selectedStartupIsManaged} value={mentorshipForm.program_id}>{selectedStartupIsManaged ? <option value="">Session indépendante</option> : null}{mentorshipPrograms.map((program) => <option key={program.public_id} value={program.public_id}>{program.title}</option>)}</select></label></div><div className="startup-editor__two"><label><span>E-mail du mentor *</span><input maxLength={254} onChange={(event) => setMentorshipForm({ ...mentorshipForm, mentor_email: event.target.value })} required type="email" value={mentorshipForm.mentor_email}/></label><label><span>Date et heure *</span><input onChange={(event) => setMentorshipForm({ ...mentorshipForm, scheduled_at: event.target.value })} required type="datetime-local" value={mentorshipForm.scheduled_at}/></label></div><div className="startup-editor__two"><label><span>Durée (minutes)</span><input max={480} min={15} onChange={(event) => setMentorshipForm({ ...mentorshipForm, duration_minutes: Number(event.target.value) || 60 })} type="number" value={mentorshipForm.duration_minutes}/></label><label><span>Lien de réunion</span><input maxLength={1000} onChange={(event) => setMentorshipForm({ ...mentorshipForm, meeting_link: event.target.value })} placeholder="https://…" type="url" value={mentorshipForm.meeting_link}/></label></div><label><span>Ordre du jour</span><textarea maxLength={5000} onChange={(event) => setMentorshipForm({ ...mentorshipForm, agenda: event.target.value })} rows={3} value={mentorshipForm.agenda}/></label><button className="btn btn-primary" disabled={Boolean(busy) || !mentorshipForm.startup_id || (!selectedStartupIsManaged && !mentorshipForm.program_id) || !mentorshipForm.mentor_email || !mentorshipForm.scheduled_at} type="submit"><Icon name="calendar-tick" size={17}/>{busy === "mentorship" ? "Planification…" : "Planifier la session"}</button></form> : null}<div className="mentorship-sessions">{workspace.mentorship_sessions.map((session) => <MentorshipCard busy={Boolean(busy)} key={session.public_id} mutate={mutate} session={session}/>) }{!workspace.mentorship_sessions.length ? <div className="managed-startups__empty"><Icon name="people" size={32}/><strong>Aucune session planifiée.</strong><span>Les sessions autorisées apparaîtront ici.</span></div> : null}</div></section>
  </section>;
}

function ProgramCard({ program, eligible, busy, mutate }: { program: IncubationProgram; eligible: ManagedStartup[]; busy: boolean; mutate: (key: string, path: string, body: object, success: string) => Promise<boolean> }) {
  const [startupID, setStartupID] = useState(eligible[0]?.public_id ?? "");
  const [motivation, setMotivation] = useState("");
  const apply = async (event: FormEvent) => { event.preventDefault(); if (!startupID || !motivation.trim()) return; if (await mutate(`application-${program.public_id}`, `/api/v3/me/startups/programs/${program.public_id}/applications`, { startup_id: startupID, motivation }, `Candidature transmise à ${program.title}.`)) setMotivation(""); };
  const decide = (applicationID: string, status: "shortlisted" | "accepted" | "rejected") => mutate(`decision-${applicationID}`, `/api/v3/me/startups/programs/${program.public_id}/applications/${applicationID}/decision`, { status }, `La candidature est ${status === "accepted" ? "acceptée" : status === "rejected" ? "refusée" : "présélectionnée"}.`);
  return <article className="incubation-program-card">
    <header><div><span>{program.status === "active" ? "Programme actif" : "Candidatures ouvertes"}</span><h2>{program.title}</h2><p>{program.organization_name}</p></div><strong>{program.applications_count} candidature{program.applications_count > 1 ? "s" : ""}</strong></header>
    {program.description ? <p>{program.description}</p> : null}
    <div className="incubation-program-card__dates">{program.applications_close_at ? <span><Icon name="calendar-tick" size={15}/>Clôture {formatDate(program.applications_close_at)}</span> : null}{program.starts_at ? <span><Icon name="calendar" size={15}/>Début {formatDate(program.starts_at)}</span> : null}{program.capacity ? <span><Icon name="people" size={15}/>{program.capacity} places</span> : null}</div>
    {program.my_applications.length ? <div className="incubation-program-card__applications">{program.my_applications.map((application) => <span key={application.public_id}>{application.startup_name}<strong>{applicationStatus(application.status)}</strong></span>)}</div> : null}
    {program.can_manage && program.applications.length ? <div className="incubation-review"><strong>Candidatures à examiner</strong>{program.applications.map((application) => <article key={application.public_id}><div><b>{application.startup_name}</b><small>{application.motivation}</small></div><span>{applicationStatus(application.status)}</span><div><button aria-label="Présélectionner" disabled={busy} onClick={() => void decide(application.public_id, "shortlisted")} type="button"><Icon name="eye" size={16}/></button><button aria-label="Accepter" disabled={busy} onClick={() => void decide(application.public_id, "accepted")} type="button"><Icon name="tick-circle" size={16}/></button><button aria-label="Refuser" disabled={busy} onClick={() => void decide(application.public_id, "rejected")} type="button"><Icon name="close-circle" size={16}/></button></div></article>)}</div> : null}
    {eligible.length ? <details><summary><Icon name="send-2" size={16}/>Candidater</summary><form onSubmit={(event) => void apply(event)}><select onChange={(event) => setStartupID(event.target.value)} value={startupID}>{eligible.map((startup) => <option key={startup.public_id} value={startup.public_id}>{startup.name}</option>)}</select><textarea maxLength={10000} onChange={(event) => setMotivation(event.target.value)} placeholder="Motivation et objectifs" required rows={3} value={motivation}/><button className="btn btn-outline-primary btn-sm" disabled={busy || !motivation.trim()} type="submit"><Icon name="send-2" size={16}/>Envoyer la candidature</button></form></details> : null}
  </article>;
}

function MentorshipCard({ session, busy, mutate }: { session: MentorshipSession; busy: boolean; mutate: (key: string, path: string, body: object, success: string) => Promise<boolean> }) {
  const [notes, setNotes] = useState(session.notes ?? "");
  const update = (status: "scheduled" | "completed" | "canceled") => mutate(`mentorship-${session.public_id}`, `/api/v3/me/startups/mentorship-sessions/${session.public_id}/status`, { status, notes }, `La session est maintenant ${status === "completed" ? "terminée" : status === "canceled" ? "annulée" : "planifiée"}.`);
  return <article className="mentorship-card"><header><div><span>{sessionStatus(session.status)}</span><h2>{session.startup_name}</h2><p>Mentor : {session.mentor_name}</p></div><time dateTime={session.scheduled_at}>{formatDateTime(session.scheduled_at)}</time></header>{session.program_title ? <p><Icon name="teacher" size={15}/>{session.program_title}</p> : null}{session.agenda ? <p className="mentorship-card__agenda">{session.agenda}</p> : null}<div className="mentorship-card__meta"><span><Icon name="clock-1" size={15}/>{session.duration_minutes} min</span>{session.meeting_link && session.status === "scheduled" ? <a href={session.meeting_link} rel="noreferrer" target="_blank"><Icon name="video-play" size={15}/>Rejoindre</a> : null}</div>{session.can_manage ? <details><summary><Icon name="edit-2" size={16}/>Compte rendu et statut</summary><textarea maxLength={20000} onChange={(event) => setNotes(event.target.value)} placeholder="Notes privées des participants" rows={3} value={notes}/><div><button className="btn btn-outline-primary btn-sm" disabled={busy} onClick={() => void update("completed")} type="button"><Icon name="tick-circle" size={16}/>Terminer</button><button className="btn btn-outline-danger btn-sm" disabled={busy} onClick={() => void update("canceled")} type="button"><Icon name="close-circle" size={16}/>Annuler</button></div></details> : null}</article>;
}

function StartupCard({ startup, busy, mutate }: { startup: ManagedStartup; busy: boolean; mutate: (key: string, path: string, body: object, success: string) => Promise<boolean> }) {
  const [imageFailed, setImageFailed] = useState(false);
  const [invite, setInvite] = useState({ email: "", role: "member", title: "" });
  const [milestone, setMilestone] = useState({ title: "", description: "", target_date: "", status: "planned" });
  const cover = assetURL(startup.cover || startup.logo);
  const sendInvitation = async (event: FormEvent) => { event.preventDefault(); if (!invite.email.trim()) return; if (await mutate(`invite-${startup.public_id}`, `/api/v3/me/startups/${startup.public_id}/invitations`, invite, `Invitation envoyée pour ${startup.name}.`)) setInvite({ email: "", role: "member", title: "" }); };
  const addMilestone = async (event: FormEvent) => { event.preventDefault(); if (!milestone.title.trim()) return; if (await mutate(`milestone-${startup.public_id}`, `/api/v3/me/startups/${startup.public_id}/milestones`, milestone, `Nouveau jalon ajouté à ${startup.name}.`)) setMilestone({ title: "", description: "", target_date: "", status: "planned" }); };
  return <article className="managed-startup-card">
    <div className="managed-startup-card__cover">{cover && !imageFailed ? <img alt="" loading="lazy" onError={() => setImageFailed(true)} src={cover}/> : <Icon name="building-4" size={32}/>}<span>{stageLabel(startup.stage)}</span></div>
    <div className="managed-startup-card__body"><div className="managed-startup-card__title"><div><h2>{startup.name}</h2><p>{startup.tagline || "Startup professionnelle"}</p></div><a aria-label={`Voir ${startup.name}`} href={startup.public_url}><Icon name="arrow-right" size={18}/></a></div>
      <div className="managed-startup-card__meta"><span><Icon name="profile-2user" size={15}/>{startup.members.filter((member) => member.status === "active").length} membres</span><span><Icon name="folder-open" size={15}/>{startup.projects_count} projets</span><span><Icon name="briefcase" size={15}/>{startup.open_jobs_count} emplois</span></div>
      {startup.pitch ? <p className="managed-startup-card__pitch">{startup.pitch}</p> : null}
      <div className="managed-startup-card__members">{startup.members.map((member) => <span className={member.status !== "active" ? "is-pending" : ""} key={member.public_id}>{member.name}<small>{roleLabel(member.role)}{member.status === "invited" ? " · invité" : ""}</small></span>)}</div>
      {startup.milestones.length ? <div className="managed-startup-card__milestones">{startup.milestones.map((item) => <div key={item.public_id}><Icon name={item.status === "completed" ? "tick-circle" : "calendar-tick"} size={17}/><span><strong>{item.title}</strong><small>{milestoneStatus(item.status)}{item.target_date ? ` · ${formatDate(item.target_date)}` : ""}</small></span></div>)}</div> : null}
      {startup.can_manage_members ? <details><summary><Icon name="user-add" size={17}/>Inviter un membre</summary><form onSubmit={(event) => void sendInvitation(event)}><input maxLength={254} onChange={(event) => setInvite({ ...invite, email: event.target.value })} placeholder="membre@exemple.com" required type="email" value={invite.email}/><div className="startup-editor__two"><select onChange={(event) => setInvite({ ...invite, role: event.target.value })} value={invite.role}><option value="member">Membre</option><option value="admin">Administrateur</option><option value="editor">Éditeur</option><option value="recruiter">Recruteur</option><option value="finance">Finance</option></select><input maxLength={120} onChange={(event) => setInvite({ ...invite, title: event.target.value })} placeholder="Titre dans l’équipe" value={invite.title}/></div><button className="btn btn-outline-primary btn-sm" disabled={busy} type="submit"><Icon name="send-2" size={16}/>Envoyer</button></form></details> : null}
      {startup.can_manage_content ? <details><summary><Icon name="calendar-tick" size={17}/>Ajouter un jalon</summary><form onSubmit={(event) => void addMilestone(event)}><input maxLength={160} onChange={(event) => setMilestone({ ...milestone, title: event.target.value })} placeholder="Titre du jalon" required value={milestone.title}/><textarea maxLength={5000} onChange={(event) => setMilestone({ ...milestone, description: event.target.value })} placeholder="Résultat attendu" rows={2} value={milestone.description}/><div className="startup-editor__two"><input onChange={(event) => setMilestone({ ...milestone, target_date: event.target.value })} type="date" value={milestone.target_date}/><select onChange={(event) => setMilestone({ ...milestone, status: event.target.value })} value={milestone.status}><option value="planned">Planifié</option><option value="in_progress">En cours</option><option value="completed">Terminé</option><option value="blocked">Bloqué</option></select></div><button className="btn btn-outline-primary btn-sm" disabled={busy} type="submit"><Icon name="add-square" size={16}/>Ajouter</button></form></details> : null}
    </div>
  </article>;
}

function assetURL(value?: string) { if (!value) return ""; if (/^https?:\/\//i.test(value)) return value; return `/${value.replace(/^\/+/, "")}`; }
function stageLabel(value: ManagedStartup["stage"]) { return value === "idea" ? "Idée" : value === "prototype" ? "Prototype" : value === "mvp" ? "MVP" : value === "early" ? "Démarrage" : value === "growth" ? "Croissance" : "Échelle"; }
function roleLabel(value: string) { return value === "owner" ? "Propriétaire" : value === "admin" ? "Administrateur" : value === "editor" ? "Éditeur" : value === "recruiter" ? "Recruteur" : value === "finance" ? "Finance" : "Membre"; }
function milestoneStatus(value: string) { return value === "in_progress" ? "En cours" : value === "completed" ? "Terminé" : value === "blocked" ? "Bloqué" : "Planifié"; }
function applicationStatus(value: string) { return value === "shortlisted" ? "Présélectionnée" : value === "accepted" ? "Acceptée" : value === "rejected" ? "Refusée" : value === "withdrawn" ? "Retirée" : "Soumise"; }
function formatDate(value: string) { const date = new Date(`${value}T00:00:00Z`); return Number.isNaN(date.getTime()) ? value : new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeZone: "UTC" }).format(date); }
function sessionStatus(value: MentorshipSession["status"]) { return value === "completed" ? "Terminée" : value === "canceled" ? "Annulée" : "Planifiée"; }
function formatDateTime(value: string) { const date = new Date(value); return Number.isNaN(date.getTime()) ? value : new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short" }).format(date); }
