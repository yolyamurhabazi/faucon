"use client";

/* eslint-disable @next/next/no-img-element -- legacy project covers can be external or served by the existing LMS media store */

import { useState, type FormEvent } from "react";
import Link from "next/link";

import { Icon } from "@/components/theme/Icon";
import type { ManagedProject, ProjectEnvelope, ProjectWorkspaceData } from "@/lib/project-workspace-types";

const emptyForm = { title: "", summary: "", description: "", cover_image: "", demo_url: "", repository_url: "", visibility: "public", looking_for_collaborators: false };

function csrfToken() {
  const value = document.cookie.split("; ").find((item) => item.startsWith("lms_csrf_v3="));
  return value ? decodeURIComponent(value.slice(value.indexOf("=") + 1)) : "";
}

async function request<T>(url: string, init: RequestInit = {}) {
  const headers = new Headers(init.headers);
  headers.set("Accept", "application/json");
  if (init.method === "POST") {
    headers.set("Content-Type", "application/json");
    headers.set("X-CSRF-Token", csrfToken());
    headers.set("Idempotency-Key", crypto.randomUUID());
  }
  const response = await fetch(url, { ...init, headers, credentials: "same-origin", cache: "no-store" });
  const payload = await response.json() as ProjectEnvelope<T>;
  if (response.status === 401) window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: location.pathname + location.search } }));
  if (!response.ok || !payload.success || payload.data === undefined) throw new Error(payload.error?.message ?? "Action impossible pour le moment.");
  return payload;
}

export function ProjectWorkspace({ initial }: { initial: ProjectWorkspaceData }) {
  const [projects, setProjects] = useState(initial.projects);
  const [pagination, setPagination] = useState(initial.pagination);
  const [form, setForm] = useState(emptyForm);
  const [busy, setBusy] = useState(false);
  const [pageBusy, setPageBusy] = useState(false);
  const [message, setMessage] = useState("");

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!form.title.trim() || busy) return;
    setBusy(true); setMessage("");
    try {
      const payload = await request<{ project: ManagedProject; reused: boolean }>("/api/v3/me/projects", { method: "POST", body: JSON.stringify(form) });
      setProjects((current) => current.some((item) => item.public_id === payload.data!.project.public_id) ? current : [payload.data!.project, ...current].slice(0, pagination.per_page));
      setPagination((current) => {
        const total = current.total + (payload.data!.reused ? 0 : 1);
        return { ...current, total, last_page: Math.max(1, Math.ceil(total / current.per_page)) };
      });
      setForm(emptyForm);
      setMessage("Votre projet est publié et visible dans votre espace.");
    } catch (error) { setMessage(error instanceof Error ? error.message : "Publication impossible."); }
    finally { setBusy(false); }
  };

  const loadPage = async (page: number) => {
    if (pageBusy || page < 1 || page > pagination.last_page) return;
    setPageBusy(true); setMessage("");
    try {
      const payload = await request<ManagedProject[]>(`/api/v3/me/projects?page=${page}&per_page=${pagination.per_page}`);
      const nextPagination = payload.meta?.pagination;
      if (!nextPagination) throw new Error("Pagination invalide.");
      setProjects(payload.data!); setPagination(nextPagination);
      history.pushState({ projectPage: page }, "", page === 1 ? "/panel/professional/projects" : `/panel/professional/projects?page=${page}`);
      document.querySelector("#managed-projects-title")?.scrollIntoView({ behavior: "smooth", block: "start" });
    } catch (error) { setMessage(error instanceof Error ? error.message : "Chargement impossible."); }
    finally { setPageBusy(false); }
  };

  return <section className="project-workspace" aria-busy={busy || pageBusy}>
    <header className="project-workspace__heading"><div><span>PORTFOLIO PROFESSIONNEL</span><h1 id="managed-projects-title"><Icon name="folder-open" size={27}/>Mes projets</h1><p>Publiez vos réalisations sans quitter votre tableau de bord.</p></div><Link className="btn btn-outline-primary" href="/projects"><Icon name="eye" size={18}/>Explorer les projets</Link></header>
    <div className="project-workspace__layout">
      <form className="project-editor" onSubmit={submit}>
        <div className="project-editor__title"><Icon name="add-square" size={23}/><div><strong>Nouveau projet</strong><small>Les champs privés ne seront jamais exposés par l’annuaire.</small></div></div>
        <label><span>Titre *</span><input maxLength={160} onChange={(event) => setForm({ ...form, title: event.target.value })} placeholder="Ex. Application de suivi pédagogique" required value={form.title}/></label>
        <label><span>Résumé</span><textarea maxLength={600} onChange={(event) => setForm({ ...form, summary: event.target.value })} placeholder="Expliquez la valeur du projet en quelques lignes" rows={3} value={form.summary}/></label>
        <label><span>Description</span><textarea maxLength={12000} onChange={(event) => setForm({ ...form, description: event.target.value })} placeholder="Objectifs, démarche, technologies et résultats" rows={6} value={form.description}/></label>
        <label><span>Image de couverture</span><input maxLength={500} onChange={(event) => setForm({ ...form, cover_image: event.target.value })} placeholder="https://… ou /store/…" value={form.cover_image}/></label>
        <div className="project-editor__two"><label><span>Lien de démonstration</span><input maxLength={255} onChange={(event) => setForm({ ...form, demo_url: event.target.value })} placeholder="https://…" type="url" value={form.demo_url}/></label><label><span>Dépôt du code</span><input maxLength={255} onChange={(event) => setForm({ ...form, repository_url: event.target.value })} placeholder="https://…" type="url" value={form.repository_url}/></label></div>
        <div className="project-editor__two"><label><span>Visibilité</span><select onChange={(event) => setForm({ ...form, visibility: event.target.value })} value={form.visibility}><option value="public">Public</option><option value="connections">Connexions</option><option value="members">Membres</option><option value="private">Privé</option></select></label><label className="project-editor__check"><input checked={form.looking_for_collaborators} onChange={(event) => setForm({ ...form, looking_for_collaborators: event.target.checked })} type="checkbox"/><span>Je recherche des collaborateurs</span></label></div>
        <button className="btn btn-primary" disabled={busy || !form.title.trim()} type="submit"><Icon name="send-2" size={18}/>{busy ? "Publication…" : "Publier le projet"}</button>
      </form>
      <div className="managed-projects">
        <div className="managed-projects__summary"><strong>{pagination.total} projet{pagination.total > 1 ? "s" : ""}</strong><span>Page {pagination.current_page} sur {pagination.last_page}</span></div>
        {message ? <p className="project-workspace__notice" role="status">{message}</p> : null}
        <div className="managed-projects__grid">{projects.map((project) => <ManagedProjectCard key={project.public_id} project={project}/>)}</div>
        {!projects.length ? <div className="managed-projects__empty"><Icon name="folder-open" size={34}/><strong>Votre premier projet commence ici.</strong><span>Ajoutez une réalisation pour enrichir automatiquement votre portfolio.</span></div> : null}
        {pagination.last_page > 1 ? <nav aria-label="Pagination des projets" className="managed-projects__pagination"><button disabled={pageBusy || pagination.current_page <= 1} onClick={() => void loadPage(pagination.current_page - 1)} type="button">‹</button><span>{pagination.current_page}/{pagination.last_page}</span><button disabled={pageBusy || pagination.current_page >= pagination.last_page} onClick={() => void loadPage(pagination.current_page + 1)} type="button">›</button></nav> : null}
      </div>
    </div>
  </section>;
}

function ManagedProjectCard({ project }: { project: ManagedProject }) {
  const [imageFailed, setImageFailed] = useState(false);
  const cover = assetURL(project.cover_image);
  const publiclyVisible = project.status === "published" && project.visibility === "public";
  return <article className="managed-project-card">{cover && !imageFailed ? <img alt="" loading="lazy" onError={() => setImageFailed(true)} src={cover}/> : <div className="managed-project-card__cover"><Icon name="folder-open" size={28}/></div>}<div className="managed-project-card__body"><div className="managed-project-card__badges"><span>{statusLabel(project.status)}</span><span>{visibilityLabel(project.visibility)}</span></div><h2>{project.title}</h2>{project.summary ? <p>{project.summary}</p> : null}{project.looking_for_collaborators ? <small><Icon name="people" size={15}/>Recherche de collaborateurs</small> : null}<footer><time>{formatDate(project.created_at)}</time>{publiclyVisible ? <a aria-label={`Voir ${project.title}`} href={project.public_url}><Icon name="arrow-right" size={18}/></a> : <span aria-label="Projet non public" className="managed-project-card__private" role="img"><Icon name="eye-slash" size={18}/></span>}</footer></div></article>;
}

function assetURL(value?: string) {
  if (!value) return "";
  if (/^https?:\/\//i.test(value)) return value;
  return `/${value.replace(/^\/+/, "")}`;
}

function formatDate(value: string) { const date = new Date(value); return Number.isNaN(date.getTime()) ? "" : new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium" }).format(date); }
function statusLabel(value: ManagedProject["status"]) { return value === "published" ? "Publié" : value === "archived" ? "Archivé" : "Brouillon"; }
function visibilityLabel(value: ManagedProject["visibility"]) { return value === "connections" ? "Connexions" : value === "members" ? "Membres" : value === "private" ? "Privé" : "Public"; }
