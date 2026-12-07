"use client";

import Link from "next/link";
import { FormEvent, useRef, useState } from "react";

import { Icon } from "@/components/theme/Icon";
import type { MeetingPackageEnvelope, MeetingPackageSession, MeetingPackageSessionAccess, MeetingPackageSessionMutationResult, MeetingPackageSessionWorkspaceData } from "@/lib/meeting-packages-types";

const statusLabels = { draft: "À planifier", active: "Prête", inactive: "Inactive", finished: "Terminée", canceled: "Annulée" } as const;
type Dialog = { mode: "schedule" | "configure" | "join" | "finish"; session: MeetingPackageSession };

export function MeetingPackageSessionsWorkspace({ initial }: { initial: MeetingPackageSessionWorkspaceData }) {
  const [workspace, setWorkspace] = useState(initial);
  const [dialog, setDialog] = useState<Dialog | null>(null);
  const [access, setAccess] = useState<MeetingPackageSessionAccess | null>(null);
  const [busy, setBusy] = useState("");
  const [message, setMessage] = useState("");
  const [earliestSchedule] = useState(() => toLocalInput(new Date(new Date(initial.server_time).getTime() + 60_000).toISOString()));
  const keys = useRef(new Map<string, string>());
  const sold = workspace.view === "sold";
  const base = `/api/v3/me/meeting-package-sales/${workspace.view}/${workspace.sale.public_id}/sessions`;

  const replace = (session: MeetingPackageSession) => setWorkspace(current => {
    const sessions = current.sessions.map(item => item.public_id === session.public_id ? session : item);
    return { ...current, sessions, sale: { ...current.sale, finished_sessions: sessions.filter(item => item.status === "finished").length, scheduled_sessions: sessions.filter(item => item.status !== "finished" && Boolean(item.scheduled_at)).length, unscheduled_sessions: sessions.filter(item => item.status !== "finished" && !item.scheduled_at).length } };
  });
  const close = () => { if (!busy) { setDialog(null); setAccess(null); } };

  const schedule = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!dialog || dialog.mode !== "schedule") return;
    const value = String(new FormData(event.currentTarget).get("scheduled_at") ?? "");
    const scheduledAt = new Date(value);
    if (!value || Number.isNaN(scheduledAt.valueOf())) { setMessage("Choisissez une date valide."); return; }
    await perform(dialog.session, "schedule", "PATCH", { scheduled_at: scheduledAt.toISOString() }, "La séance a été planifiée.");
  };

  const configure = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!dialog || dialog.mode !== "configure") return;
    const data = new FormData(event.currentTarget);
    await perform(dialog.session, "access", "PUT", { link: String(data.get("link") ?? "").trim(), password: String(data.get("password") ?? "").trim() }, "L’accès chiffré est prêt pour les deux participants.");
  };

  const perform = async (session: MeetingPackageSession, action: "schedule" | "access" | "finish", method: "PATCH" | "PUT" | "POST", body: object, success: string) => {
    const scope = `${action}:${workspace.view}:${session.public_id}`;
    setBusy(scope); setMessage("");
    try {
      const result = await mutate<MeetingPackageSessionMutationResult>(`${base}/${session.public_id}/${action}`, method, body, mutationKey(keys.current, scope));
      keys.current.delete(scope); replace(result.session); setDialog(null); setAccess(null); setMessage(success);
    } catch (error) { setMessage(error instanceof Error ? error.message : "Action impossible."); }
    finally { setBusy(""); }
  };

  const reveal = async (session: MeetingPackageSession) => {
    setBusy(`join:${session.public_id}`); setMessage(""); setAccess(null);
    try {
      const response = await fetch(`${base}/${session.public_id}/access`, { credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json" } });
      const payload = await response.json() as MeetingPackageEnvelope<MeetingPackageSessionAccess>;
      if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Accès indisponible.");
      setAccess(payload.data); setDialog({ mode: "join", session });
    } catch (error) { setMessage(error instanceof Error ? error.message : "Accès indisponible."); }
    finally { setBusy(""); }
  };

  return <main className="meeting-package-sessions">
    <header className="meeting-package-sessions__hero bg-white rounded-24 p-24">
      <span><Icon name="calendar-tick" size={29}/></span>
      <div><small>FORFAIT DE RENDEZ-VOUS</small><h1>{workspace.sale.package_title}</h1><p>{sold ? "Planifiez les séances et partagez leur accès avec l’apprenant." : "Consultez vos séances et rejoignez-les depuis cet espace sécurisé."}</p></div>
      <Link className="btn btn-outline-primary" href={sold ? "/panel/meetings/sold-packages" : "/panel/meetings/purchased-packages"}><Icon name="arrow-left" size={18}/>Retour aux forfaits</Link>
    </header>

    <section className="meeting-package-sessions__summary mt-16" aria-label="Résumé du forfait">
      <Summary icon="profile-circle" label={sold ? "Apprenant" : "Formateur"} value={workspace.sale.counterpart.name}/>
      <Summary icon="calendar" label="Expiration" value={formatDate(workspace.sale.expires_at)}/>
      <Summary icon="clock-1" label="Durée" value={`${workspace.sale.session_duration_minutes} min`}/>
      <Summary icon="tick-circle" label="Progression" value={`${workspace.sale.finished_sessions}/${workspace.sale.session_count}`}/>
    </section>
    {message ? <p className="meeting-bookings__notice mt-12" role="status">{message}</p> : null}

    <section className="meeting-package-sessions__list mt-16" aria-live="polite">
      {workspace.sessions.map(session => <article className="bg-white rounded-20 p-20" key={session.public_id}>
        <span className="meeting-package-sessions__number">{session.sequence_number}</span>
        <div className="meeting-package-sessions__body"><div><h2>Séance {session.sequence_number}</h2><span className={`meeting-bookings__status is-${session.status}`}>{statusLabels[session.status]}</span></div><p>{session.scheduled_at ? formatDate(session.scheduled_at) : "Date à définir avec le participant"}</p><small><Icon name="clock-1" size={15}/>{session.duration_minutes} minutes{session.access_configured ? " · accès configuré" : " · accès non configuré"}</small></div>
        <div className="meeting-package-sessions__actions">
          {session.capabilities.can_schedule ? <button aria-label={`Planifier la séance ${session.sequence_number}`} disabled={Boolean(busy)} onClick={() => setDialog({ mode: "schedule", session })} title="Planifier" type="button"><Icon name="calendar-edit" size={20}/></button> : null}
          {session.capabilities.can_configure_access ? <button aria-label={`Configurer l’accès de la séance ${session.sequence_number}`} disabled={Boolean(busy)} onClick={() => setDialog({ mode: "configure", session })} title={session.access_configured ? "Modifier l’accès" : "Configurer l’accès"} type="button"><Icon name="video" size={20}/></button> : null}
          {session.capabilities.can_join ? <button aria-label={`Rejoindre la séance ${session.sequence_number}`} disabled={Boolean(busy)} onClick={() => void reveal(session)} title="Rejoindre" type="button"><Icon name={busy === `join:${session.public_id}` ? "refresh-2" : "video-play"} size={20}/></button> : null}
          {session.capabilities.can_finish ? <button aria-label={`Terminer la séance ${session.sequence_number}`} disabled={Boolean(busy)} onClick={() => setDialog({ mode: "finish", session })} title="Terminer" type="button"><Icon name="tick-circle" size={20}/></button> : null}
        </div>
      </article>)}
    </section>

    {dialog ? <div className="meeting-bookings__modal" onMouseDown={event => { if (event.currentTarget === event.target) close(); }} role="presentation"><section aria-labelledby="package-session-dialog-title" aria-modal="true" className="bg-white rounded-24 p-24" role="dialog"><header><span><Icon name={dialog.mode === "finish" ? "tick-circle" : dialog.mode === "schedule" ? "calendar-edit" : "video"} size={24}/></span><div><small>SÉANCE {dialog.session.sequence_number}</small><h2 id="package-session-dialog-title">{dialog.mode === "schedule" ? "Planifier la séance" : dialog.mode === "configure" ? "Configurer l’accès" : dialog.mode === "join" ? "Rejoindre la séance" : "Terminer la séance"}</h2></div><button aria-label="Fermer" disabled={Boolean(busy)} onClick={close} title="Fermer" type="button"><Icon name="close-circle" size={22}/></button></header>
      {dialog.mode === "schedule" ? <form onSubmit={schedule}><label><span>Date et heure</span><input autoFocus className="form-control" defaultValue={toLocalInput(dialog.session.scheduled_at)} max={toLocalInput(workspace.sale.expires_at)} min={earliestSchedule} name="scheduled_at" required type="datetime-local"/></label><p className="meeting-bookings__privacy"><Icon name="shield-tick" size={18}/>La date doit être future et antérieure à l’expiration du forfait.</p><button className="btn btn-primary" disabled={Boolean(busy)} type="submit"><Icon name={busy ? "refresh-2" : "calendar-tick"} size={18}/>{busy ? "Planification…" : "Confirmer la date"}</button></form> : null}
      {dialog.mode === "configure" ? <form onSubmit={configure}><label><span>Lien sécurisé de la visioconférence</span><input autoFocus className="form-control" maxLength={2048} name="link" placeholder="https://…" required type="url"/></label><label><span>Mot de passe facultatif</span><input autoComplete="off" className="form-control" maxLength={200} name="password" type="text"/></label><p className="meeting-bookings__privacy"><Icon name="shield-tick" size={18}/>Le lien et le code sont chiffrés ; seuls le formateur et l’apprenant peuvent les révéler.</p><button className="btn btn-primary" disabled={Boolean(busy)} type="submit"><Icon name={busy ? "refresh-2" : "tick-circle"} size={18}/>{busy ? "Chiffrement…" : "Enregistrer l’accès"}</button></form> : null}
      {dialog.mode === "join" && access ? <div className="meeting-bookings__join"><p><span>Lien de séance</span><a href={access.link} rel="noopener noreferrer" target="_blank">{access.link}</a></p>{access.password ? <p><span>Code d’accès</span><strong>{access.password}</strong><button aria-label="Copier le code" onClick={() => void navigator.clipboard.writeText(access.password ?? "")} title="Copier" type="button"><Icon name="document-copy" size={18}/></button></p> : null}<a className="btn btn-primary" href={access.link} rel="noopener noreferrer" target="_blank"><Icon name="video-play" size={18}/>Ouvrir la séance</a></div> : null}
      {dialog.mode === "finish" ? <div className="meeting-bookings__finish"><p>La clôture est définitive : le lien ne sera plus révélé et la progression du forfait sera mise à jour.</p><div><button className="btn btn-outline-primary" disabled={Boolean(busy)} onClick={close} type="button">Annuler</button><button className="btn btn-primary" disabled={Boolean(busy)} onClick={() => void perform(dialog.session, "finish", "POST", {}, "La séance est terminée.")} type="button"><Icon name={busy ? "refresh-2" : "tick-circle"} size={18}/>{busy ? "Clôture…" : "Confirmer"}</button></div></div> : null}
    </section></div> : null}
  </main>;
}

function Summary({ icon, label, value }: { icon: "profile-circle" | "calendar" | "clock-1" | "tick-circle"; label: string; value: string }) { return <article className="bg-white rounded-16 p-16"><Icon name={icon} size={22}/><div><span>{label}</span><strong>{value}</strong></div></article>; }
function formatDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short" }).format(new Date(value)); }
function toLocalInput(value?: string) { if (!value) return ""; const date = new Date(value); const local = new Date(date.getTime() - date.getTimezoneOffset() * 60_000); return local.toISOString().slice(0, 16); }
function mutationKey(keys: Map<string, string>, scope: string) { const existing = keys.get(scope); if (existing) return existing; const created = crypto.randomUUID(); keys.set(scope, created); return created; }
function csrfToken() { const raw = document.cookie.split(";").map(value => value.trim()).find(value => value.startsWith("lms_csrf_v3="))?.slice("lms_csrf_v3=".length) ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
async function mutate<T>(url: string, method: "PATCH" | "PUT" | "POST", body: object, key: string) { const response = await fetch(url, { method, credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": key }, body: JSON.stringify(body) }); const payload = await response.json() as MeetingPackageEnvelope<T>; if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Action impossible."); return payload.data; }
