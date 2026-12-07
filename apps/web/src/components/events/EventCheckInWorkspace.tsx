"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import type { CommerceEventAttendee } from "@/lib/commerce-api";

interface AttendeeEnvelope { success?: boolean; data?: CommerceEventAttendee[]; error?: { message?: string }; meta?: { event?: { public_id: string; slug: string; title: string }; pagination?: { current_page: number; last_page: number; per_page: number; total: number } }; }
interface CheckInEnvelope { success?: boolean; data?: { ticket: CommerceEventAttendee; event_id: string }; error?: { code?: string; message?: string }; }

export function EventCheckInWorkspace() {
  const [eventIdentifier, setEventIdentifier] = useState("");
  const [ticketID, setTicketID] = useState("");
  const [token, setToken] = useState("");
  const [eventTitle, setEventTitle] = useState("Contrôle des entrées");
  const [items, setItems] = useState<CommerceEventAttendee[]>([]);
  const [total, setTotal] = useState(0);
  const [status, setStatus] = useState("");
  const [search, setSearch] = useState("");
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(false);
  const [feedback, setFeedback] = useState("");
  const [feedbackTone, setFeedbackTone] = useState<"success" | "danger" | "info">("info");
  const requestID = useRef(crypto.randomUUID());

  useEffect(() => {
    const values = new URLSearchParams(window.location.hash.replace(/^#/, ""));
    const scannedEvent = values.get("event")?.trim() ?? "";
    const scannedTicket = values.get("ticket")?.trim() ?? "";
    const scannedToken = values.get("token")?.trim() ?? "";
    if (window.location.hash) window.history.replaceState(window.history.state, "", window.location.pathname + window.location.search);
    const frame = window.requestAnimationFrame(() => {
      if (scannedEvent) setEventIdentifier(scannedEvent);
      if (scannedTicket) setTicketID(scannedTicket);
      if (scannedToken) setToken(scannedToken);
      if (scannedEvent) void loadAttendees(scannedEvent, "", "");
    });
    return () => window.cancelAnimationFrame(frame);
  // The scanner payload must be consumed once, never after state refreshes.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  async function loadAttendees(identifier = eventIdentifier, selectedStatus = status, query = search) {
    if (!identifier.trim()) { setFeedbackTone("danger"); setFeedback("Indiquez l’identifiant de l’événement."); return; }
    setLoading(true); setFeedback("");
    try {
      const parameters = new URLSearchParams({ status: selectedStatus, search: query, page: "1" });
      const response = await fetch(`/api/v3/me/events/${encodeURIComponent(identifier.trim())}/attendees?${parameters}`, { credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json" } });
      const payload = await response.json() as AttendeeEnvelope;
      if (response.status === 401) openLogin();
      if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? "La liste des participants n’est pas disponible.");
      setItems(payload.data ?? []); setTotal(payload.meta?.pagination?.total ?? 0); setEventTitle(payload.meta?.event?.title ?? "Contrôle des entrées");
    } catch (caught) { setItems([]); setTotal(0); setFeedbackTone("danger"); setFeedback(caught instanceof Error ? caught.message : "La liste des participants n’est pas disponible."); }
    finally { setLoading(false); }
  }

  async function checkIn(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy || !eventIdentifier.trim() || !ticketID.trim() || !token.trim()) return;
    setBusy(true); setFeedback("");
    try {
      const response = await fetch(`/api/v3/me/events/${encodeURIComponent(eventIdentifier.trim())}/check-ins`, { method: "POST", credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": requestID.current }, body: JSON.stringify({ ticket_public_id: ticketID.trim(), token: token.trim() }) });
      const payload = await response.json() as CheckInEnvelope;
      if (response.status === 401) openLogin();
      if (!response.ok || !payload.success || !payload.data?.ticket) throw new Error(payload.error?.message ?? "L’entrée n’a pas été validée.");
      const checked = payload.data.ticket;
      setItems((current) => current.some((item) => item.ticket_public_id === checked.ticket_public_id) ? current.map((item) => item.ticket_public_id === checked.ticket_public_id ? checked : item) : [checked, ...current]);
      setFeedbackTone("success"); setFeedback(`Entrée validée pour ${checked.buyer_name}.`); setTicketID(""); setToken(""); requestID.current = crypto.randomUUID();
    } catch (caught) { setFeedbackTone("danger"); setFeedback(caught instanceof Error ? caught.message : "L’entrée n’a pas été validée."); }
    finally { setBusy(false); }
  }

  function filter(event: FormEvent<HTMLFormElement>) { event.preventDefault(); void loadAttendees(); }
  const checkedCount = items.filter((item) => item.checked_in).length;
  return <main className="event-check-in pb-80">
    <header className="commerce-report-hero bg-white rounded-16 p-24"><div><span className="font-12 text-gray-500 text-uppercase">Espace organisateur</span><h1 className="font-24 font-weight-bold mb-0">{eventTitle}</h1><p className="font-13 text-gray-500 mt-8 mb-0">Le scan prépare la preuve. Une confirmation explicite est toujours requise avant d’enregistrer l’entrée.</p></div><span className="commerce-report-hero__icon"><Icon name="shield-tick" size={28} /></span></header>
    <section className="event-check-in__scanner bg-white rounded-20 p-20 mt-16"><div className="event-check-in__scanner-title"><span><Icon name="ticket" size={22} /></span><div><h2>Valider un billet</h2><p>Scannez le QR avec l’appareil photo du téléphone ou collez sa preuve sécurisée.</p></div></div><form onSubmit={checkIn}><label><span>Événement</span><input autoComplete="off" maxLength={128} onChange={(event) => setEventIdentifier(event.target.value)} placeholder="Identifiant ou slug" required value={eventIdentifier} /></label><label><span>Billet</span><input autoComplete="off" maxLength={36} onChange={(event) => setTicketID(event.target.value)} placeholder="UUID du billet" required value={ticketID} /></label><label><span>Preuve QR</span><input autoComplete="off" maxLength={43} onChange={(event) => setToken(event.target.value)} placeholder="Preuve signée" required type="password" value={token} /></label><button className="btn btn-primary" disabled={busy || !eventIdentifier || !ticketID || !token} type="submit"><Icon name={busy ? "refresh-2" : "shield-tick"} size={18} /><span className="ml-6">{busy ? "Validation…" : "Valider l’entrée"}</span></button></form>{feedback ? <p aria-live="polite" className={`event-check-in__feedback is-${feedbackTone}`}><Icon name={feedbackTone === "success" ? "tick-circle" : feedbackTone === "danger" ? "close-circle" : "message-text"} size={17} />{feedback}</p> : null}</section>
    <section className="event-check-in__attendees mt-16"><div className="event-check-in__summary"><article className="commerce-report-stat bg-white rounded-16 p-16"><span className="commerce-report-stat__icon"><Icon name="people" size={21} /></span><span>Participants trouvés</span><strong>{total}</strong></article><article className="commerce-report-stat bg-white rounded-16 p-16"><span className="commerce-report-stat__icon is-success"><Icon name="tick-circle" size={21} /></span><span>Contrôlés sur cette page</span><strong>{checkedCount}</strong></article></div><form className="commerce-report-filters bg-white rounded-16 p-16 mt-12" onSubmit={filter}><label><span>État</span><select onChange={(event) => setStatus(event.target.value)} value={status}><option value="">Tous</option><option value="pending">À contrôler</option><option value="checked_in">Déjà contrôlés</option><option value="refunded">Remboursés</option></select></label><label><span>Nom ou code</span><input maxLength={160} onChange={(event) => setSearch(event.target.value)} placeholder="Rechercher" value={search} /></label><button className="btn btn-outline-primary" disabled={loading || !eventIdentifier} type="submit"><Icon name={loading ? "refresh-2" : "search-normal"} size={18} /><span className="ml-6">Actualiser</span></button></form><div className="event-check-in__list mt-12">{items.length ? items.map((item) => <AttendeeCard item={item} key={item.ticket_public_id} />) : <div className="bg-white rounded-16 p-32 text-center"><Icon name={loading ? "refresh-2" : "people"} size={36} /><h2 className="font-16 mt-10">{loading ? "Chargement…" : "Aucun participant affiché"}</h2><p className="font-12 text-gray-500 mb-0">Chargez un événement géré ou modifiez les filtres.</p></div>}</div></section>
  </main>;
}

function AttendeeCard({ item }: { item: CommerceEventAttendee }) { return <article className="event-attendee-card bg-white rounded-16 p-16"><span className={`event-attendee-card__icon${item.checked_in ? " is-checked" : ""}`}><Icon name={item.checked_in ? "tick-circle" : "profile-circle"} size={22} /></span><div><div className="d-flex align-items-start justify-content-between gap-8"><span><strong>{item.buyer_name}</strong><small>{item.ticket_title} · {item.code}</small></span><span className={`commerce-status is-${item.status}`}>{item.status === "refunded" ? "Remboursé" : item.checked_in ? "Contrôlé" : "À contrôler"}</span></div>{item.checked_in_at ? <p><Icon name="clock-1" size={14} /> Entrée validée le {formatDate(item.checked_in_at)}</p> : null}</div></article>; }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function openLogin() { window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: window.location.pathname } })); }
function formatDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short", timeZone: "Africa/Johannesburg" }).format(new Date(value)); }
