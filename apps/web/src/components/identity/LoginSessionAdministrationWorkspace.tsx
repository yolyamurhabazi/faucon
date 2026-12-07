"use client";

import type { Route } from "next";
import Link from "next/link";
import { useMemo, useState } from "react";

import { Icon } from "@/components/theme/Icon";
import type { AdminLoginSession, LoginSessionFilters, LoginSessionPage } from "@/lib/session-administration-api";

interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string } }
const statuses: Record<AdminLoginSession["status"], string> = { active: "Active", revoked: "Révoquée", expired: "Expirée", archived: "Archive Laravel" };

export function LoginSessionAdministrationWorkspace({ filters, initial }: { filters: LoginSessionFilters; initial: LoginSessionPage }) {
  const [sessions, setSessions] = useState(initial.sessions), [busy, setBusy] = useState(""), [notice, setNotice] = useState(""), [error, setError] = useState("");
  const summary = useMemo(() => ({ active: sessions.filter(item => item.status === "active").length, native: sessions.filter(item => item.source === "native").length, legacy: sessions.filter(item => item.source === "legacy").length }), [sessions]);
  const exportQuery = new URLSearchParams({ search: filters.search, source: filters.source, status: filters.status, from: filters.from, to: filters.to });

  async function revoke(item: AdminLoginSession) {
    if (!item.can_revoke || !window.confirm(`Déconnecter la session de ${item.display_name} ?`)) return;
    const operation = `revoke:${item.public_id}`; setBusy(operation); setError(""); setNotice("");
    try {
      const csrf = readCookie("lms_csrf_v3");
      const response = await fetch(`/api/v3/admin/login-sessions/${encodeURIComponent(item.public_id)}/revoke`, { method: "POST", credentials: "same-origin", headers: { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": csrf, "Idempotency-Key": crypto.randomUUID() }, body: "{}" });
      const payload = await response.json() as Envelope<{ session_id: string; status: string }>;
      if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "La session n’a pas été révoquée.");
      setSessions(current => current.map(session => session.public_id === item.public_id ? { ...session, status: "revoked", can_revoke: false, ended_at: new Date().toISOString(), end_reason: "revoked" } : session));
      setNotice("La session a été révoquée immédiatement.");
    } catch (caught) { setError(caught instanceof Error ? caught.message : "La session n’a pas été révoquée."); }
    finally { setBusy(""); }
  }

  return <main className="login-session-admin">
    <header className="login-session-admin__hero bg-white rounded-24 p-24"><span><Icon name="shield-security" size={28}/></span><div><small>SÉCURITÉ DES COMPTES</small><h1>Historique des connexions</h1><p>Sessions Go actives et archive Laravel réunies sans exposer les jetons ni les adresses IP.</p></div><a className="btn btn-outline-primary" data-no-shell href={`/api/v3/admin/login-sessions/export?${exportQuery}`}><Icon name="document-download" size={18}/>Exporter CSV</a></header>
    <section className="login-session-admin__summary mt-16"><Summary icon="login-1" label="Actives sur cette page" value={summary.active}/><Summary icon="shield-tick" label="Sessions natives" value={summary.native}/><Summary icon="archive" label="Archives Laravel" value={summary.legacy}/><Summary icon="people" label="Résultats" value={initial.pagination.total}/></section>
    <form action="/panel/admin/login-sessions" className="login-session-admin__filters bg-white rounded-20 p-16 mt-16" method="get"><label><span>Recherche</span><input defaultValue={filters.search} maxLength={160} name="search" placeholder="Nom ou e-mail"/></label><label><span>Source</span><select defaultValue={filters.source} name="source"><option value="">Toutes</option><option value="native">Plateforme Go</option><option value="legacy">Archive Laravel</option></select></label><label><span>État</span><select defaultValue={filters.status} name="status"><option value="">Tous</option><option value="active">Active</option><option value="revoked">Révoquée</option><option value="expired">Expirée</option><option value="archived">Archive Laravel</option></select></label><label><span>Du</span><input defaultValue={filters.from} name="from" type="date"/></label><label><span>Au</span><input defaultValue={filters.to} name="to" type="date"/></label><button className="btn btn-primary" type="submit"><Icon name="search-normal" size={18}/>Filtrer</button>{filters.search || filters.source || filters.status || filters.from || filters.to ? <Link className="btn btn-outline-secondary" href="/panel/admin/login-sessions"><Icon name="refresh-2" size={18}/>Réinitialiser</Link> : null}</form>
    {notice ? <p className="login-session-admin__notice mt-14" role="status"><Icon name="tick-circle" size={18}/>{notice}</p> : null}{error ? <p className="login-session-admin__error mt-14" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}
    <section aria-live="polite" className="login-session-admin__list mt-16">{sessions.map(item => <article className="bg-white rounded-20 p-20" key={`${item.source}:${item.public_id}`}><span className={`login-session-admin__source is-${item.source}`}><Icon name={item.source === "legacy" ? "archive" : "shield-tick"} size={20}/></span><div className="login-session-admin__body"><div><h2>{item.display_name}</h2><span className={`login-session-admin__status is-${item.status}`}>{statuses[item.status]}</span></div><p>{item.email || "Coordonnée non disponible"}</p><small><Icon name="clock-1" size={15}/>Début {formatDate(item.started_at)} · dernière activité {item.last_seen_at ? formatDate(item.last_seen_at) : "non disponible"}</small>{item.source === "legacy" ? <small><Icon name="global" size={15}/>{[item.browser,item.device,item.operating_system,item.location].filter(Boolean).join(" · ") || "Métadonnées historiques non disponibles"}</small> : <small><Icon name="shield-security" size={15}/>Empreintes IP et navigateur conservées uniquement sous forme non réversible</small>}</div><div className="login-session-admin__actions">{item.account_id ? <Link aria-label={`Administrer ${item.display_name}`} href={`/panel/admin/accounts?search=${encodeURIComponent(item.email || item.display_name)}`} title="Voir le compte"><Icon name="profile-circle" size={19}/></Link> : null}{item.can_revoke ? <button aria-label={`Déconnecter ${item.display_name}`} disabled={Boolean(busy)} onClick={() => void revoke(item)} title="Déconnecter" type="button"><Icon name={busy === `revoke:${item.public_id}` ? "refresh-2" : "login-1"} size={19}/></button> : null}</div></article>)}{!sessions.length ? <div className="login-session-admin__empty bg-white rounded-20 p-32"><Icon name="shield-tick" size={36}/><strong>Aucune session ne correspond aux filtres.</strong><span>Modifiez la période ou réinitialisez la recherche.</span></div> : null}</section>
    <Pagination filters={filters} current={initial.pagination.current_page} last={initial.pagination.last_page}/>
  </main>;
}

function Summary({ icon, label, value }: { icon: "login-1"|"shield-tick"|"archive"|"people"; label: string; value: number }) { return <article className="bg-white rounded-20 p-18"><Icon name={icon} size={22}/><div><strong>{value}</strong><span>{label}</span></div></article>; }
function Pagination({ filters, current, last }: { filters: LoginSessionFilters; current: number; last: number }) { if(last<=1)return null;const href=(page:number)=>`/panel/admin/login-sessions?${new URLSearchParams({search:filters.search,source:filters.source,status:filters.status,from:filters.from,to:filters.to,page:String(page)})}` as Route;return <nav aria-label="Pagination des sessions" className="login-session-admin__pagination mt-18">{current>1?<Link href={href(current-1)}><Icon name="arrow-left" size={18}/>Précédent</Link>:<span/>}<strong>{current} / {last}</strong>{current<last?<Link href={href(current+1)}>Suivant<Icon name="arrow-right" size={18}/></Link>:<span/>}</nav>; }
function formatDate(value:string){return new Intl.DateTimeFormat("fr-FR",{dateStyle:"medium",timeStyle:"short"}).format(new Date(value));}
function readCookie(name:string){const prefix=`${name}=`;const value=document.cookie.split(";").map(item=>item.trim()).find(item=>item.startsWith(prefix));return value?decodeURIComponent(value.slice(prefix.length)):"";}
