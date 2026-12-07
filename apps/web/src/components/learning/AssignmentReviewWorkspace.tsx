"use client";

import { FormEvent, useEffect, useRef, useState } from "react";
import { Icon } from "@/components/theme/Icon";
import type { AssignmentOverview, AssignmentReviewItem, AssignmentReviewPage } from "@/lib/learning-session-api";
import styles from "./AssignmentReviewWorkspace.module.css";

interface Envelope<T> { success: boolean; data?: T; meta?: { pagination?: AssignmentReviewPage["pagination"] }; error?: { message?: string }; }

export function AssignmentReviewWorkspace({ initial, initialSearch, initialStatus }: { initial: AssignmentReviewPage; initialSearch: string; initialStatus: string }) {
  const [page, setPage] = useState(initial);
  const [search, setSearch] = useState(initialSearch);
  const [status, setStatus] = useState(initialStatus);
  const [selected, setSelected] = useState<AssignmentReviewItem | null>(initial.items[0] ?? null);
  const [detail, setDetail] = useState<AssignmentOverview | null>(null);
  const [grade, setGrade] = useState("");
  const [feedback, setFeedback] = useState("");
  const [loading, setLoading] = useState(Boolean(initial.items[0]));
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const gradeRequestID = useRef("");

  useEffect(() => {
    if (!selected) { queueMicrotask(() => { setDetail(null); setLoading(false); }); return; }
    const controller = new AbortController();
    void request<AssignmentOverview>(detailURL(selected), { signal: controller.signal })
      .then((value) => { setDetail(value); setGrade(value.grade === undefined ? "" : String(value.grade)); setFeedback(""); gradeRequestID.current = ""; })
      .catch((value: unknown) => { if (!(value instanceof DOMException && value.name === "AbortError")) setError(errorMessage(value)); })
      .finally(() => { if (!controller.signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [selected]);

  async function filter(event?: FormEvent) {
    event?.preventDefault(); setLoading(true); setError("");
    try {
      const value = await loadPage(status, search, 1);
      setPage(value); setSelected(value.items[0] ?? null); setDetail(null);
      history.replaceState(null, "", `/panel/assignments/reviews?${new URLSearchParams({ status, search, page: "1" })}`);
    } catch (value) { setError(errorMessage(value)); setLoading(false); }
  }

  async function move(target: number) {
    setLoading(true); setError("");
    try { const value = await loadPage(status, search, target); setPage(value); setSelected(value.items[0] ?? null); setDetail(null); history.replaceState(null, "", `/panel/assignments/reviews?${new URLSearchParams({ status, search, page: String(target) })}`); }
    catch (value) { setError(errorMessage(value)); setLoading(false); }
  }

  async function submitGrade(event: FormEvent) {
    event.preventDefault();
    if (!selected || !detail || saving || grade.trim() === "") return;
    const numericGrade = Number(grade);
    if (!Number.isFinite(numericGrade) || numericGrade < 0 || numericGrade > detail.maximum_grade) { setError(`La note doit être comprise entre 0 et ${detail.maximum_grade}.`); return; }
    setSaving(true); setError("");
    if (!gradeRequestID.current) gradeRequestID.current = crypto.randomUUID();
    try {
      const value = await request<AssignmentOverview>(`${detailURL(selected)}/grade`, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": gradeRequestID.current }, body: JSON.stringify({ grade: numericGrade, feedback: feedback.trim() || undefined }) });
      setDetail(value); gradeRequestID.current = "";
      setPage((current) => ({ ...current, items: current.items.map((item) => item.attempt_public_id === selected.attempt_public_id ? { ...item, status: value.status, grade: value.grade, updated_at: value.updated_at ?? item.updated_at } : item) }));
      setSelected((current) => current ? { ...current, status: value.status, grade: value.grade, updated_at: value.updated_at ?? current.updated_at } : current);
      setFeedback("");
    } catch (value) { setError(errorMessage(value)); }
    finally { setSaving(false); }
  }

  return <section className={styles.workspace}>
    <header className="bg-white rounded-16 p-20 mb-16"><div className="d-flex align-items-center"><span className="d-flex-center size-48 rounded-circle bg-primary-20 text-primary"><Icon name="document" size={24} /></span><div className="ml-12"><h1 className="font-22 font-weight-bold mb-2">Copies à corriger</h1><p className="font-13 text-gray-500 mb-0">{page.pagination.total} copie{page.pagination.total > 1 ? "s" : ""} dans cette vue</p></div></div>
      <form className={`${styles.filters} mt-16`} onSubmit={filter}><div className="position-relative"><Icon name="search-normal" size={19} /><input aria-label="Rechercher une copie" className="form-control" maxLength={255} onChange={(event) => setSearch(event.target.value)} placeholder="Apprenant, cours ou devoir" value={search} /></div><select aria-label="Filtrer par statut" className="form-control" onChange={(event) => setStatus(event.target.value)} value={status}><option value="">Tous les statuts</option><option value="pending">À corriger</option><option value="not_passed">À réviser</option><option value="passed">Validés</option><option value="not_submitted">Non soumis</option></select><button className="btn btn-primary" disabled={loading} type="submit">Filtrer</button></form>
    </header>
    <div className={styles.columns}>
      <aside className={`${styles.list} bg-white rounded-16 p-12`} aria-label="Liste des copies">{page.items.length ? page.items.map((item) => <button className={`${styles.listItem} ${selected?.attempt_public_id === item.attempt_public_id ? styles.active : ""}`} key={item.attempt_public_id} onClick={() => { setLoading(true); setError(""); setSelected(item); }} type="button"><span className="d-flex align-items-center justify-content-between"><strong className="font-13">{item.learner_name}</strong><small className={statusClass(item.status)}>{statusLabel(item.status)}</small></span><span className="font-12 text-gray-500 mt-5 d-block">{item.assignment_title}</span><span className="font-11 text-gray-500 mt-4 d-block">{item.course_title} · {item.attempts_used} envoi{item.attempts_used > 1 ? "s" : ""}</span></button>) : <div className="text-center p-20 font-13 text-gray-500">Aucune copie ne correspond aux filtres.</div>}
        {page.pagination.last_page > 1 ? <div className="d-flex justify-content-between mt-12"><button className="btn btn-sm btn-outline-primary" disabled={loading || page.pagination.current_page <= 1} onClick={() => void move(page.pagination.current_page - 1)} type="button">Précédent</button><span className="font-12 text-gray-500 align-self-center">{page.pagination.current_page}/{page.pagination.last_page}</span><button className="btn btn-sm btn-outline-primary" disabled={loading || page.pagination.current_page >= page.pagination.last_page} onClick={() => void move(page.pagination.current_page + 1)} type="button">Suivant</button></div> : null}
      </aside>
      <main className={`${styles.detail} bg-white rounded-16 p-20`}>{loading ? <div className="text-center py-40 text-gray-500">Chargement de la copie…</div> : detail && selected ? <><div className="d-flex align-items-start justify-content-between gap-12"><div><span className="font-12 text-gray-500">{selected.course_title}</span><h2 className="font-20 font-weight-bold mt-2">{detail.title}</h2><p className="font-13 text-gray-500 mt-4 mb-0">Copie de {selected.learner_name} · {detail.attempts_used} tentative{detail.attempts_used > 1 ? "s" : ""}</p></div><span className={statusClass(detail.status)}>{statusLabel(detail.status)}</span></div>
        {detail.resources.length ? <div className="mt-16"><h3 className="font-13 font-weight-bold mb-8">Documents du devoir</h3>{detail.resources.map((resource) => resource.ready && resource.download_path ? <a className="d-flex align-items-center bg-gray-100 rounded-10 p-10 mb-6 font-12 text-dark" href={resource.download_path} key={resource.public_id}><Icon name="document-download" size={17} /><span className="ml-6">{resource.title}</span></a> : null)}</div> : null}
        <div className={`${styles.messages} mt-20`}>{detail.messages.map((item) => <article className={`${styles.message} ${item.sender_role === "instructor" ? styles.instructor : ""} rounded-12 p-14 mb-10`} key={item.public_id}><div className="d-flex justify-content-between gap-8"><strong className="font-12">{item.sender_name}</strong><time className="font-11 text-gray-500">{formatDate(item.created_at)}</time></div>{item.message ? <p className="font-14 mt-8 mb-0">{item.message}</p> : null}{item.attachment_name ? item.attachment_ready && item.attachment_download_path ? <a className="d-flex align-items-center bg-gray-100 rounded-10 p-10 mt-8 font-12 text-dark" href={item.attachment_download_path}><Icon name="document-download" size={17} /><span className="ml-4">{item.attachment_name}{item.attachment_size_bytes ? ` · ${formatBytes(item.attachment_size_bytes)}` : ""}</span></a> : <div className="font-12 text-gray-500 mt-8"><Icon name="document-download" size={17} /> <span className="ml-4">{item.attachment_name} · indisponible</span></div> : null}</article>)}</div>
        <form className={`${styles.gradeForm} mt-20 pt-16`} onSubmit={submitGrade}><h3 className="font-15 font-weight-bold mb-12">Attribuer une note</h3><div className={styles.gradeFields}><label className="font-12 font-weight-bold">Note sur {detail.maximum_grade}<input className="form-control mt-6" max={detail.maximum_grade} min={0} onChange={(event) => { setGrade(event.target.value); gradeRequestID.current = ""; }} required step="0.01" type="number" value={grade} /></label><label className="font-12 font-weight-bold">Commentaire<textarea className="form-control mt-6" maxLength={20000} onChange={(event) => { setFeedback(event.target.value); gradeRequestID.current = ""; }} placeholder="Retour pédagogique facultatif" rows={4} value={feedback} /></label></div><div className="d-flex justify-content-end mt-12"><button className="btn btn-primary" disabled={saving} type="submit"><Icon name="shield-tick" size={19} /><span className="ml-6">{saving ? "Enregistrement…" : "Enregistrer la note"}</span></button></div></form></> : <div className="text-center py-40 text-gray-500">Sélectionnez une copie.</div>}{error ? <div className="alert alert-danger mt-16" role="alert">{error}</div> : null}</main>
    </div>
  </section>;
}

async function loadPage(status: string, search: string, page: number) { const query = new URLSearchParams({ status, search, page: String(page) }); const response = await fetch(`/api/v3/instructor/assignments/reviews?${query}`, { cache: "no-store", credentials: "same-origin" }); const payload = await response.json() as Envelope<AssignmentReviewItem[]>; if (!response.ok || !payload.success || !payload.data || !payload.meta?.pagination) throw new Error(payload.error?.message ?? "Chargement impossible."); return { items: payload.data, pagination: payload.meta.pagination }; }
function detailURL(item: AssignmentReviewItem) { return `/api/v3/instructor/assignments/${item.assignment_public_id}/attempts/${item.attempt_public_id}`; }
function statusLabel(status: AssignmentOverview["status"]) { return ({ not_submitted: "Non soumis", pending: "À corriger", passed: "Validé", not_passed: "À réviser" })[status]; }
function statusClass(status: AssignmentOverview["status"]) { return `px-8 py-5 rounded-8 font-10 ${status === "passed" ? "bg-primary-20 text-primary" : status === "pending" ? "bg-warning-20 text-warning" : "bg-gray-100 text-gray-500"}`; }
function formatDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short" }).format(new Date(value)); }
function formatBytes(value: number) { if (value < 1024) return `${value} o`; if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} Ko`; return `${(value / (1024 * 1024)).toFixed(1)} Mo`; }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function errorMessage(value: unknown) { return value instanceof Error ? value.message : "Une erreur inattendue est survenue."; }
async function request<T>(url: string, init?: RequestInit): Promise<T> { const response = await fetch(url, { ...init, cache: "no-store", credentials: "same-origin" }); const payload = await response.json() as Envelope<T>; if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Action impossible."); return payload.data; }
