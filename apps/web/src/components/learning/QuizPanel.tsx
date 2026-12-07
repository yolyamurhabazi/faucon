"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { Icon } from "@/components/theme/Icon";
import type { QuizAttempt, QuizOverview } from "@/lib/learning-session-api";
import styles from "./QuizPanel.module.css";

interface Envelope<T> { success: boolean; data?: T; error?: { code?: string; message?: string }; }
interface AnswerState { answerID?: string; text?: string; }
interface QuizPanelProps {
  courseSlug: string;
  quizID: string;
  onProgress: (value: { completed: boolean; progress_percent: number; completed_items: number; total_items: number }) => void;
}

export function QuizPanel({ courseSlug, quizID, onProgress }: QuizPanelProps) {
  const [overview, setOverview] = useState<QuizOverview | null>(null);
  const [attempt, setAttempt] = useState<QuizAttempt | null>(null);
  const [answers, setAnswers] = useState<Record<string, AnswerState>>({});
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [seconds, setSeconds] = useState<number | null>(null);

  const mountAttempt = useCallback((value: QuizAttempt) => {
    setAttempt(value); setOverview(value.quiz);
    setSeconds(value.attempt.status === "in_progress" && value.seconds_remaining !== undefined ? value.seconds_remaining : null);
    const restored: Record<string, AnswerState> = {};
    for (const question of value.questions) restored[question.public_id] = { answerID: question.result?.selected_answer_id, text: question.result?.written_answer };
    setAnswers(restored);
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    void request<QuizOverview>(quizURL(courseSlug, quizID), { signal: controller.signal })
      .then(setOverview)
      .catch((value: unknown) => { if (!(value instanceof DOMException && value.name === "AbortError")) setError(errorMessage(value)); })
      .finally(() => { if (!controller.signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [courseSlug, quizID]);

  useEffect(() => {
    if (attempt?.attempt.status !== "in_progress" || attempt.seconds_remaining === undefined) return;
    const timer = window.setInterval(() => setSeconds((value) => {
      if (value === null) return null;
      if (value <= 1) { window.clearInterval(timer); return 0; }
      return value - 1;
    }), 1000);
    return () => window.clearInterval(timer);
  }, [attempt?.attempt.public_id, attempt?.attempt.status, attempt?.seconds_remaining]);

  useEffect(() => {
    if (seconds !== 0 || !attempt || attempt.attempt.status !== "in_progress") return;
    const controller = new AbortController();
    void request<QuizAttempt>(`${quizURL(courseSlug, quizID)}/attempts/${attempt.attempt.public_id}`, { signal: controller.signal })
      .then((value) => {
        setAttempt(value); setOverview(value.quiz); setSeconds(null);
        const restored: Record<string, AnswerState> = {};
        for (const question of value.questions) restored[question.public_id] = { answerID: question.result?.selected_answer_id, text: question.result?.written_answer };
        setAnswers(restored);
      })
      .catch((value: unknown) => { if (!(value instanceof DOMException && value.name === "AbortError")) setError(errorMessage(value)); });
    return () => controller.abort();
  }, [attempt, courseSlug, quizID, seconds]);

  const waitingAttemptID = attempt?.attempt.status === "waiting" ? attempt.attempt.public_id : "";
  useEffect(() => {
    if (!waitingAttemptID) return;
    let stopped = false;
    const refresh = async () => {
      if (document.visibilityState !== "visible") return;
      try {
        const value = await request<QuizAttempt>(`${quizURL(courseSlug, quizID)}/attempts/${waitingAttemptID}`);
        if (stopped) return;
        mountAttempt(value);
        if (value.progress) onProgress(value.progress);
      } catch (value) {
        if (!stopped) setError(errorMessage(value));
      }
    };
    const timer = window.setInterval(() => void refresh(), 15_000);
    const onVisible = () => { if (document.visibilityState === "visible") void refresh(); };
    document.addEventListener("visibilitychange", onVisible);
    return () => { stopped = true; window.clearInterval(timer); document.removeEventListener("visibilitychange", onVisible); };
  }, [courseSlug, mountAttempt, onProgress, quizID, waitingAttemptID]);

  const answeredCount = useMemo(() => Object.values(answers).filter((value) => value.answerID || value.text?.trim()).length, [answers]);

  async function startOrResume() {
    if (saving) return;
    setSaving(true); setError("");
    try {
      const value = overview?.active_attempt_id
        ? await request<QuizAttempt>(`${quizURL(courseSlug, quizID)}/attempts/${overview.active_attempt_id}`)
        : await request<QuizAttempt>(`${quizURL(courseSlug, quizID)}/attempts`, { method: "POST", headers: mutationHeaders() });
      mountAttempt(value);
    } catch (value) { setError(errorMessage(value)); }
    finally { setSaving(false); }
  }

  async function submit() {
    if (!attempt || saving || attempt.attempt.status !== "in_progress" || seconds === 0) return;
    setSaving(true); setError("");
    try {
      const payload = { answers: Object.entries(answers).filter(([, value]) => value.answerID || value.text?.trim()).map(([questionID, value]) => ({ question_public_id: questionID, answer_public_id: value.answerID || undefined, written_answer: value.text?.trim() || undefined })) };
      const value = await request<QuizAttempt>(`${quizURL(courseSlug, quizID)}/attempts/${attempt.attempt.public_id}/submit`, { method: "POST", headers: mutationHeaders(), body: JSON.stringify(payload) });
      mountAttempt(value);
      if (value.progress) onProgress(value.progress);
    } catch (value) { setError(errorMessage(value)); }
    finally { setSaving(false); }
  }

  if (loading) return <div className={`${styles.panel} bg-gray-100 rounded-16 p-24 text-center`} aria-live="polite">Chargement du quiz…</div>;
  if (!overview) return <QuizError message={error || "Ce quiz est indisponible."} />;

  return <section className={styles.panel} aria-label={`Quiz ${overview.title}`}>
    {!attempt ? <div className={`${styles.summary} rounded-16 p-24`}>
      {overview.description ? <p className="font-14 text-gray-500 mb-20">{overview.description}</p> : null}
      <div className={styles.facts}>
        <Fact label="Questions" value={String(overview.question_count)} />
        <Fact label="Durée" value={overview.time_limit_minutes ? `${overview.time_limit_minutes} min` : "Sans limite"} />
        <Fact label="Tentatives" value={overview.attempt_limit ? `${overview.attempts_used}/${overview.attempt_limit}` : `${overview.attempts_used} · illimitées`} />
      </div>
      {overview.latest_attempt ? <StatusNotice attempt={overview.latest_attempt} /> : null}
      {error ? <QuizError message={error} /> : null}
      <div className="d-flex justify-content-end mt-24">
        <button className="btn btn-primary" disabled={saving || !overview.can_start} onClick={startOrResume} type="button"><Icon name={overview.active_attempt_id ? "refresh-2" : "message-question"} size={19} /><span className="ml-6">{saving ? "Ouverture…" : overview.active_attempt_id ? "Reprendre le quiz" : overview.passed ? "Quiz réussi" : overview.access_expired ? "Accès expiré" : "Commencer le quiz"}</span></button>
      </div>
    </div> : <>
      <div className="d-flex align-items-center justify-content-between flex-wrap gap-8 mb-16">
        <div><strong className="font-16">Tentative {attempt.attempt.attempt_number}</strong><div className="font-12 text-gray-500">{answeredCount} réponse{answeredCount > 1 ? "s" : ""} renseignée{answeredCount > 1 ? "s" : ""}</div></div>
        {seconds !== null ? <div className={`${styles.timer} d-flex align-items-center bg-gray-100 rounded-12 px-12 py-8 font-14`}><Icon name="clock-1" size={19} /><strong className="ml-6">{formatSeconds(seconds)}</strong></div> : null}
      </div>
      {attempt.questions.map((question, index) => <article className={`${styles.question} rounded-16 p-20 mb-16`} key={question.public_id}>
        <div className="d-flex align-items-start"><span className={`${styles.questionNumber} d-flex-center rounded-circle bg-primary-20 text-primary font-weight-bold`}>{index + 1}</span><div className="ml-12 flex-grow-1"><h2 className="font-16 font-weight-bold mb-4">{question.title}</h2><span className="font-12 text-gray-500">{question.grade} point{question.grade > 1 ? "s" : ""}</span></div></div>
        {/* The legacy LMS accepts local and provider-hosted question media with unknown dimensions. */}
        {/* eslint-disable-next-line @next/next/no-img-element */}
        {question.image ? <img alt="" className="img-fluid rounded-12 mt-16" loading="lazy" src={safeMediaURL(question.image)} /> : null}
        {question.type === "descriptive" ? <textarea aria-label={`Réponse à la question ${index + 1}`} className={`${styles.textarea} form-control mt-16`} disabled={attempt.attempt.status !== "in_progress"} maxLength={20000} onChange={(event) => setAnswers((current) => ({ ...current, [question.public_id]: { text: event.target.value } }))} placeholder="Rédigez votre réponse…" value={answers[question.public_id]?.text ?? ""} /> : <div className="mt-12">{question.answers.map((choice) => {
          const selected = answers[question.public_id]?.answerID === choice.public_id;
          const feedbackClass = attempt.attempt.status === "in_progress" ? selected ? styles.answerSelected : "" : selected ? question.result?.correct ? styles.feedbackCorrect : styles.feedbackWrong : "";
          return <label className={`${styles.answer} ${feedbackClass}`} key={choice.public_id}><input checked={selected} disabled={attempt.attempt.status !== "in_progress"} name={`question-${question.public_id}`} onChange={() => setAnswers((current) => ({ ...current, [question.public_id]: { answerID: choice.public_id } }))} type="radio" /><span className="font-14">{choice.title}</span></label>;
        })}</div>}
        {attempt.attempt.status !== "in_progress" && question.result ? <div className={`mt-12 font-13 ${question.result.correct ? "text-success" : question.type === "descriptive" && attempt.attempt.status === "waiting" ? "text-warning" : "text-danger"}`}>{question.type === "descriptive" ? attempt.attempt.status === "waiting" ? "Réponse transmise pour validation." : `Note : ${question.result.awarded_grade ?? 0} / ${question.grade}.` : question.result.correct ? "Bonne réponse." : "Réponse incorrecte."}{question.result.feedback ? ` Retour du formateur : ${question.result.feedback}` : ""}{question.result.correct_text ? ` ${question.result.correct_text}` : ""}</div> : null}
      </article>)}
      {attempt.attempt.status === "in_progress" ? <div className={`${styles.actions} d-flex align-items-center justify-content-between`}><span className="font-12 text-gray-500">La correction est calculée par le serveur après envoi.</span><button className="btn btn-primary" disabled={saving || seconds === 0} onClick={submit} type="button"><Icon name="send-2" size={19} /><span className="ml-6">{saving ? "Envoi…" : seconds === 0 ? "Temps écoulé" : "Envoyer mes réponses"}</span></button></div> : <QuizResult attempt={attempt} onRetry={() => { setAttempt(null); setAnswers({}); setSeconds(null); }} />}
      {error ? <QuizError message={error} /> : null}
    </>}
  </section>;
}

function Fact({ label, value }: { label: string; value: string }) { return <div className={styles.fact}><span className="font-11 text-gray-500 text-uppercase">{label}</span><strong className="font-15 mt-4 text-dark">{value}</strong></div>; }

function StatusNotice({ attempt }: { attempt: QuizOverview["latest_attempt"] & {} }) {
  if (!attempt) return null;
  return <div className="bg-gray-100 rounded-12 p-12 mt-16 font-13">Dernière tentative : <strong>{statusLabel(attempt.status)}</strong>{attempt.grade !== undefined ? ` · ${attempt.grade} points` : ""}</div>;
}

function QuizResult({ attempt, onRetry }: { attempt: QuizAttempt; onRetry: () => void }) {
  const passed = attempt.attempt.status === "passed";
  const waiting = attempt.attempt.status === "waiting";
  return <div className={`${styles.result} rounded-16 p-20 mt-20`} aria-live="polite"><div className="d-flex align-items-center"><span className={`d-flex-center size-48 rounded-circle ${passed ? "bg-primary-20 text-primary" : "bg-gray-100 text-dark"}`}><Icon name={passed ? "shield-tick" : waiting ? "clock-1" : "refresh-2"} size={24} /></span><div className="ml-12"><strong className="font-18">{passed ? "Quiz réussi" : waiting ? "En attente de correction" : attempt.attempt.status === "expired" ? "Temps écoulé" : "Quiz non réussi"}</strong><div className="font-13 text-gray-500 mt-2">{attempt.attempt.grade !== undefined ? `${attempt.attempt.grade} / ${attempt.quiz.total_mark} points` : "Le résultat sera disponible après correction."}</div></div></div>{!passed && !waiting && attempt.quiz.can_start ? <button className="btn btn-outline-primary mt-16" onClick={onRetry} type="button"><Icon name="refresh-2" size={18} /><span className="ml-6">Nouvelle tentative</span></button> : null}</div>;
}

function QuizError({ message }: { message: string }) { return <div className="alert alert-danger mt-16" role="alert">{message}</div>; }
function quizURL(courseSlug: string, quizID: string) { return `/api/v3/learning/course/${encodeURIComponent(courseSlug)}/quizzes/${quizID}`; }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function mutationHeaders() { return { "Content-Type": "application/json", "X-CSRF-Token": csrfToken() }; }
function formatSeconds(value: number) { const minutes = Math.floor(value / 60); const seconds = value % 60; return `${minutes}:${String(seconds).padStart(2, "0")}`; }
function statusLabel(status: QuizAttempt["attempt"]["status"]) { return ({ in_progress: "en cours", waiting: "en correction", passed: "réussi", failed: "non réussi", expired: "expiré" })[status]; }
function safeMediaURL(value: string) { if (/^https?:\/\//i.test(value) || value.startsWith("/")) return value; return `/store/${value.replace(/^store\//, "")}`; }
function errorMessage(value: unknown) { return value instanceof Error ? value.message : "Une erreur inattendue est survenue."; }

async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const response = await fetch(url, { ...init, cache: "no-store", credentials: "same-origin" });
  const payload = await response.json() as Envelope<T>;
  if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Action impossible.");
  return payload.data;
}
