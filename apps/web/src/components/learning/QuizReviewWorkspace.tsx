"use client";

import { FormEvent, useEffect, useRef, useState } from "react";
import { Icon } from "@/components/theme/Icon";
import type { QuizReviewDetail, QuizReviewItem, QuizReviewPage } from "@/lib/learning-session-api";
import styles from "./AssignmentReviewWorkspace.module.css";

interface Envelope<T> { success: boolean; data?: T; meta?: { pagination?: QuizReviewPage["pagination"] }; error?: { message?: string }; }
interface Draft { grade: string; feedback: string; }

export function QuizReviewWorkspace({ initial, initialSearch, initialStatus }: { initial: QuizReviewPage; initialSearch: string; initialStatus: string }) {
  const [page, setPage] = useState(initial);
  const [search, setSearch] = useState(initialSearch);
  const [status, setStatus] = useState(initialStatus);
  const [selected, setSelected] = useState<QuizReviewItem | null>(initial.items[0] ?? null);
  const [detail, setDetail] = useState<QuizReviewDetail | null>(null);
  const [drafts, setDrafts] = useState<Record<string, Draft>>({});
  const [loading, setLoading] = useState(Boolean(initial.items[0]));
  const [savingQuestion, setSavingQuestion] = useState("");
  const [error, setError] = useState("");
  const requestIDs = useRef<Record<string, string>>({});

  useEffect(() => {
    if (!selected) { queueMicrotask(() => { setDetail(null); setDrafts({}); setLoading(false); }); return; }
    const controller = new AbortController();
    void request<QuizReviewDetail>(detailURL(selected), { signal: controller.signal })
      .then((value) => { setDetail(value); setDrafts(makeDrafts(value)); requestIDs.current = {}; })
      .catch((value: unknown) => { if (!(value instanceof DOMException && value.name === "AbortError")) setError(errorMessage(value)); })
      .finally(() => { if (!controller.signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [selected]);

  async function filter(event?: FormEvent) {
    event?.preventDefault(); setLoading(true); setError("");
    try {
      const value = await loadPage(status, search, 1);
      setPage(value); setSelected(value.items[0] ?? null); setDetail(null);
      history.replaceState(null, "", `/panel/quizzes/reviews?${new URLSearchParams({ status, search, page: "1" })}`);
    } catch (value) { setError(errorMessage(value)); setLoading(false); }
  }

  async function move(target: number) {
    setLoading(true); setError("");
    try {
      const value = await loadPage(status, search, target);
      setPage(value); setSelected(value.items[0] ?? null); setDetail(null);
      history.replaceState(null, "", `/panel/quizzes/reviews?${new URLSearchParams({ status, search, page: String(target) })}`);
    } catch (value) { setError(errorMessage(value)); setLoading(false); }
  }

  async function submitGrade(event: FormEvent, questionID: string, maximum: number) {
    event.preventDefault();
    const draft = drafts[questionID];
    if (!selected || !detail || !draft || savingQuestion) return;
    const grade = Number(draft.grade);
    if (!Number.isFinite(grade) || grade < 0 || grade > maximum) { setError(`La note doit être comprise entre 0 et ${maximum}.`); return; }
    setSavingQuestion(questionID); setError("");
    if (!requestIDs.current[questionID]) requestIDs.current[questionID] = crypto.randomUUID();
    try {
      const value = await request<QuizReviewDetail>(`${detailURL(selected)}/questions/${questionID}/grade`, {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": requestIDs.current[questionID] },
        body: JSON.stringify({ grade, feedback: draft.feedback.trim() || undefined }),
      });
      setDetail(value); setDrafts(makeDrafts(value)); delete requestIDs.current[questionID];
      const update = (item: QuizReviewItem) => item.attempt_public_id === value.attempt_public_id ? { ...item, status: value.status, grade: value.grade, pending_answers: value.pending_answers, reviewed_at: value.reviewed_at } : item;
      setPage((current) => ({ ...current, items: current.items.map(update) }));
      setSelected((current) => current ? update(current) : current);
    } catch (value) { setError(errorMessage(value)); }
    finally { setSavingQuestion(""); }
  }

  function updateDraft(questionID: string, field: keyof Draft, value: string) {
    setDrafts((current) => ({ ...current, [questionID]: { grade: current[questionID]?.grade ?? "", feedback: current[questionID]?.feedback ?? "", [field]: value } }));
    delete requestIDs.current[questionID];
  }

  return <section className={styles.workspace}>
    <header className="bg-white rounded-16 p-20 mb-16"><div className="d-flex align-items-center"><span className="d-flex-center size-48 rounded-circle bg-primary-20 text-primary"><Icon name="message-question" size={24} /></span><div className="ml-12"><h1 className="font-22 font-weight-bold mb-2">Réponses descriptives</h1><p className="font-13 text-gray-500 mb-0">{page.pagination.total} tentative{page.pagination.total > 1 ? "s" : ""} dans cette vue</p></div></div>
      <form className={`${styles.filters} mt-16`} onSubmit={filter}><div className="position-relative"><Icon name="search-normal" size={19} /><input aria-label="Rechercher une réponse" className="form-control" maxLength={255} onChange={(event) => setSearch(event.target.value)} placeholder="Apprenant, cours ou quiz" value={search} /></div><select aria-label="Filtrer par statut" className="form-control" onChange={(event) => setStatus(event.target.value)} value={status}><option value="">Tous les statuts</option><option value="waiting">À corriger</option><option value="passed">Réussis</option><option value="failed">Non réussis</option></select><button className="btn btn-primary" disabled={loading} type="submit">Filtrer</button></form>
    </header>
    <div className={styles.columns}>
      <aside className={`${styles.list} bg-white rounded-16 p-12`} aria-label="Liste des réponses">{page.items.length ? page.items.map((item) => <button className={`${styles.listItem} ${selected?.attempt_public_id === item.attempt_public_id ? styles.active : ""}`} key={item.attempt_public_id} onClick={() => { setLoading(true); setError(""); setSelected(item); }} type="button"><span className="d-flex align-items-center justify-content-between"><strong className="font-13">{item.learner_name}</strong><small className={statusClass(item.status)}>{statusLabel(item.status)}</small></span><span className="font-12 text-gray-500 mt-5 d-block">{item.quiz_title}</span><span className="font-11 text-gray-500 mt-4 d-block">{item.course_title} · {item.pending_answers} à corriger</span></button>) : <div className="text-center p-20 font-13 text-gray-500">Aucune réponse ne correspond aux filtres.</div>}
        {page.pagination.last_page > 1 ? <div className="d-flex justify-content-between mt-12"><button className="btn btn-sm btn-outline-primary" disabled={loading || page.pagination.current_page <= 1} onClick={() => void move(page.pagination.current_page - 1)} type="button">Précédent</button><span className="font-12 text-gray-500 align-self-center">{page.pagination.current_page}/{page.pagination.last_page}</span><button className="btn btn-sm btn-outline-primary" disabled={loading || page.pagination.current_page >= page.pagination.last_page} onClick={() => void move(page.pagination.current_page + 1)} type="button">Suivant</button></div> : null}
      </aside>
      <main className={`${styles.detail} bg-white rounded-16 p-20`}>{loading ? <div className="text-center py-40 text-gray-500">Chargement de la réponse…</div> : detail && selected ? <><div className="d-flex align-items-start justify-content-between gap-12"><div><span className="font-12 text-gray-500">{detail.course_title}</span><h2 className="font-20 font-weight-bold mt-2">{detail.quiz_title}</h2><p className="font-13 text-gray-500 mt-4 mb-0">Réponse de {detail.learner_name} · {detail.grade ?? 0}/{detail.total_mark} points · seuil {detail.pass_mark}</p></div><span className={statusClass(detail.status)}>{statusLabel(detail.status)}</span></div>
        <div className="mt-20">{detail.questions.map((question, index) => <article className={`${styles.answerCard} rounded-16 p-16 mb-14`} key={question.question_public_id}><div className="d-flex align-items-start justify-content-between gap-10"><h3 className="font-15 font-weight-bold mb-0">{index + 1}. {question.title}</h3><span className="font-12 text-gray-500">/{question.maximum_grade}</span></div><div className={`${styles.writtenAnswer} bg-gray-100 rounded-12 p-14 mt-12 font-14`}>{question.written_answer}</div><form className={`${styles.gradeForm} mt-14 pt-14`} onSubmit={(event) => void submitGrade(event, question.question_public_id, question.maximum_grade)}><div className={styles.gradeFields}><label className="font-12 font-weight-bold">Note sur {question.maximum_grade}<input className="form-control mt-6" max={question.maximum_grade} min={0} onChange={(event) => updateDraft(question.question_public_id, "grade", event.target.value)} required step="0.01" type="number" value={drafts[question.question_public_id]?.grade ?? ""} /></label><label className="font-12 font-weight-bold">Commentaire<textarea className="form-control mt-6" maxLength={20000} onChange={(event) => updateDraft(question.question_public_id, "feedback", event.target.value)} placeholder="Retour pédagogique facultatif" rows={3} value={drafts[question.question_public_id]?.feedback ?? ""} /></label></div><div className="d-flex align-items-center justify-content-between mt-10"><span className="font-11 text-gray-500">{question.reviewed_at ? `Corrigée le ${formatDate(question.reviewed_at)}` : "En attente de votre correction"}</span><button className="btn btn-primary btn-sm" disabled={savingQuestion === question.question_public_id} type="submit"><Icon name="shield-tick" size={17} /><span className="ml-5">{savingQuestion === question.question_public_id ? "Enregistrement…" : "Valider la note"}</span></button></div></form></article>)}</div></> : <div className="text-center py-40 text-gray-500">Sélectionnez une tentative.</div>}{error ? <div className="alert alert-danger mt-16" role="alert">{error}</div> : null}</main>
    </div>
  </section>;
}

function makeDrafts(detail: QuizReviewDetail) { return Object.fromEntries(detail.questions.map((question) => [question.question_public_id, { grade: question.awarded_grade === undefined ? "" : String(question.awarded_grade), feedback: question.feedback ?? "" }])); }
async function loadPage(status: string, search: string, page: number) { const query = new URLSearchParams({ status, search, page: String(page) }); const response = await fetch(`/api/v3/instructor/quizzes/reviews?${query}`, { cache: "no-store", credentials: "same-origin" }); const payload = await response.json() as Envelope<QuizReviewItem[]>; if (!response.ok || !payload.success || !payload.data || !payload.meta?.pagination) throw new Error(payload.error?.message ?? "Chargement impossible."); return { items: payload.data, pagination: payload.meta.pagination }; }
function detailURL(item: QuizReviewItem) { return `/api/v3/instructor/quizzes/${item.quiz_public_id}/attempts/${item.attempt_public_id}`; }
function statusLabel(status: QuizReviewItem["status"]) { return ({ waiting: "À corriger", passed: "Réussi", failed: "Non réussi" })[status]; }
function statusClass(status: QuizReviewItem["status"]) { return `px-8 py-5 rounded-8 font-10 ${status === "passed" ? "bg-primary-20 text-primary" : status === "waiting" ? "bg-warning-20 text-warning" : "bg-gray-100 text-gray-500"}`; }
function formatDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short" }).format(new Date(value)); }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function errorMessage(value: unknown) { return value instanceof Error ? value.message : "Une erreur inattendue est survenue."; }
async function request<T>(url: string, init?: RequestInit): Promise<T> { const response = await fetch(url, { ...init, cache: "no-store", credentials: "same-origin" }); const payload = await response.json() as Envelope<T>; if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Action impossible."); return payload.data; }
