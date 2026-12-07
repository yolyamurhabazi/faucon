"use client";

import type { Route } from "next";
import Link from "next/link";
import { useMemo, useState } from "react";

import { Icon } from "@/components/theme/Icon";
import type { AccountDeletionFilters, AccountDeletionPage, AccountDeletionRequest } from "@/lib/account-deletion-api";

interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string } }

export function AccountDeletionAdministrationWorkspace({ filters, initial }: { filters: AccountDeletionFilters; initial: AccountDeletionPage }) {
  const [requests, setRequests] = useState(initial.requests), [reviewing, setReviewing] = useState<{ id: string; decision: "approve" | "reject" } | null>(null), [reason, setReason] = useState(""), [busy, setBusy] = useState(false), [notice, setNotice] = useState(""), [error, setError] = useState("");
  const counts = useMemo(() => ({ pending: requests.filter(item => item.status === "pending").length, approved: requests.filter(item => item.status === "approved").length, rejected: requests.filter(item => item.status === "rejected").length }), [requests]);

  async function decide(item: AccountDeletionRequest) {
    if (!reviewing || reviewing.id !== item.public_id || (reviewing.decision === "reject" && !reason.trim())) return;
    if (reviewing.decision === "approve" && !window.confirm(`Approuver la suppression de ${item.display_name} ? Toutes ses sessions seront révoquées.`)) return;
    setBusy(true); setError(""); setNotice("");
    try {
      const response = await fetch(`/api/v3/admin/account-deletion-requests/${encodeURIComponent(item.public_id)}/decision`, { method: "POST", credentials: "same-origin", headers: { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": readCookie("lms_csrf_v3"), "Idempotency-Key": crypto.randomUUID() }, body: JSON.stringify({ version: item.version, decision: reviewing.decision, reason: reason.trim() }) });
      const payload = await response.json() as Envelope<{ request: AccountDeletionRequest; revoked_sessions?: number }>;
      if (!response.ok || !payload.success || !payload.data?.request) throw new Error(payload.error?.message ?? "La décision n’a pas été enregistrée.");
      setRequests(current => current.map(candidate => candidate.public_id === item.public_id ? payload.data!.request : candidate));
      setNotice(reviewing.decision === "approve" ? `Compte désactivé et ${payload.data.revoked_sessions ?? 0} session(s) révoquée(s).` : "La demande a été rejetée avec son motif.");
      setReviewing(null); setReason("");
    } catch (caught) { setError(caught instanceof Error ? caught.message : "La décision n’a pas été enregistrée."); }
    finally { setBusy(false); }
  }

  return <main className="deletion-admin">
    <header className="deletion-admin__hero bg-white rounded-24 p-24"><span><Icon name="shield-security" size={28}/></span><div><small>GOUVERNANCE DES IDENTITÉS</small><h1>Demandes de suppression</h1><p>Décisions versionnées, auditables et sans destruction des écritures financières obligatoires.</p></div></header>
    <section className="deletion-admin__summary"><Summary icon="clock-1" label="En attente sur cette page" value={counts.pending}/><Summary icon="tick-circle" label="Approuvées" value={counts.approved}/><Summary icon="close-circle" label="Rejetées" value={counts.rejected}/><Summary icon="people" label="Résultats" value={initial.pagination.total}/></section>
    <form action="/panel/admin/account-deletion-requests" className="deletion-admin__filters bg-white rounded-20 p-16" method="get"><label><span>Recherche</span><input defaultValue={filters.search} maxLength={160} name="search" placeholder="Nom ou e-mail"/></label><label><span>État</span><select defaultValue={filters.status} name="status"><option value="">Tous</option><option value="pending">En attente</option><option value="approved">Approuvée</option><option value="rejected">Rejetée</option><option value="canceled">Annulée</option></select></label><label><span>Du</span><input defaultValue={filters.from} name="from" type="date"/></label><label><span>Au</span><input defaultValue={filters.to} name="to" type="date"/></label><button className="btn btn-primary" type="submit"><Icon name="search-normal" size={18}/>Filtrer</button>{filters.search || filters.status || filters.from || filters.to ? <Link className="btn btn-outline-secondary" href="/panel/admin/account-deletion-requests"><Icon name="refresh-2" size={18}/>Réinitialiser</Link> : null}</form>
    {notice ? <p className="deletion-admin__notice" role="status"><Icon name="tick-circle" size={18}/>{notice}</p> : null}{error ? <p className="deletion-admin__notice is-error" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}
    <section className="deletion-admin__list" aria-live="polite">{requests.map(item => <article className="bg-white rounded-20 p-20" key={item.public_id}><span className={`deletion-admin__identity is-${item.status}`}><Icon name={item.status === "pending" ? "clock-1" : item.status === "approved" ? "shield-tick" : "profile-circle"} size={21}/></span><div className="deletion-admin__body"><div><h2>{item.display_name}</h2><strong className={`is-${item.status}`}>{statusLabel(item.status)}</strong></div><p>{item.email || "Adresse non disponible"}</p><small><Icon name="clock-1" size={15}/>Demandée {formatDate(item.requested_at)} · version {item.version}</small>{item.decision_reason ? <small><Icon name="message-text" size={15}/>{item.decision_reason}</small> : null}{reviewing?.id === item.public_id ? <div className="deletion-admin__decision"><label><span>Motif {reviewing.decision === "reject" ? "obligatoire" : "facultatif"}</span><textarea autoFocus maxLength={1000} onChange={event => setReason(event.target.value)} placeholder={reviewing.decision === "approve" ? "Note interne de validation" : "Expliquez le rejet à l’utilisateur"} value={reason}/></label><div><button className="btn btn-primary" disabled={busy || (reviewing.decision === "reject" && !reason.trim())} onClick={() => void decide(item)} type="button"><Icon name={busy ? "refresh-2" : "tick-circle"} size={17}/>Confirmer</button><button className="btn btn-outline-secondary" disabled={busy} onClick={() => { setReviewing(null); setReason(""); }} type="button">Annuler</button></div></div> : null}</div>{item.status === "pending" && reviewing?.id !== item.public_id ? <div className="deletion-admin__actions"><button aria-label={`Approuver ${item.display_name}`} onClick={() => { setReviewing({ id: item.public_id, decision: "approve" }); setReason(""); }} title="Approuver" type="button"><Icon name="tick-circle" size={19}/></button><button aria-label={`Rejeter ${item.display_name}`} className="is-danger" onClick={() => { setReviewing({ id: item.public_id, decision: "reject" }); setReason(""); }} title="Rejeter" type="button"><Icon name="close-circle" size={19}/></button></div> : null}</article>)}{!requests.length ? <div className="deletion-admin__empty bg-white rounded-20 p-32"><Icon name="shield-tick" size={36}/><strong>Aucune demande ne correspond aux filtres.</strong><span>Modifiez la période ou réinitialisez la recherche.</span></div> : null}</section>
    <Pagination filters={filters} current={initial.pagination.current_page} last={initial.pagination.last_page}/>
  </main>;
}

function Summary({ icon, label, value }: { icon: "clock-1" | "tick-circle" | "close-circle" | "people"; label: string; value: number }) { return <article className="bg-white rounded-20 p-18"><Icon name={icon} size={22}/><div><strong>{value}</strong><span>{label}</span></div></article>; }
function Pagination({ filters, current, last }: { filters: AccountDeletionFilters; current: number; last: number }) { if (last <= 1) return null; const href = (page: number) => `/panel/admin/account-deletion-requests?${new URLSearchParams({ search: filters.search, status: filters.status, from: filters.from, to: filters.to, page: String(page) })}` as Route; return <nav aria-label="Pagination des demandes" className="deletion-admin__pagination">{current > 1 ? <Link href={href(current - 1)}><Icon name="arrow-left" size={18}/>Précédent</Link> : <span/>}<strong>{current} / {last}</strong>{current < last ? <Link href={href(current + 1)}>Suivant<Icon name="arrow-right" size={18}/></Link> : <span/>}</nav>; }
function statusLabel(status: AccountDeletionRequest["status"]) { return { pending: "En attente", approved: "Approuvée", rejected: "Rejetée", canceled: "Annulée" }[status]; }
function formatDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short" }).format(new Date(value)); }
function readCookie(name: string) { const prefix = `${name}=`; const value = document.cookie.split(";").map(item => item.trim()).find(item => item.startsWith(prefix)); return value ? decodeURIComponent(value.slice(prefix.length)) : ""; }
