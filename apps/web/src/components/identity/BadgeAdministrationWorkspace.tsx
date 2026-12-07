"use client";

import type { Route } from "next";
import Link from "next/link";
import { useRef, useState } from "react";
import type { FormEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import type { AdminBadge, BadgeAdministrationPage } from "@/lib/badge-administration-api";

const badgeTypeLabels: Record<string, string> = {
  register_date: "Ancienneté du compte", course_count: "Cours publiés", course_rate: "Évaluation des cours",
  sale_count: "Ventes de cours", support_rate: "Qualité du support", product_sale_count: "Ventes de produits",
  make_topic: "Sujets de forum", send_post_in_topic: "Messages de forum", instructor_blog: "Articles publiés", jobs_count: "Emplois publiés",
};

interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string } }
interface Draft { type: string; title: string; description: string; image: string; from: string; to: string; score: string }

export function BadgeAdministrationWorkspace({ initial, initialMode, initialBadge, search, type }: { initial: BadgeAdministrationPage; initialMode: "create" | "edit"; initialBadge: string; search: string; type: string }) {
  const first = initial.badges.find((item) => item.public_id === initialBadge) ?? initial.badges[0];
  const [badges, setBadges] = useState(initial.badges);
  const [selectedID, setSelectedID] = useState(initialMode === "create" ? "" : first?.public_id ?? "");
  const [creating, setCreating] = useState(initialMode === "create");
  const [draft, setDraft] = useState<Draft>(() => initialMode === "create" ? emptyDraft(initial.types[0]) : fromBadge(first));
  const [busy, setBusy] = useState(""); const [error, setError] = useState(""); const [notice, setNotice] = useState("");
  const keys = useRef<Record<string, string>>({}); const selected = badges.find((item) => item.public_id === selectedID);

  const clear = () => { setError(""); setNotice(""); };
  const choose = (badge: AdminBadge) => { setSelectedID(badge.public_id); setCreating(false); setDraft(fromBadge(badge)); clear(); };
  const beginCreate = () => { setSelectedID(""); setCreating(true); setDraft(emptyDraft(initial.types[0])); clear(); };

  const save = async (event: FormEvent) => {
    event.preventDefault(); if (busy || (!creating && !selected)) return;
    const operation = creating ? "create" : `update:${selected?.public_id}`; keys.current[operation] ??= crypto.randomUUID(); setBusy(operation); clear();
    const body = {
      ...(creating ? { type: draft.type } : { version: selected?.version }), title: draft.title.trim(), description: draft.description.trim(), image: draft.image.trim(), locale: "fr",
      condition_from: Number(draft.from), condition_to: Number(draft.to), reward_score: draft.score.trim() === "" ? null : Number(draft.score),
    };
    try {
      const response = await fetch(creating ? "/api/v3/admin/badges" : `/api/v3/admin/badges/${selected?.public_id}`, { method: creating ? "POST" : "PATCH", credentials: "same-origin", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify(body) });
      const payload = await response.json() as Envelope<{ badge: AdminBadge }>;
      if (!response.ok || !payload.success || !payload.data?.badge) throw new Error(payload.error?.message ?? "Le badge n’a pas été enregistré.");
      delete keys.current[operation]; const badge = payload.data.badge;
      setBadges((current) => creating ? [badge, ...current] : current.map((item) => item.public_id === badge.public_id ? badge : item));
      setSelectedID(badge.public_id); setCreating(false); setDraft(fromBadge(badge)); setNotice("Le badge a été enregistré, versionné et journalisé.");
    } catch (caught) { setError(caught instanceof Error ? caught.message : "Le badge n’a pas été enregistré."); }
    finally { setBusy(""); }
  };

  const remove = async () => {
    if (!selected || selected.award_count > 0 || busy || !window.confirm(`Supprimer définitivement le badge « ${selected.title} » ?`)) return;
    const operation = `delete:${selected.public_id}`; keys.current[operation] ??= crypto.randomUUID(); setBusy(operation); clear();
    try {
      const response = await fetch(`/api/v3/admin/badges/${selected.public_id}`, { method: "DELETE", credentials: "same-origin", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify({ version: selected.version }) });
      const payload = await response.json() as Envelope<{ badge_id: string }>;
      if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? "Le badge n’a pas été supprimé.");
      delete keys.current[operation]; const remaining = badges.filter((item) => item.public_id !== selected.public_id);
      setBadges(remaining); setSelectedID(remaining[0]?.public_id ?? ""); setDraft(fromBadge(remaining[0])); setNotice("Le badge inutilisé a été supprimé.");
    } catch (caught) { setError(caught instanceof Error ? caught.message : "Le badge n’a pas été supprimé."); }
    finally { setBusy(""); }
  };

  return <div className="role-admin badge-admin">
    <header className="role-admin__hero bg-white rounded-24 p-24"><span><Icon name="award" size={28}/></span><div><small>RECONNAISSANCE DES PROGRÈS</small><h1>Badges et seuils</h1><p>{initial.pagination.total} définition{initial.pagination.total === 1 ? "" : "s"}. Les seuils sont explicites, traduits, versionnés et prêts pour les preuves professionnelles.</p></div><button className="btn btn-primary" onClick={beginCreate} type="button"><Icon name="add" size={19}/><span>Nouveau badge</span></button></header>
    <form action="/panel/admin/badges" className="role-admin__filters bg-white rounded-16 p-12 mt-16" method="get"><label><Icon name="search-normal" size={18}/><span className="sr-only">Rechercher un badge</span><input defaultValue={search} maxLength={160} name="search" placeholder="Titre, description ou type"/></label><select defaultValue={type} name="type"><option value="">Tous les types</option>{initial.types.map((value) => <option key={value} value={value}>{badgeTypeLabels[value] ?? value}</option>)}</select><button className="btn btn-primary" type="submit"><Icon name="search-status" size={18}/><span>Filtrer</span></button>{search || type ? <Link className="btn btn-outline-secondary" href="/panel/admin/badges"><Icon name="refresh-2" size={18}/><span>Réinitialiser</span></Link> : null}</form>
    {error ? <p className="role-admin__alert is-error mt-12" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}{notice ? <p className="role-admin__alert is-success mt-12" role="status"><Icon name="tick-circle" size={18}/>{notice}</p> : null}
    <section className="role-admin__workspace mt-16">
      <aside className="role-admin__list bg-white rounded-20" aria-label="Liste des badges">{badges.map((badge) => <button className={`role-admin__item${selectedID === badge.public_id ? " is-active" : ""}`} key={badge.public_id} onClick={() => choose(badge)} type="button"><span className="badge-admin__thumb" style={previewStyle(badge.image)}><Icon name="award" size={20}/></span><span><strong>{badge.title}</strong><small>{badgeTypeLabels[badge.type] ?? badge.type} · seuil {badge.condition_from}</small></span><em>{badge.award_count}</em></button>)}{badges.length === 0 ? <p className="role-admin__permission-empty">Aucun badge ne correspond aux filtres.</p> : null}<BadgePagination current={initial.pagination.current_page} last={initial.pagination.last_page} search={search} type={type}/></aside>
      <form className="role-admin__editor bg-white rounded-20" onSubmit={(event) => void save(event)}>
        <header><span><Icon name={creating ? "add" : "award"} size={25}/></span><div><small>{creating ? "NOUVEAU BADGE" : "DÉFINITION VERSIONNÉE"}</small><h2>{creating ? "Définir un badge" : selected?.title ?? "Sélectionnez un badge"}</h2><p>Le type reste stable après création ; les seuils et traductions utilisent la concurrence optimiste côté serveur.</p></div></header>
        {creating || selected ? <fieldset disabled={Boolean(busy)}>
          <div className="badge-admin__preview"><span style={previewStyle(draft.image)}><Icon name="award" size={36}/></span><div><strong>{draft.title || "Aperçu du badge"}</strong><small>{badgeTypeLabels[draft.type] ?? draft.type}</small></div></div>
          <div className="role-admin__fields badge-admin__fields"><label><span>Type de progression</span><select disabled={!creating} onChange={(event) => setDraft((current) => ({ ...current, type: event.target.value }))} required value={draft.type}>{initial.types.map((value) => <option key={value} value={value}>{badgeTypeLabels[value] ?? value}</option>)}</select></label><label><span>Titre français</span><input maxLength={160} minLength={2} onChange={(event) => setDraft((current) => ({ ...current, title: event.target.value }))} required value={draft.title}/></label><label className="badge-admin__wide"><span>Description</span><textarea maxLength={4000} minLength={3} onChange={(event) => setDraft((current) => ({ ...current, description: event.target.value }))} required rows={4} value={draft.description}/></label><label className="badge-admin__wide"><span>Image publique</span><input maxLength={1024} onChange={(event) => setDraft((current) => ({ ...current, image: event.target.value }))} placeholder="/store/badges/expert.svg ou https://…" required value={draft.image}/></label><label><span>Seuil minimum</span><input min="0" onChange={(event) => setDraft((current) => ({ ...current, from: event.target.value }))} required type="number" value={draft.from}/></label><label><span>Fin du palier</span><input min={draft.from || "0"} onChange={(event) => setDraft((current) => ({ ...current, to: event.target.value }))} required type="number" value={draft.to}/></label><label><span>Points de récompense</span><input max="1000000" min="0" onChange={(event) => setDraft((current) => ({ ...current, score: event.target.value }))} placeholder="Facultatif" type="number" value={draft.score}/></label></div>
          <footer><span><Icon name="shield-security" size={18}/>{creating ? "Version initiale" : `Version ${selected?.version} · ${selected?.award_count ?? 0} attribution(s)`}</span><div>{!creating && selected ? <button className="btn btn-outline-danger" disabled={Boolean(busy) || selected.award_count > 0} onClick={() => void remove()} title={selected.award_count > 0 ? "Ce badge a déjà été attribué" : "Supprimer ce badge"} type="button"><Icon name="trash" size={18}/><span>Supprimer</span></button> : null}<button className="btn btn-primary" disabled={Boolean(busy)} type="submit"><Icon name={busy ? "refresh-2" : "tick-circle"} size={18}/><span>{creating ? "Créer le badge" : "Enregistrer"}</span></button></div></footer>
        </fieldset> : <div className="role-admin__empty"><Icon name="award" size={44}/><strong>Sélectionnez ou créez un badge</strong></div>}
      </form>
    </section>
  </div>;
}

function fromBadge(badge?: AdminBadge): Draft { return badge ? { type: badge.type, title: badge.title, description: badge.description, image: badge.image, from: String(badge.condition_from), to: String(badge.condition_to), score: badge.reward_score == null ? "" : String(badge.reward_score) } : emptyDraft(); }
function emptyDraft(type = "register_date"): Draft { return { type, title: "", description: "", image: "", from: "0", to: "0", score: "" }; }
function mutationHeaders(key: string) { return { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": key }; }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function previewStyle(value: string) { return /^(?:\/|https?:\/\/)[^\s\0\r\n"'\\()]{1,1024}$/.test(value) ? { backgroundImage: `url("${value}")` } : undefined; }
function BadgePagination({ current, last, search, type }: { current: number; last: number; search: string; type: string }) { if (last <= 1) return null; const href = (page: number) => `/panel/admin/badges?${new URLSearchParams({ ...(search ? { search } : {}), ...(type ? { type } : {}), page: String(page) })}` as Route; return <nav aria-label="Pagination des badges" className="role-admin__pagination">{current > 1 ? <Link href={href(current-1)}><Icon name="arrow-left" size={17}/>Précédent</Link> : <span/>}<strong>{current}/{last}</strong>{current < last ? <Link href={href(current+1)}>Suivant<Icon name="arrow-right" size={17}/></Link> : <span/>}</nav>; }
