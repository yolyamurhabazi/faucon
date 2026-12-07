"use client";

import { useRef, useState, type FormEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import type { EventAPIEnvelope } from "@/lib/event-types";

export function EventActions({ identifier, title }: { identifier: string; title: string }) {
  const [reportOpen, setReportOpen] = useState(false);
  const [reason, setReason] = useState("other");
  const [message, setMessage] = useState("");
  const [feedback, setFeedback] = useState("");
  const [busy, setBusy] = useState(false);
  const requestID = useRef(crypto.randomUUID());

  async function share() {
    try {
      if (navigator.share) await navigator.share({ title, url: window.location.href });
      else { await navigator.clipboard.writeText(window.location.href); setFeedback("Lien copié."); }
    } catch (caught) { if ((caught as Error).name !== "AbortError") setFeedback("Le lien n’a pas pu être partagé."); }
  }

  async function report(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (busy || message.trim().length < 3) return;
    setBusy(true); setFeedback("");
    try {
      const response = await fetch(`/api/v3/events/${encodeURIComponent(identifier)}/reports`, { method: "POST", credentials: "same-origin", headers: { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": requestID.current }, body: JSON.stringify({ reason, message: message.trim() }) });
      const payload = await response.json() as EventAPIEnvelope<{ public_id: string; reused: boolean }>;
      if (response.status === 401) openLogin();
      if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? "Le signalement n’a pas été envoyé.");
      setReportOpen(false); setMessage(""); requestID.current = crypto.randomUUID(); setFeedback(payload.data?.reused ? "Ce signalement était déjà enregistré." : "Signalement envoyé à la modération.");
    } catch (caught) { setFeedback(caught instanceof Error ? caught.message : "Action impossible pour le moment."); }
    finally { setBusy(false); }
  }

  return <div className="event-actions">
    <button className="btn btn-outline-primary" onClick={() => void share()} type="button"><Icon name="share" size={18} /><span>Partager</span></button>
    <button className="btn btn-outline-danger" onClick={() => setReportOpen(true)} type="button"><Icon name="flag" size={18} /><span>Signaler</span></button>
    {feedback ? <span aria-live="polite" className="event-actions__feedback">{feedback}</span> : null}
    {reportOpen ? <div aria-modal="true" className="event-report-modal" role="dialog"><button aria-label="Fermer" className="event-report-modal__backdrop" onClick={() => setReportOpen(false)} type="button" /><form className="event-report-modal__panel bg-white rounded-20" onSubmit={report}><header><strong>Signaler cet événement</strong><button aria-label="Fermer" onClick={() => setReportOpen(false)} type="button"><Icon name="close-circle" size={22} /></button></header><label>Motif<select className="form-control" onChange={(event) => setReason(event.target.value)} value={reason}><option value="spam">Spam</option><option value="misleading">Information trompeuse</option><option value="inappropriate">Contenu inapproprié</option><option value="copyright">Droits d’auteur</option><option value="other">Autre</option></select></label><label>Description<textarea className="form-control" maxLength={2000} minLength={3} onChange={(event) => setMessage(event.target.value)} required rows={4} value={message} /></label><button className="btn btn-danger" disabled={busy || message.trim().length < 3} type="submit"><Icon name="send-2" size={18} />{busy ? "Envoi…" : "Envoyer"}</button></form></div> : null}
  </div>;
}

function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function openLogin() { window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: window.location.pathname + window.location.search } })); }
