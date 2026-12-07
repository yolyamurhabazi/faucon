"use client";

import { ChangeEvent, FormEvent, useCallback, useEffect, useRef, useState } from "react";
import { Icon } from "@/components/theme/Icon";
import type { AssignmentOverview } from "@/lib/learning-session-api";
import styles from "./AssignmentPanel.module.css";

interface Envelope<T> { success: boolean; data?: T; error?: { code?: string; message?: string }; }
interface AssignmentPanelProps {
  assignmentID: string;
  courseSlug: string;
  onProgress: (value: { completed: boolean; progress_percent: number; completed_items: number; total_items: number }) => void;
}

export function AssignmentPanel({ assignmentID, courseSlug, onProgress }: AssignmentPanelProps) {
  const [assignment, setAssignment] = useState<AssignmentOverview | null>(null);
  const [message, setMessage] = useState("");
  const [attachment, setAttachment] = useState<File | null>(null);
  const [attachmentTitle, setAttachmentTitle] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const requestID = useRef("");
  const fileInput = useRef<HTMLInputElement>(null);

  const load = useCallback((signal?: AbortSignal) => request<AssignmentOverview>(assignmentURL(courseSlug, assignmentID), { signal }), [assignmentID, courseSlug]);
  const mount = useCallback((value: AssignmentOverview) => {
    setAssignment(value);
    if (value.progress) onProgress(value.progress);
  }, [onProgress]);

  useEffect(() => {
    const controller = new AbortController();
    void load(controller.signal)
      .then(mount)
      .catch((value: unknown) => { if (!(value instanceof DOMException && value.name === "AbortError")) setError(errorMessage(value)); })
      .finally(() => { if (!controller.signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [load, mount]);

  useEffect(() => {
    if (assignment?.status !== "pending") return;
    const timer = window.setInterval(() => {
      if (document.visibilityState === "visible") void load().then(mount).catch(() => undefined);
    }, 15_000);
    return () => window.clearInterval(timer);
  }, [assignment?.status, load, mount]);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const body = message.trim();
    if ((!body && !attachment) || saving || !assignment?.can_submit) return;
    setSaving(true); setError("");
    if (!requestID.current) requestID.current = crypto.randomUUID();
    try {
      const form = new FormData();
      form.set("message", body);
      if (attachment) {
        form.set("attachment", attachment, attachment.name);
        form.set("file_title", attachmentTitle.trim() || attachment.name);
      }
      const value = await request<AssignmentOverview>(`${assignmentURL(courseSlug, assignmentID)}/submissions`, {
        method: "POST",
        headers: { "X-CSRF-Token": csrfToken(), "Idempotency-Key": requestID.current },
        body: form,
      });
      setAssignment(value); setMessage(""); setAttachment(null); setAttachmentTitle(""); requestID.current = "";
      if (fileInput.current) fileInput.current.value = "";
      if (value.progress) onProgress(value.progress);
    } catch (value) { setError(errorMessage(value)); }
    finally { setSaving(false); }
  }

  function selectAttachment(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0] ?? null;
    requestID.current = "";
    if (file && file.size > 25 * 1024 * 1024) {
      setAttachment(null);
      setAttachmentTitle("");
      event.target.value = "";
      setError("Le fichier dépasse la limite de 25 Mo.");
      return;
    }
    setAttachment(file);
    setAttachmentTitle(file?.name ?? "");
    setError("");
  }

  if (loading) return <div className={`${styles.panel} bg-gray-100 rounded-16 p-24 text-center`} aria-live="polite">Chargement du devoir…</div>;
  if (!assignment) return <div className="alert alert-danger mt-16" role="alert">{error || "Ce devoir est indisponible."}</div>;

  return <section className={styles.panel} aria-label={`Devoir ${assignment.title}`}>
    <div className={`${styles.summary} rounded-16 p-20`}>
      {assignment.description ? <p className="font-14 text-gray-500 mb-16">{assignment.description}</p> : null}
      <div className={styles.facts}>
        <Fact label="Statut" value={statusLabel(assignment.status)} />
        <Fact label="Tentatives" value={assignment.attempt_limit && assignment.attempt_limit > 0 ? `${assignment.attempts_used}/${assignment.attempt_limit}` : `${assignment.attempts_used} · illimitées`} />
        <Fact label="Note minimale" value={`${assignment.pass_grade}/${assignment.maximum_grade}`} />
        <Fact label="Échéance" value={assignment.deadline_at ? formatDate(assignment.deadline_at) : "Sans échéance"} />
      </div>
      {assignment.grade !== undefined ? <div className={`${styles.result} mt-16 rounded-12 p-14 d-flex align-items-center`}><Icon name={assignment.status === "passed" ? "shield-tick" : "refresh-2"} size={22} /><div className="ml-10"><strong>{assignment.status === "passed" ? "Devoir validé" : "Révision demandée"}</strong><div className="font-12 text-gray-500">Note : {assignment.grade}/{assignment.maximum_grade}</div></div></div> : null}
      {assignment.resources.length ? <div className={`${styles.resources} mt-16`}><h2 className="font-14 font-weight-bold mb-8">Documents fournis</h2>{assignment.resources.map((resource) => resource.ready && resource.download_path ? <a className={`${styles.fileLink} d-flex align-items-center rounded-12 p-12 mb-8`} href={resource.download_path} key={resource.public_id}><span className="d-flex-center size-40 rounded-circle bg-primary-20 text-primary"><Icon name="document-download" size={19} /></span><span className="ml-10 min-width-0"><strong className="font-13 d-block text-dark text-ellipsis">{resource.title}</strong><small className="font-11 text-gray-500">{resource.original_name}{resource.size_bytes ? ` · ${formatBytes(resource.size_bytes)}` : ""}</small></span></a> : <div className="font-12 text-gray-500 p-10" key={resource.public_id}>{resource.title} · indisponible</div>)}</div> : null}
    </div>

    <div className={`${styles.thread} mt-20`} aria-live="polite">
      <div className="d-flex align-items-center justify-content-between mb-12"><h2 className="font-16 font-weight-bold">Échanges</h2><button aria-label="Actualiser les échanges" className="d-flex-center size-40 rounded-circle border-0 bg-gray-100" disabled={loading} onClick={() => void load().then(mount).catch((value: unknown) => setError(errorMessage(value)))} type="button"><Icon name="refresh-2" size={19} /></button></div>
      {assignment.messages.length ? assignment.messages.map((item) => <article className={`${styles.message} ${item.sender_role === "learner" ? styles.learner : styles.instructor} rounded-16 p-14 mb-10`} key={item.public_id}>
        <div className="d-flex align-items-center justify-content-between gap-8"><strong className="font-13">{item.sender_name}</strong><time className="font-11 text-gray-500" dateTime={item.created_at}>{formatDate(item.created_at, true)}</time></div>
        {item.message ? <p className="font-14 mt-8 mb-0">{item.message}</p> : null}
        {item.attachment_name ? item.attachment_ready && item.attachment_download_path ? <a className={`${styles.fileLink} d-flex align-items-center mt-10 rounded-12 p-10 font-12`} href={item.attachment_download_path}><Icon name="document-download" size={18} /><span className="ml-6 text-ellipsis">{item.attachment_name}{item.attachment_size_bytes ? ` · ${formatBytes(item.attachment_size_bytes)}` : ""}</span></a> : <div className="d-flex align-items-center mt-10 font-12 text-gray-500"><Icon name="document-download" size={18} /><span className="ml-6">{item.attachment_name} · analyse en cours ou indisponible</span></div> : null}
      </article>) : <div className="bg-gray-100 rounded-16 p-20 text-center font-13 text-gray-500">Aucune soumission pour le moment.</div>}
    </div>

    {assignment.can_submit ? <form className={`${styles.composer} mt-16`} onSubmit={submit}>
      <label className="font-13 font-weight-bold" htmlFor={`assignment-${assignmentID}`}>Votre travail ou message</label>
      <textarea className="form-control mt-8" disabled={saving} id={`assignment-${assignmentID}`} maxLength={20000} onChange={(event) => { setMessage(event.target.value); requestID.current = ""; }} placeholder="Décrivez votre travail et les éléments remis…" rows={5} value={message} />
      <div className={`${styles.upload} mt-12 rounded-12 p-12`}><label className="font-12 font-weight-bold" htmlFor={`assignment-file-${assignmentID}`}><Icon name="document-download" size={18} /><span className="ml-6">Joindre un fichier privé</span></label><input accept=".pdf,.txt,.csv,.doc,.docx,.xls,.xlsx,.ppt,.pptx,.zip,.png,.jpg,.jpeg,.webp" className="form-control mt-8" disabled={saving} id={`assignment-file-${assignmentID}`} onChange={selectAttachment} ref={fileInput} type="file" /><small className="d-block mt-6 text-gray-500">PDF, documents Office, ZIP ou image · 25 Mo maximum.</small>{attachment ? <input aria-label="Titre du fichier" className="form-control mt-8" maxLength={255} onChange={(event) => { setAttachmentTitle(event.target.value); requestID.current = ""; }} placeholder="Titre du fichier" value={attachmentTitle} /> : null}</div>
      <div className="d-flex align-items-center justify-content-between gap-8 mt-12"><span className="font-11 text-gray-500">{message.length}/20 000</span><button className="btn btn-primary" disabled={saving || (!message.trim() && !attachment)} type="submit"><Icon name="send-2" size={19} /><span className="ml-6">{saving ? "Envoi…" : "Envoyer le devoir"}</span></button></div>
    </form> : <div className="bg-gray-100 rounded-12 p-14 mt-16 font-13 text-gray-500">{assignment.status === "passed" ? "Ce devoir est validé." : assignment.deadline_expired ? "L’échéance de ce devoir est dépassée." : "Le nombre maximal de tentatives est atteint."}</div>}
    {error ? <div className="alert alert-danger mt-16" role="alert">{error}</div> : null}
  </section>;
}

function Fact({ label, value }: { label: string; value: string }) { return <div className={styles.fact}><span className="font-11 text-gray-500 text-uppercase">{label}</span><strong className="font-14 mt-4 text-dark">{value}</strong></div>; }
function assignmentURL(courseSlug: string, assignmentID: string) { return `/api/v3/learning/course/${encodeURIComponent(courseSlug)}/assignments/${assignmentID}`; }
function statusLabel(status: AssignmentOverview["status"]) { return ({ not_submitted: "Non soumis", pending: "En correction", passed: "Validé", not_passed: "À réviser" })[status]; }
function formatDate(value: string, withTime = false) { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", ...(withTime ? { timeStyle: "short" as const } : {}) }).format(new Date(value)); }
function formatBytes(value: number) { if (value < 1024) return `${value} o`; if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} Ko`; return `${(value / (1024 * 1024)).toFixed(1)} Mo`; }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function errorMessage(value: unknown) { return value instanceof Error ? value.message : "Une erreur inattendue est survenue."; }
async function request<T>(url: string, init?: RequestInit): Promise<T> { const response = await fetch(url, { ...init, cache: "no-store", credentials: "same-origin" }); const payload = await response.json() as Envelope<T>; if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Action impossible."); return payload.data; }
