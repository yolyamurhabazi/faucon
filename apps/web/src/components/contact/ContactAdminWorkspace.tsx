"use client";

import Link from "next/link";
import { useMemo, useRef, useState } from "react";
import { Icon } from "@/components/theme/Icon";
import type { ContactAdminMessage, ContactAdminPage } from "@/lib/contact-admin-api";

interface Envelope {
  success?: boolean;
  data?: { message?: ContactAdminMessage; deleted?: boolean };
  error?: { message?: string };
}

export function ContactAdminWorkspace({ initial, filters }: { initial: ContactAdminPage; filters: { search: string; status: string } }) {
  const [items, setItems] = useState(initial.items);
  const [selectedID, setSelectedID] = useState(initial.items[0]?.public_id ?? "");
  const [reply, setReply] = useState(initial.items[0]?.reply ?? "");
  const [busy, setBusy] = useState("");
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  const keys = useRef<Record<string, string>>({});
  const selected = useMemo(() => items.find((item) => item.public_id === selectedID) ?? items[0], [items, selectedID]);

  const select = (item: ContactAdminMessage) => {
    setSelectedID(item.public_id);
    setReply(item.reply ?? "");
    setError("");
    setNotice("");
  };

  const sendReply = async () => {
    if (!selected || busy || reply.trim().length < 2) {
      setError("Rédigez une réponse avant l’envoi.");
      return;
    }
    const operation = `reply:${selected.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation);
    setError("");
    setNotice("");
    try {
      const response = await fetch(`/api/v3/admin/contact-messages/${encodeURIComponent(selected.public_id)}/reply`, {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": keys.current[operation] },
        body: JSON.stringify({ reply: reply.trim() }),
      });
      const payload = await response.json() as Envelope;
      if (!response.ok || !payload.success || !payload.data?.message) throw new Error(payload.error?.message ?? "La réponse n’a pas été enregistrée.");
      delete keys.current[operation];
      const updated = payload.data.message;
      setItems((current) => current.map((item) => item.public_id === updated.public_id ? updated : item));
      setNotice("Réponse enregistrée. L’envoi e-mail est pris en charge par la file sécurisée.");
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "La réponse n’a pas été enregistrée.");
    } finally {
      setBusy("");
    }
  };

  const remove = async () => {
    if (!selected || busy || !window.confirm(`Supprimer le message de ${selected.name} ? Cette action le retire de la file administrative.`)) return;
    const operation = `delete:${selected.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation);
    setError("");
    setNotice("");
    try {
      const response = await fetch(`/api/v3/admin/contact-messages/${encodeURIComponent(selected.public_id)}`, {
        method: "DELETE",
        credentials: "same-origin",
        headers: { "X-CSRF-Token": csrfToken(), "Idempotency-Key": keys.current[operation] },
      });
      const payload = await response.json() as Envelope;
      if (!response.ok || !payload.success || !payload.data?.deleted) throw new Error(payload.error?.message ?? "Le message n’a pas été supprimé.");
      delete keys.current[operation];
      setItems((current) => current.filter((item) => item.public_id !== selected.public_id));
      setSelectedID("");
      setReply("");
      setNotice("Message retiré de la file administrative.");
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "Le message n’a pas été supprimé.");
    } finally {
      setBusy("");
    }
  };

  return <div className="contact-admin">
    <header className="contact-admin__hero bg-white rounded-24 p-24">
      <span className="contact-admin__hero-icon"><Icon name="message-notif" size={27} /></span>
      <div><span className="font-11 text-gray-500 text-uppercase">Administration</span><h1 className="font-24 mb-2">Messages de contact</h1><p className="font-12 text-gray-500 mb-0">{initial.pagination.total} message{initial.pagination.total > 1 ? "s" : ""} reçu{initial.pagination.total > 1 ? "s" : ""} depuis le formulaire public.</p></div>
    </header>
    <form action="/panel/admin/contact-messages" className="contact-admin__filters bg-white rounded-16 p-12 mt-16" method="get">
      <label><span className="sr-only">Rechercher</span><Icon name="search-normal" size={18} /><input defaultValue={filters.search} maxLength={200} name="search" placeholder="Nom, e-mail, sujet ou contenu" /></label>
      <select aria-label="Filtrer par statut" defaultValue={filters.status} name="status"><option value="">Tous les statuts</option><option value="pending">En attente</option><option value="replied">Répondu</option><option value="closed">Fermé</option><option value="spam">Indésirable</option></select>
      <button className="btn btn-primary" type="submit"><Icon name="search-normal" size={18} /><span>Filtrer</span></button>
      {(filters.search || filters.status) ? <Link className="btn btn-outline-secondary" href="/panel/admin/contact-messages"><Icon name="refresh-2" size={18} /><span>Réinitialiser</span></Link> : null}
    </form>
    {error ? <p className="commerce-cart__error mt-12" role="alert">{error}</p> : null}
    {notice ? <p className="contact-admin__notice mt-12" role="status">{notice}</p> : null}
    <section className="contact-admin__workspace mt-16">
      <aside aria-label="Liste des messages" className="contact-admin__list bg-white rounded-20">
        {items.length ? items.map((item) => <button className={`contact-admin__item${selected?.public_id === item.public_id ? " is-active" : ""}`} key={item.public_id} onClick={() => select(item)} type="button">
          <span className={`contact-admin__status is-${item.status}`} aria-label={statusLabel(item.status)} />
          <span><strong>{item.name}</strong><small>{item.subject}</small><time>{formatDate(item.submitted_at)}</time></span>
        </button>) : <div className="contact-admin__empty"><Icon name="message-search" size={36} /><strong>Aucun message</strong><span>La file ne contient aucun élément pour ces filtres.</span></div>}
        <Pagination current={initial.pagination.current_page} last={initial.pagination.last_page} filters={filters} />
      </aside>
      <article className="contact-admin__detail bg-white rounded-20">
        {selected ? <>
          <header><div><span className={`contact-admin__badge is-${selected.status}`}>{statusLabel(selected.status)}</span><h2>{selected.subject}</h2><p>{selected.name} · <a href={`mailto:${selected.email}`}>{selected.email}</a> · <a href={`tel:${selected.phone}`}>{selected.phone}</a></p></div><button aria-label="Supprimer le message" className="lms-icon-button is-danger" disabled={Boolean(busy)} onClick={() => void remove()} title="Supprimer" type="button"><Icon name={busy.startsWith("delete:") ? "refresh-2" : "trash"} size={21} /></button></header>
          <div className="contact-admin__message"><span>Message reçu le {formatDate(selected.submitted_at, true)}</span><p>{selected.message}</p></div>
          {selected.status === "pending" ? <div className="contact-admin__reply"><label htmlFor="contact-admin-reply">Réponse</label><textarea id="contact-admin-reply" maxLength={10000} onChange={(event) => setReply(event.target.value)} placeholder="Rédigez une réponse claire et professionnelle…" rows={9} value={reply} /><div><span>{reply.trim().length}/10 000</span><button className="btn btn-primary" disabled={Boolean(busy) || reply.trim().length < 2} onClick={() => void sendReply()} type="button"><Icon name={busy.startsWith("reply:") ? "refresh-2" : "send-2"} size={18} /><span>Enregistrer et envoyer</span></button></div></div> : <div className="contact-admin__reply is-readonly"><div className="contact-admin__delivery"><Icon name={deliveryIcon(selected.reply_delivery_status)} size={18} /><span>{deliveryLabel(selected.reply_delivery_status)}</span></div><p>{selected.reply || "Aucune réponse conservée."}</p>{selected.reply_delivery_error ? <small>{selected.reply_delivery_error}</small> : null}</div>}
        </> : <div className="contact-admin__empty is-detail"><Icon name="messages" size={48} /><strong>Sélectionnez un message</strong><span>Son contenu et les actions disponibles apparaîtront ici.</span></div>}
      </article>
    </section>
  </div>;
}

function Pagination({ current, last, filters }: { current: number; last: number; filters: { search: string; status: string } }) {
  if (last <= 1) return null;
  const href = (page: number) => { const query = new URLSearchParams({ page: String(page) }); if (filters.search) query.set("search", filters.search); if (filters.status) query.set("status", filters.status); return `/panel/admin/contact-messages?${query}` as const; };
  return <nav aria-label="Pagination des messages" className="contact-admin__pagination">{current > 1 ? <Link href={href(current - 1)}><Icon name="arrow-left" size={18} /><span>Précédent</span></Link> : <span />}<strong>{current}/{last}</strong>{current < last ? <Link href={href(current + 1)}><span>Suivant</span><Icon name="arrow-right" size={18} /></Link> : <span />}</nav>;
}
function statusLabel(value: ContactAdminMessage["status"]) { return { pending: "En attente", replied: "Répondu", closed: "Fermé", spam: "Indésirable" }[value]; }
function deliveryLabel(value: ContactAdminMessage["reply_delivery_status"]) { return { not_requested: "Aucun envoi demandé", pending: "E-mail en attente", processing: "Envoi en cours", sent: "E-mail envoyé", failed: "Échec temporaire de l’envoi" }[value]; }
function deliveryIcon(value: ContactAdminMessage["reply_delivery_status"]): "tick-circle" | "clock-1" | "refresh-2" | "danger" { return value === "sent" ? "tick-circle" : value === "processing" ? "refresh-2" : value === "failed" ? "danger" : "clock-1"; }
function formatDate(value: string, detailed = false) { return new Intl.DateTimeFormat("fr-FR", detailed ? { dateStyle: "medium", timeStyle: "short" } : { dateStyle: "medium" }).format(new Date(value)); }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
