"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { Icon } from "@/components/theme/Icon";
import type { PersonalNote } from "@/lib/learning-session-api";

interface Envelope<T> { success: boolean; data?: T; error?: { message?: string }; }
const maximumAttachmentBytes = 25 * 1024 * 1024;

export function PersonalNotePanel({ courseSlug, itemID }: { courseSlug: string; itemID: string }) {
  const [note, setNote] = useState<PersonalNote | null>(null);
  const [body, setBody] = useState("");
  const [open, setOpen] = useState(false);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState("");
  const [file, setFile] = useState<File | null>(null);
  const [removeAttachment, setRemoveAttachment] = useState(false);
  const fileInput = useRef<HTMLInputElement>(null);
  const endpoint = `/api/v3/learning/course/${encodeURIComponent(courseSlug)}/items/${itemID}/note`;

  const load = useCallback(async () => {
    try {
      const response = await fetch(endpoint, { cache: "no-store", credentials: "same-origin" });
      if (response.status === 404) { setNote(null); setBody(""); return; }
      const payload = await response.json() as Envelope<PersonalNote>;
      if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Note indisponible.");
      setNote(payload.data); setBody(payload.data.body);
    } catch (error) { setMessage(error instanceof Error ? error.message : "Note indisponible."); }
    finally { setLoading(false); }
  }, [endpoint]);

  useEffect(() => {
    const timer = window.setTimeout(() => { void load(); }, 0);
    return () => window.clearTimeout(timer);
  }, [load]);

  async function save() {
    if (saving) return;
    const trimmed = body.trim();
    if (!trimmed || trimmed.length > 10000) { setMessage("La note doit contenir entre 1 et 10 000 caractères."); return; }
    if (file && file.size > maximumAttachmentBytes) { setMessage("La pièce jointe dépasse 25 Mo."); return; }
    setSaving(true); setMessage("");
    const csrf = csrfToken();
    const form = new FormData();
    form.set("body", trimmed);
    if (file) form.set("attachment", file);
    if (removeAttachment) form.set("remove_attachment", "1");
    try {
      const response = await fetch(endpoint, { method: "PUT", credentials: "same-origin", headers: { "X-CSRF-Token": csrf }, body: form });
      const payload = await response.json() as Envelope<PersonalNote>;
      if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Enregistrement impossible.");
      setNote(payload.data); setBody(payload.data.body); setFile(null); setRemoveAttachment(false); setMessage("Note enregistrée.");
      if (fileInput.current) fileInput.current.value = "";
    } catch (error) { setMessage(error instanceof Error ? error.message : "Enregistrement impossible."); }
    finally { setSaving(false); }
  }

  async function remove() {
    if (!note || saving || !window.confirm("Supprimer définitivement cette note personnelle ?")) return;
    setSaving(true); setMessage("");
    try {
      const response = await fetch(endpoint, { method: "DELETE", credentials: "same-origin", headers: { "X-CSRF-Token": csrfToken() } });
      const payload = await response.json() as Envelope<{ deleted: boolean }>;
      if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? "Suppression impossible.");
      setNote(null); setBody(""); setFile(null); setRemoveAttachment(false); setOpen(false);
    } catch (error) { setMessage(error instanceof Error ? error.message : "Suppression impossible."); }
    finally { setSaving(false); }
  }

  return <section aria-label="Notes personnelles" className="border-top-gray-200 mt-24 pt-20">
    <button aria-expanded={open} className="btn btn-outline-primary btn-sm" disabled={loading} onClick={() => setOpen((value) => !value)} type="button"><Icon name="note-2" size={18} /><span className="ml-6">{loading ? "Chargement…" : note ? "Modifier ma note" : "Ajouter une note"}</span>{note ? <span className="ml-6 size-8 rounded-circle bg-success" aria-label="Une note existe" /> : null}</button>
    {open ? <div className="bg-gray-100 rounded-16 p-20 mt-12">
      <label className="font-14 font-weight-500" htmlFor={`personal-note-${itemID}`}>Note personnelle</label>
      <textarea className="form-control mt-8" id={`personal-note-${itemID}`} maxLength={10000} onChange={(event) => setBody(event.target.value)} placeholder="Écrivez vos idées, rappels ou questions…" rows={5} value={body} />
      <div className="d-flex justify-content-between mt-4 font-12 text-gray-500"><span>Visible uniquement par vous</span><span>{body.length}/10 000</span></div>
      {note?.attachment_ready && note.attachment_download_path && !removeAttachment ? <div className="d-flex align-items-center justify-content-between bg-white rounded-12 p-12 mt-12"><a className="d-flex align-items-center text-primary" data-no-shell href={note.attachment_download_path}><Icon name="document-download" size={18} /><span className="ml-6">{note.attachment_name}</span></a><button aria-label="Retirer la pièce jointe" className="d-flex-center size-40 border-0 bg-transparent text-danger" onClick={() => setRemoveAttachment(true)} type="button"><Icon name="close-circle" size={18} /></button></div> : null}
      <label className="d-flex align-items-center justify-content-center border-gray-300 rounded-12 p-12 mt-12 cursor-pointer"><Icon name="document" size={19} /><span className="ml-6">{file ? file.name : removeAttachment ? "Choisir un nouveau fichier" : note?.attachment_ready ? "Remplacer la pièce jointe" : "Joindre un fichier"}</span><input className="d-none" onChange={(event) => { setFile(event.target.files?.[0] ?? null); setRemoveAttachment(false); }} ref={fileInput} type="file" /></label>
      {message ? <p aria-live="polite" className={`font-13 mt-12 mb-0 ${message === "Note enregistrée." ? "text-success" : "text-danger"}`}>{message}</p> : null}
      <div className="d-flex justify-content-between align-items-center mt-16">{note ? <button className="btn btn-outline-danger btn-sm" disabled={saving} onClick={remove} type="button"><Icon name="close-circle" size={17} /><span className="ml-4">Supprimer</span></button> : <span />}<button className="btn btn-primary btn-sm" disabled={saving} onClick={save} type="button"><Icon name="shield-tick" size={17} /><span className="ml-4">{saving ? "Enregistrement…" : "Enregistrer"}</span></button></div>
    </div> : null}
  </section>;
}

function csrfToken() { return decodeURIComponent(document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""); }
