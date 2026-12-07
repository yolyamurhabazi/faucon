"use client";

import type { Route } from "next";
import { useRouter } from "next/navigation";
import { useRef, useState, type FormEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import type { ForumEnvelope, ForumTopic } from "@/lib/forum-types";

export function ForumTopicComposer({ forumPublicID, closed }: { forumPublicID: string; closed: boolean }) {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const requestID = useRef(crypto.randomUUID());

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    setBusy(true); setError("");
    try {
      const response = await fetch("/api/v3/forums/topics", { method: "POST", credentials: "same-origin", headers: mutationHeaders(requestID.current), body: JSON.stringify({ forum_public_id: forumPublicID, title: title.trim(), description: description.trim() }) });
      const payload = await response.json() as ForumEnvelope<{ topic: ForumTopic; reused: boolean }>;
      if (response.status === 401) openLogin();
      if (!response.ok || !payload.success || !payload.data?.topic) throw new Error(payload.error?.message ?? "La discussion n’a pas été créée.");
      requestID.current = crypto.randomUUID();
      router.push(payload.data.topic.canonical_path as Route);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "La discussion n’a pas été créée.");
    } finally { setBusy(false); }
  }

  if (closed) return <span className="forum-closed-label"><Icon name="archive" size={18} />Forum fermé</span>;
  if (!open) return <button className="btn btn-primary forum-create-button" onClick={() => setOpen(true)} type="button"><Icon name="add-square" size={19} /><span>Nouvelle discussion</span></button>;
  return <form className="forum-composer bg-white rounded-20" onSubmit={submit}>
    <div className="forum-composer__heading"><span><Icon name="edit-2" size={21} />Créer une discussion</span><button aria-label="Fermer" className="forum-icon-button" onClick={() => setOpen(false)} type="button"><Icon name="close-circle" size={20} /></button></div>
    <label htmlFor="forum-topic-title">Titre</label><input className="form-control" id="forum-topic-title" maxLength={180} minLength={3} onChange={(event) => setTitle(event.target.value)} required value={title} />
    <label htmlFor="forum-topic-description">Votre message</label><textarea className="form-control" id="forum-topic-description" maxLength={10000} minLength={3} onChange={(event) => setDescription(event.target.value)} required rows={5} value={description} />
    {error ? <p className="forum-form-error" role="alert">{error}</p> : null}
    <div className="forum-composer__actions"><button className="btn btn-outline-primary" onClick={() => setOpen(false)} type="button">Annuler</button><button className="btn btn-primary" disabled={busy || title.trim().length < 3 || description.trim().length < 3} type="submit"><Icon name="send-2" size={18} /><span>{busy ? "Publication…" : "Publier"}</span></button></div>
  </form>;
}

function mutationHeaders(idempotencyKey: string) { return { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": idempotencyKey }; }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function openLogin() { window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: window.location.pathname + window.location.search } })); }
