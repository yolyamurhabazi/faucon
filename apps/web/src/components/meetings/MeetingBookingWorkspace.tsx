"use client";

import Link from "next/link";
import { FormEvent, useCallback, useEffect, useRef, useState } from "react";

import { Icon } from "@/components/theme/Icon";
import type { MeetingBooking, MeetingBookingAccess, MeetingBookingEnvelope, MeetingBookingFilters, MeetingBookingMutationResult, MeetingBookingStatus, MeetingBookingWorkspaceData } from "@/lib/meeting-bookings-types";

const statusLabels: Record<MeetingBookingStatus, string> = { pending: "En attente", open: "Confirmé", finished: "Terminé", canceled: "Annulé" };

export function MeetingBookingWorkspace({ initial, initialFilters }: { initial: MeetingBookingWorkspaceData; initialFilters: MeetingBookingFilters }) {
  const [workspace, setWorkspace] = useState(initial);
  const [filters, setFilters] = useState(initialFilters);
  const [busy, setBusy] = useState(false);
  const [actionBusy, setActionBusy] = useState("");
  const [message, setMessage] = useState("");
  const [dialog, setDialog] = useState<{ mode: "configure" | "join" | "finish"; booking: MeetingBooking } | null>(null);
  const [access, setAccess] = useState<MeetingBookingAccess | null>(null);
  const mutationKeys = useRef(new Map<string, string>());
  const view = initial.view;
  const canonical = view === "requests" ? "/panel/meetings/requests" : "/panel/meetings/reservation";

  const load = useCallback(async (next: MeetingBookingFilters, updateHistory = true) => {
    if (busy) return;
    setBusy(true); setMessage("");
    const query = toQuery(next);
    try {
      const response = await fetch(`/api/v3/me/meeting-bookings/${view}?${query}`, { credentials: "same-origin", headers: { Accept: "application/json" }, cache: "no-store" });
      const payload = await response.json() as MeetingBookingEnvelope<MeetingBookingWorkspaceData>;
      if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Chargement impossible.");
      setWorkspace(payload.data); setFilters(next);
      if (updateHistory) history.pushState({ meetingFilters: next }, "", query.toString() ? `${canonical}?${query}` : canonical);
      document.querySelector("#meeting-bookings-title")?.scrollIntoView({ behavior: "smooth", block: "start" });
    } catch (error) { setMessage(error instanceof Error ? error.message : "Chargement impossible."); }
    finally { setBusy(false); }
  }, [busy, canonical, view]);

  useEffect(() => {
    const pop = () => { const next = filtersFromURL(new URL(location.href)); void load(next, false); };
    addEventListener("popstate", pop); return () => removeEventListener("popstate", pop);
  }, [load]);

  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    void load({ search: String(data.get("search") ?? "").trim(), status: String(data.get("status") ?? ""), meeting_type: String(data.get("meeting_type") ?? ""), from: String(data.get("from") ?? ""), to: String(data.get("to") ?? ""), page: 1 });
  };

  const revealAccess = async (booking: MeetingBooking) => {
    setActionBusy(`access:${booking.public_id}`); setMessage(""); setAccess(null);
    try {
      const response = await fetch(`/api/v3/me/meeting-bookings/${view}/${booking.public_id}/access`, { credentials: "same-origin", headers: { Accept: "application/json" }, cache: "no-store" });
      const payload = await response.json() as MeetingBookingEnvelope<MeetingBookingAccess>;
      if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Accès indisponible.");
      setAccess(payload.data); setDialog({ mode: "join", booking });
    } catch (error) { setMessage(error instanceof Error ? error.message : "Accès indisponible."); }
    finally { setActionBusy(""); }
  };

  const configureAccess = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!dialog || dialog.mode !== "configure") return;
    const data = new FormData(event.currentTarget);
    const scope = `configure:${dialog.booking.public_id}`;
    setActionBusy(scope); setMessage("");
    try {
      await mutateBooking<MeetingBookingMutationResult>(`/api/v3/me/meeting-bookings/requests/${dialog.booking.public_id}/access`, "PUT", { link: String(data.get("link") ?? "").trim(), password: String(data.get("password") ?? "").trim() }, mutationKey(mutationKeys.current, scope));
      mutationKeys.current.delete(scope); setDialog(null); await load(filters, false); setMessage("Accès à la séance enregistré. Le rendez-vous est maintenant ouvert.");
    } catch (error) { setMessage(error instanceof Error ? error.message : "Enregistrement impossible."); }
    finally { setActionBusy(""); }
  };

  const finishBooking = async () => {
    if (!dialog || dialog.mode !== "finish") return;
    const scope = `finish:${view}:${dialog.booking.public_id}`;
    setActionBusy(scope); setMessage("");
    try {
      await mutateBooking<MeetingBookingMutationResult>(`/api/v3/me/meeting-bookings/${view}/${dialog.booking.public_id}/finish`, "POST", {}, mutationKey(mutationKeys.current, scope));
      mutationKeys.current.delete(scope); setDialog(null); await load(filters, false); setMessage("Le rendez-vous est terminé et son historique a été mis à jour.");
    } catch (error) { setMessage(error instanceof Error ? error.message : "Clôture impossible."); }
    finally { setActionBusy(""); }
  };

  return <main className="meeting-bookings" aria-busy={busy}>
    <header className="meeting-bookings__hero bg-white rounded-24 p-24">
      <span><Icon name={view === "requests" ? "calendar-edit" : "calendar-tick"} size={29}/></span>
      <div><small>RENDEZ-VOUS PROFESSIONNELS</small><h1 id="meeting-bookings-title">{view === "requests" ? "Demandes reçues" : "Mes réservations"}</h1><p>{view === "requests" ? "Suivez les demandes liées à votre calendrier formateur." : "Retrouvez vos séances confirmées et leur état, sans exposer les accès privés."}</p></div>
      <Link className="btn btn-outline-primary" href={view === "requests" ? "/panel/meetings/reservation" : "/panel/meetings/requests"}><Icon name="repeat" size={18}/>{view === "requests" ? "Mes réservations" : "Demandes reçues"}</Link>
    </header>

    <section className="meeting-bookings__summary mt-16" aria-label="Résumé des rendez-vous">
      <Summary icon="calendar" label="Total" value={workspace.summary.total}/><Summary icon="clock-1" label="En attente" value={workspace.summary.pending}/><Summary icon="tick-circle" label="Confirmés" value={workspace.summary.open}/><Summary icon="status-up" label="Minutes actives" value={workspace.summary.active_minutes}/>
    </section>

    <form
      className="meeting-bookings__filters bg-white rounded-20 p-16 mt-16"
      key={`${filters.search}|${filters.status}|${filters.meeting_type}|${filters.from}|${filters.to}`}
      onSubmit={submit}
    >
      <label><span>Recherche</span><input className="form-control" defaultValue={filters.search} maxLength={100} name="search" placeholder={view === "requests" ? "Nom de l’apprenant" : "Nom du formateur"}/></label>
      <label><span>Statut</span><select className="form-control" defaultValue={filters.status} name="status"><option value="">Tous</option><option value="pending">En attente</option><option value="open">Confirmé</option><option value="finished">Terminé</option><option value="canceled">Annulé</option></select></label>
      <label><span>Format</span><select className="form-control" defaultValue={filters.meeting_type} name="meeting_type"><option value="">Tous</option><option value="online">En ligne</option><option value="in_person">Présentiel</option></select></label>
      <label><span>Du</span><input className="form-control" defaultValue={filters.from} name="from" type="date"/></label>
      <label><span>Au</span><input className="form-control" defaultValue={filters.to} name="to" type="date"/></label>
      <button className="btn btn-primary" disabled={busy} type="submit"><Icon name={busy ? "refresh-2" : "search-normal"} size={18}/><span>{busy ? "Chargement…" : "Filtrer"}</span></button>
    </form>
    {message ? <p className="meeting-bookings__notice mt-12" role="status">{message}</p> : null}

    <section className="meeting-bookings__list mt-16">
      {workspace.items.map(item => <article className="bg-white rounded-20 p-18" key={item.public_id}>
        <span className="meeting-bookings__avatar"><Icon name="profile-circle" size={26}/></span>
        <div className="meeting-bookings__body"><div><h2>{item.counterpart.display_name}</h2><span className={`meeting-bookings__status is-${item.status}`}>{statusLabels[item.status]}</span></div><p>{item.description || (item.meeting_type === "online" ? "Rendez-vous en ligne" : "Rendez-vous en présentiel")}</p><small><Icon name="calendar" size={15}/>{formatDate(item.starts_at)} · {item.time_label}</small><small><Icon name={item.meeting_type === "online" ? "video" : "location"} size={15}/>{item.meeting_type === "online" ? "En ligne" : "Présentiel"} · {item.participant_count} participant{item.participant_count > 1 ? "s" : ""} · {item.paid_amount_label}</small></div>
        <div className="meeting-bookings__actions">
          {item.capabilities.can_configure_access ? <button aria-label="Configurer l’accès à la séance" disabled={Boolean(actionBusy)} onClick={() => { setAccess(null); setDialog({ mode: "configure", booking: item }); }} title={item.capabilities.access_configured ? "Modifier l’accès" : "Créer l’accès"} type="button"><Icon name="video" size={20}/></button> : null}
          {item.capabilities.can_join ? <button aria-label="Afficher l’accès à la séance" disabled={Boolean(actionBusy)} onClick={() => void revealAccess(item)} title="Rejoindre"><Icon name={actionBusy === `access:${item.public_id}` ? "refresh-2" : "video-play"} size={20}/></button> : null}
          {item.capabilities.can_finish ? <button aria-label="Terminer le rendez-vous" disabled={Boolean(actionBusy)} onClick={() => setDialog({ mode: "finish", booking: item })} title="Terminer" type="button"><Icon name="tick-circle" size={20}/></button> : null}
          {item.counterpart.profile_url ? <a aria-label={`Voir le profil de ${item.counterpart.display_name}`} href={item.counterpart.profile_url} title="Voir le profil"><Icon name="eye" size={20}/></a> : null}
          <Link aria-label={`Écrire à ${item.counterpart.display_name}`} href={`/panel/professional/messages?to=${encodeURIComponent(item.counterpart.public_id)}`} title="Discuter"><Icon name="message" size={20}/></Link>
        </div>
      </article>)}
      {!workspace.items.length ? <div className="bg-white rounded-24 p-40 text-center"><Icon name="calendar-tick" size={42}/><h2 className="font-20 mt-12">Aucun rendez-vous</h2><p className="font-12 text-gray-500 mb-0">Les prochains rendez-vous correspondant aux filtres apparaîtront ici.</p></div> : null}
    </section>
    {workspace.pagination.last_page > 1 ? <nav className="meeting-bookings__pagination mt-16" aria-label="Pagination des rendez-vous"><button disabled={busy || workspace.pagination.current_page <= 1} onClick={() => void load({ ...filters, page: workspace.pagination.current_page - 1 })} type="button">‹</button><span>{workspace.pagination.current_page}/{workspace.pagination.last_page}</span><button disabled={busy || workspace.pagination.current_page >= workspace.pagination.last_page} onClick={() => void load({ ...filters, page: workspace.pagination.current_page + 1 })} type="button">›</button></nav> : null}
    {dialog ? <div className="meeting-bookings__modal" role="presentation" onMouseDown={(event) => { if (event.currentTarget === event.target && !actionBusy) setDialog(null); }}>
      <section aria-labelledby="meeting-action-title" aria-modal="true" className="bg-white rounded-24 p-24" role="dialog">
        <header><span><Icon name={dialog.mode === "finish" ? "tick-circle" : "video"} size={24}/></span><div><small>RENDEZ-VOUS SÉCURISÉ</small><h2 id="meeting-action-title">{dialog.mode === "configure" ? "Configurer la séance" : dialog.mode === "join" ? "Rejoindre la séance" : "Terminer le rendez-vous"}</h2></div><button aria-label="Fermer" disabled={Boolean(actionBusy)} onClick={() => setDialog(null)} title="Fermer" type="button"><Icon name="close-circle" size={22}/></button></header>
        <p className="meeting-bookings__modal-person"><strong>{dialog.booking.counterpart.display_name}</strong><span>{formatDate(dialog.booking.starts_at)} · {dialog.booking.time_label}</span></p>
        {dialog.mode === "configure" ? <form onSubmit={configureAccess}><label><span>Lien sécurisé de la visioconférence</span><input autoFocus className="form-control" maxLength={2048} name="link" placeholder="https://…" required type="url"/></label><label><span>Mot de passe facultatif</span><input autoComplete="off" className="form-control" maxLength={200} name="password" type="text"/></label><p className="meeting-bookings__privacy"><Icon name="shield-tick" size={18}/>Le lien et le mot de passe sont chiffrés et ne sont révélés qu’aux participants autorisés.</p><button className="btn btn-primary" disabled={Boolean(actionBusy)} type="submit"><Icon name={actionBusy ? "refresh-2" : "tick-circle"} size={18}/>{actionBusy ? "Enregistrement…" : "Enregistrer l’accès"}</button></form> : null}
        {dialog.mode === "join" && access ? <div className="meeting-bookings__join"><p><span>Lien de séance</span><a href={access.link} rel="noopener noreferrer" target="_blank">{access.link}</a></p>{access.password ? <p><span>Code d’accès</span><strong>{access.password}</strong><button aria-label="Copier le code d’accès" onClick={() => void navigator.clipboard.writeText(access.password ?? "")} title="Copier" type="button"><Icon name="document-copy" size={18}/></button></p> : null}<a className="btn btn-primary" href={access.link} rel="noopener noreferrer" target="_blank"><Icon name="video-play" size={18}/>Ouvrir la séance</a></div> : null}
        {dialog.mode === "finish" ? <div className="meeting-bookings__finish"><p>Cette action clôture le rendez-vous pour les deux participants. Le lien de séance ne sera ensuite plus accessible.</p><div><button className="btn btn-outline-primary" disabled={Boolean(actionBusy)} onClick={() => setDialog(null)} type="button">Annuler</button><button className="btn btn-primary" disabled={Boolean(actionBusy)} onClick={() => void finishBooking()} type="button"><Icon name={actionBusy ? "refresh-2" : "tick-circle"} size={18}/>{actionBusy ? "Clôture…" : "Confirmer la clôture"}</button></div></div> : null}
      </section>
    </div> : null}
  </main>;
}

function Summary({ icon, label, value }: { icon: "calendar" | "clock-1" | "tick-circle" | "status-up"; label: string; value: number }) { return <article className="bg-white rounded-16 p-16"><Icon name={icon} size={22}/><div><strong>{value}</strong><span>{label}</span></div></article>; }
function formatDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short", timeZone: "UTC" }).format(new Date(value)); }
function toQuery(filters: MeetingBookingFilters) { const query = new URLSearchParams(); for (const [key, value] of Object.entries(filters)) if (String(value ?? "").trim() && !(key === "page" && value === 1)) query.set(key, String(value)); return query; }
function filtersFromURL(url: URL): MeetingBookingFilters { return { search: url.searchParams.get("search") ?? "", status: url.searchParams.get("status") ?? "", meeting_type: url.searchParams.get("meeting_type") ?? "", from: url.searchParams.get("from") ?? "", to: url.searchParams.get("to") ?? "", page: Math.max(1, Number(url.searchParams.get("page")) || 1) }; }
function mutationKey(keys: Map<string, string>, scope: string) { const existing = keys.get(scope); if (existing) return existing; const created = crypto.randomUUID(); keys.set(scope, created); return created; }
function csrfToken() { const value = document.cookie.split(";").map(part => part.trim()).find(part => part.startsWith("lms_csrf_v3="))?.slice("lms_csrf_v3=".length); return value ? decodeURIComponent(value) : ""; }
async function mutateBooking<T>(url: string, method: "POST" | "PUT", body: object, idempotencyKey: string) { const response = await fetch(url, { method, credentials: "same-origin", headers: { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": idempotencyKey }, body: JSON.stringify(body) }); const payload = await response.json() as MeetingBookingEnvelope<T>; if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Action impossible."); return payload.data; }
