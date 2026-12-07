"use client";

import type { Route } from "next";
import Link from "next/link";
import { useState } from "react";

import { Icon } from "@/components/theme/Icon";
import type { IPRestriction, IPRestrictionFilters, IPRestrictionPage, IPRestrictionType } from "@/lib/ip-restriction-api";

interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string } }
interface Draft { type: IPRestrictionType; value: string; reason: string; active: boolean; version?: number }
const emptyDraft: Draft = { type: "full_ip", value: "", reason: "", active: true };

export function IPRestrictionAdministrationWorkspace({ filters, initial }: { filters: IPRestrictionFilters; initial: IPRestrictionPage }) {
  const [items, setItems] = useState(initial.restrictions), [draft, setDraft] = useState<Draft>(emptyDraft), [editing, setEditing] = useState<string | null>(null), [busy, setBusy] = useState(false), [notice, setNotice] = useState(""), [error, setError] = useState("");

  async function save() {
    if (!draft.value.trim() || draft.reason.trim().length < 3) { setError("Indiquez une valeur et un motif précis."); return; }
    const target = editing ? items.find(item => item.public_id === editing) : null;
    setBusy(true); setError(""); setNotice("");
    try {
      const response = await fetch(editing ? `/api/v3/admin/ip-restrictions/${editing}` : "/api/v3/admin/ip-restrictions", { method: editing ? "PATCH" : "POST", credentials: "same-origin", headers: { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": readCookie("lms_csrf_v3"), "Idempotency-Key": crypto.randomUUID() }, body: JSON.stringify({ ...draft, version: target?.version }) });
      const payload = await response.json() as Envelope<{ rule: IPRestriction }>;
      if (!response.ok || !payload.success || !payload.data?.rule) throw new Error(payload.error?.message ?? "La règle n’a pas été enregistrée.");
      setItems(current => editing ? current.map(item => item.public_id === editing ? payload.data!.rule : item) : [payload.data!.rule, ...current]);
      setDraft(emptyDraft); setEditing(null); setNotice(editing ? "Restriction mise à jour immédiatement." : "Restriction créée et moteur de contrôle actualisé.");
    } catch (caught) { setError(caught instanceof Error ? caught.message : "La règle n’a pas été enregistrée."); }
    finally { setBusy(false); }
  }

  async function remove(item: IPRestriction) {
    if (!window.confirm(`Supprimer la restriction ${item.value} ?`)) return;
    setBusy(true); setError(""); setNotice("");
    try {
      const response = await fetch(`/api/v3/admin/ip-restrictions/${item.public_id}`, { method: "DELETE", credentials: "same-origin", headers: { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": readCookie("lms_csrf_v3"), "Idempotency-Key": crypto.randomUUID() }, body: JSON.stringify({ version: item.version }) });
      const payload = await response.json() as Envelope<{ rule_id: string }>;
      if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? "La règle n’a pas été supprimée.");
      setItems(current => current.filter(candidate => candidate.public_id !== item.public_id)); setNotice("Restriction supprimée et moteur actualisé.");
    } catch (caught) { setError(caught instanceof Error ? caught.message : "La règle n’a pas été supprimée."); }
    finally { setBusy(false); }
  }

  function edit(item: IPRestriction) { setEditing(item.public_id); setDraft({ type: item.type, value: item.value, reason: item.reason, active: item.active, version: item.version }); setError(""); setNotice(""); }

  return <main className="ip-restrictions">
    <header className="ip-restrictions__hero bg-white rounded-24 p-24"><span><Icon name="shield-security" size={28}/></span><div><small>CONTRÔLE D’ACCÈS RÉSEAU</small><h1>Restrictions IP et régions</h1><p>Règles CIDR IPv4/IPv6, journalisées et appliquées selon une logique de blocage cumulative.</p></div></header>
    <section className="ip-restrictions__status bg-white rounded-20 p-16"><div><Icon name="global" size={20}/><span><strong>Adresse cliente détectée</strong>{initial.client_ip || "Non transmise par le proxy"}{initial.client_country ? ` · ${initial.client_country}` : ""}</span></div><div className={initial.country_enforcement ? "is-ready" : "is-warning"}><Icon name={initial.country_enforcement ? "tick-circle" : "danger"} size={20}/><span><strong>Règles pays</strong>{initial.country_enforcement ? "Fournisseur proxy disponible" : "Inactives tant qu’un en-tête pays fiable n’est pas configuré"}</span></div></section>
    <form action="/panel/admin/ip-restrictions" className="ip-restrictions__filters bg-white rounded-20 p-16" method="get"><label><span>Recherche</span><input defaultValue={filters.search} maxLength={160} name="search" placeholder="Valeur ou motif"/></label><label><span>Type</span><select defaultValue={filters.type} name="type"><option value="">Tous</option><option value="full_ip">Adresse exacte</option><option value="ip_range">Réseau CIDR</option><option value="country">Pays</option></select></label><label><span>État</span><select defaultValue={filters.status} name="status"><option value="">Tous</option><option value="active">Actives</option><option value="inactive">Inactives</option></select></label><button className="btn btn-primary" type="submit"><Icon name="search-normal" size={18}/>Filtrer</button>{filters.search || filters.type || filters.status ? <Link className="btn btn-outline-secondary" href="/panel/admin/ip-restrictions"><Icon name="refresh-2" size={18}/>Réinitialiser</Link> : null}</form>
    <section className="ip-restrictions__editor bg-white rounded-20 p-20"><div><small>{editing ? "MODIFIER LA RÈGLE" : "NOUVELLE RÈGLE"}</small><h2>{editing ? "Actualiser une restriction" : "Bloquer une adresse, un réseau ou un pays"}</h2></div><div className="ip-restrictions__fields"><label><span>Type</span><select onChange={event => setDraft(current => ({ ...current, type: event.target.value as IPRestrictionType, value: "" }))} value={draft.type}><option value="full_ip">Adresse exacte</option><option value="ip_range">Réseau CIDR</option><option value="country">Pays ISO</option></select></label><label><span>Valeur</span><input maxLength={255} onChange={event => setDraft(current => ({ ...current, value: event.target.value }))} placeholder={draft.type === "full_ip" ? "203.0.113.42" : draft.type === "ip_range" ? "203.0.113.0/24" : "CD"} value={draft.value}/></label><label className="is-reason"><span>Motif</span><input maxLength={1000} onChange={event => setDraft(current => ({ ...current, reason: event.target.value }))} placeholder="Motif administratif auditable" value={draft.reason}/></label><label className="is-toggle"><input checked={draft.active} onChange={event => setDraft(current => ({ ...current, active: event.target.checked }))} type="checkbox"/><span>Activer immédiatement</span></label></div><div className="ip-restrictions__editor-actions"><button className="btn btn-primary" disabled={busy} onClick={() => void save()} type="button"><Icon name={busy ? "refresh-2" : editing ? "edit-2" : "add-circle"} size={18}/>{editing ? "Enregistrer" : "Créer la règle"}</button>{editing ? <button className="btn btn-outline-secondary" disabled={busy} onClick={() => { setEditing(null); setDraft(emptyDraft); }} type="button">Annuler</button> : null}</div></section>
    {notice ? <p className="ip-restrictions__notice" role="status"><Icon name="tick-circle" size={18}/>{notice}</p> : null}{error ? <p className="ip-restrictions__notice is-error" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}
    <section className="ip-restrictions__list" aria-live="polite">{items.map(item => <article className="bg-white rounded-20 p-18" key={item.public_id}><span className={item.active ? "is-active" : ""}><Icon name={item.type === "country" ? "global" : item.type === "ip_range" ? "hierarchy" : "location"} size={21}/></span><div><div><h2>{item.value}</h2><strong className={item.active ? "is-active" : ""}>{item.active ? "Active" : "Inactive"}</strong></div><p>{item.reason}</p><small>{typeLabel(item.type)} · version {item.version} · {formatDate(item.updated_at)}</small></div><div className="ip-restrictions__actions"><button aria-label={`Modifier ${item.value}`} disabled={busy} onClick={() => edit(item)} title="Modifier" type="button"><Icon name="edit-2" size={18}/></button><button aria-label={`Supprimer ${item.value}`} className="is-danger" disabled={busy} onClick={() => void remove(item)} title="Supprimer" type="button"><Icon name="trash" size={18}/></button></div></article>)}{!items.length ? <div className="ip-restrictions__empty bg-white rounded-20 p-32"><Icon name="shield-tick" size={38}/><strong>Aucune restriction configurée</strong><span>Le trafic n’est bloqué par aucune règle IP ou pays.</span></div> : null}</section>
    <Pagination filters={filters} current={initial.pagination.current_page} last={initial.pagination.last_page}/>
  </main>;
}

function Pagination({ filters, current, last }: { filters: IPRestrictionFilters; current: number; last: number }) { if (last <= 1) return null; const href = (page: number) => `/panel/admin/ip-restrictions?${new URLSearchParams({ search: filters.search, type: filters.type, status: filters.status, page: String(page) })}` as Route; return <nav aria-label="Pagination des restrictions" className="ip-restrictions__pagination">{current > 1 ? <Link href={href(current - 1)}><Icon name="arrow-left" size={18}/>Précédent</Link> : <span/>}<strong>{current} / {last}</strong>{current < last ? <Link href={href(current + 1)}>Suivant<Icon name="arrow-right" size={18}/></Link> : <span/>}</nav>; }
function typeLabel(value: IPRestrictionType) { return { full_ip: "Adresse exacte", ip_range: "Réseau CIDR", country: "Pays" }[value]; }
function formatDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short" }).format(new Date(value)); }
function readCookie(name: string) { const prefix = `${name}=`; const value = document.cookie.split(";").map(item => item.trim()).find(item => item.startsWith(prefix)); return value ? decodeURIComponent(value.slice(prefix.length)) : ""; }
