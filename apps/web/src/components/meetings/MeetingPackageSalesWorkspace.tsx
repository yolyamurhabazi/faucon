"use client";

import Image from "next/image";
import { FormEvent, useRef, useState } from "react";

import { Icon } from "@/components/theme/Icon";
import type { MeetingPackageEnvelope, MeetingPackageSale, MeetingPackageSalesFilters, MeetingPackageSalesWorkspaceData } from "@/lib/meeting-packages-types";

export function MeetingPackageSalesWorkspace({ initial, initialFilters }: { initial: MeetingPackageSalesWorkspaceData; initialFilters: MeetingPackageSalesFilters }) {
  const [workspace, setWorkspace] = useState(initial);
  const [filters, setFilters] = useState(initialFilters);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const controller = useRef<AbortController | null>(null);
  const sold = workspace.view === "sold";

  const load = async (next: MeetingPackageSalesFilters) => {
    controller.current?.abort();
    const active = new AbortController(); controller.current = active;
    setBusy(true); setError("");
    try {
      const query = queryString(next);
      const response = await fetch(`/api/v3/me/meeting-package-sales/${workspace.view}?${query}`, { credentials: "same-origin", cache: "no-store", signal: active.signal });
      const payload = await response.json() as MeetingPackageEnvelope<MeetingPackageSalesWorkspaceData>;
      if (response.status === 401) window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: location.pathname + location.search } }));
      if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Les résultats sont indisponibles.");
      setWorkspace(payload.data); setFilters(next);
      history.replaceState({}, "", `${location.pathname}${query ? `?${query}` : ""}`);
    } catch (caught) {
      if (!(caught instanceof DOMException && caught.name === "AbortError")) setError(caught instanceof Error ? caught.message : "Les résultats sont indisponibles.");
    } finally { if (controller.current === active) setBusy(false); }
  };

  const submit = (event: FormEvent<HTMLFormElement>) => { event.preventDefault(); void load({ ...filters, page: 1 }); };
  const reset = () => void load({ search: "", status: "", package_id: "", from: "", to: "", sort: "", page: 1 });

  return <main className="meeting-package-sales" aria-busy={busy}>
    <header className="meeting-settings__hero bg-white rounded-24 p-24"><span><Icon name={sold ? "shopping-bag" : "calendar-tick"} size={29}/></span><div><small>{sold ? "ESPACE FORMATEUR" : "ESPACE APPRENANT"}</small><h1>{sold ? "Forfaits vendus" : "Forfaits achetés"}</h1><p>{sold ? "Suivez les apprenants, échéances et séances de chaque vente." : "Retrouvez vos forfaits, leurs échéances et toutes les séances associées."}</p></div><span className="meeting-settings__state is-enabled"><Icon name="shield-tick" size={17}/>Données privées</span></header>
    <section className="meeting-settings__summary mt-16" aria-label="Résumé des forfaits"><Summary icon="calendar" label="Total" value={workspace.summary.total}/><Summary icon="tick-circle" label="Ouverts" value={workspace.summary.open}/><Summary icon="archive" label="Terminés" value={workspace.summary.finished}/><Summary icon={sold ? "card" : "clock-1"} label={sold ? "Montant" : "Durée"} value={sold ? formatMoney(workspace.summary.paid_total_minor, workspace.summary.currency) : formatDuration(workspace.summary.total_duration_minutes)}/></section>
    <form className="meeting-package-sales__filters bg-white rounded-24 p-16 mt-16" onSubmit={submit}><label><span>Recherche</span><input className="form-control" maxLength={255} onChange={(event) => setFilters((current) => ({ ...current, search: event.target.value }))} placeholder={sold ? "Apprenant ou forfait" : "Formateur ou forfait"} value={filters.search}/></label><label><span>Statut</span><select className="form-control" onChange={(event) => setFilters((current) => ({ ...current, status: event.target.value }))} value={filters.status}><option value="">Tous</option><option value="open">Ouvert</option><option value="finished">Terminé</option></select></label><label><span>Du</span><input className="form-control" onChange={(event) => setFilters((current) => ({ ...current, from: event.target.value }))} type="date" value={filters.from}/></label><label><span>Au</span><input className="form-control" onChange={(event) => setFilters((current) => ({ ...current, to: event.target.value }))} type="date" value={filters.to}/></label><label><span>Tri</span><select className="form-control" onChange={(event) => setFilters((current) => ({ ...current, sort: event.target.value }))} value={filters.sort}><option value="">Achat récent</option><option value="purchase_date_asc">Achat ancien</option><option value="expiry_date_asc">Expiration proche</option><option value="expiry_date_desc">Expiration lointaine</option><option value="paid_amount_desc">Montant décroissant</option><option value="paid_amount_asc">Montant croissant</option></select></label><div><button className="btn btn-primary" disabled={busy} type="submit"><Icon name={busy ? "refresh-2" : "search-normal"} size={18}/>Filtrer</button><button aria-label="Réinitialiser les filtres" className="meeting-package-sales__reset" disabled={busy} onClick={reset} title="Réinitialiser" type="button"><Icon name="refresh-2" size={18}/></button></div></form>
    {error ? <p className="meeting-settings__feedback is-danger mt-12" role="alert"><Icon name="danger" size={17}/>{error}</p> : null}
    <section className="meeting-package-sales__list mt-16" aria-live="polite">{workspace.items.map((item) => <SaleCard item={item} key={item.public_id} sold={sold}/>)}{!workspace.items.length ? <div className="meeting-settings__empty bg-white rounded-24 p-24"><Icon name="calendar" size={42}/><h3>Aucun forfait {sold ? "vendu" : "acheté"}</h3><p>Les nouvelles opérations apparaîtront ici automatiquement.</p></div> : null}</section>
    {workspace.page.last > 1 ? <nav aria-label="Pagination" className="meeting-package-sales__pagination mt-16"><button disabled={busy || workspace.page.current <= 1} onClick={() => void load({ ...filters, page: workspace.page.current - 1 })} type="button"><Icon name="arrow-left" size={18}/></button><span>Page {workspace.page.current} sur {workspace.page.last}</span><button disabled={busy || workspace.page.current >= workspace.page.last} onClick={() => void load({ ...filters, page: workspace.page.current + 1 })} type="button"><Icon name="arrow-right" size={18}/></button></nav> : null}
  </main>;
}

function SaleCard({ item, sold }: { item: MeetingPackageSale; sold: boolean }) { return <article className="bg-white rounded-24 p-20"><span className="meeting-package-sales__avatar">{item.counterpart.avatar_url ? <Image alt="" height={48} loading="lazy" src={item.counterpart.avatar_url} unoptimized width={48}/> : <Icon name="profile-circle" size={25}/>}</span><div className="meeting-package-sales__body"><div><h2>{item.package_title}</h2><span className={`meeting-packages__status ${item.status === "open" ? "is-enabled" : ""}`}>{item.status === "open" ? "Ouvert" : "Terminé"}</span></div><p>{sold ? "Apprenant" : "Formateur"} : {item.counterpart.name} · expiration {formatDate(item.expires_at)}</p><small>{item.finished_sessions}/{item.session_count} terminée(s) · {item.scheduled_sessions} planifiée(s) · {item.unscheduled_sessions} à planifier · {formatMoney(item.paid_amount_minor, item.currency)}</small></div><div className="meeting-package-sales__actions">{item.counterpart.profile_url ? <a aria-label={`Voir le profil de ${item.counterpart.name}`} href={item.counterpart.profile_url} title="Voir le profil"><Icon name="profile-circle" size={19}/></a> : null}<a aria-label={`Voir les séances de ${item.package_title}`} href={item.sessions_url} title="Voir les séances"><Icon name="calendar-tick" size={19}/></a></div></article>; }
function Summary({ icon, label, value }: { icon: "calendar" | "tick-circle" | "archive" | "card" | "clock-1"; label: string; value: string | number }) { return <article className="bg-white rounded-16 p-16"><Icon name={icon} size={22}/><div><strong>{value}</strong><span>{label}</span></div></article>; }
function queryString(filters: MeetingPackageSalesFilters) { const query = new URLSearchParams(); for (const [key, value] of Object.entries(filters)) if (value !== "" && !(key === "page" && value === 1)) query.set(key, String(value)); return query.toString(); }
function formatMoney(value: number | undefined, currency: string) { if (value === undefined) return "—"; if (currency === "MIX" || currency === "") return new Intl.NumberFormat("fr-FR").format(value / 100); try { return new Intl.NumberFormat("fr-FR", { style: "currency", currency }).format(value / 100); } catch { return `${currency} ${(value / 100).toFixed(2)}`; } }
function formatDuration(minutes: number) { const hours = minutes / 60; return `${new Intl.NumberFormat("fr-FR", { maximumFractionDigits: 1 }).format(hours)} h`; }
function formatDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium" }).format(new Date(value)); }
