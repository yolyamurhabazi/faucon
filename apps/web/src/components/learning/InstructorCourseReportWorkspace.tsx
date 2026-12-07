"use client";

import type { Route } from "next";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useTransition, type FormEvent } from "react";

import { Icon, type IconName } from "@/components/theme/Icon";
import type { InstructorCourseLearner, InstructorCourseReport, InstructorCourseLearnerStatus } from "@/lib/learning-session-api";

export interface InstructorReportFilters { status: string; search: string; sort: string; page: number; }
const statusLabels: Record<InstructorCourseLearnerStatus, string> = { completed: "Terminé", in_progress: "En progression", not_started: "Non commencé" };

export function InstructorCourseReportWorkspace({ initial, filters }: { initial: InstructorCourseReport; filters: InstructorReportFilters }) {
  const router = useRouter();
  const [pending, startTransition] = useTransition();
  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const query = new URLSearchParams();
    for (const key of ["status", "search", "sort"]) {
      const value = String(data.get(key) ?? "").trim();
      if (value && !(key === "sort" && value === "newest")) query.set(key, value);
    }
    startTransition(() => router.push(`${initial.course.report_path}${query.size ? `?${query}` : ""}` as Route));
  };
  const summary = initial.summary;
  return <section className="instructor-report" aria-busy={pending}>
    <header className="instructor-report__hero bg-white rounded-16 p-24">
      <div className="d-flex align-items-center gap-12"><span className="d-flex-center size-48 rounded-circle bg-primary-20 text-primary"><Icon name="teacher" size={27} /></span><div><span className="font-12 text-gray-500 text-uppercase">Pilotage pédagogique</span><h1 className="font-24 font-weight-bold mb-0">Rapport du cours</h1></div></div>
      <h2 className="font-18 mt-16 mb-4">{initial.course.title}</h2>
      <p className="font-14 text-gray-500 mb-0">Progression, évaluations, activité et présence sont calculées depuis les preuves pédagogiques. Les coordonnées privées des apprenants ne sont jamais affichées.</p>
    </header>

    <div className="instructor-report__stats mt-16">
      <StatCard icon="people" label="Apprenants" value={summary.learners_total} />
      <StatCard icon="medal" label="Cours terminés" tone="success" value={summary.completed_learners} />
      <StatCard icon="teacher" label="Progression moyenne" tone="primary" value={`${formatNumber(summary.average_progress_percent)} %`} />
      <StatCard icon="clock-1" label="Temps d’apprentissage" tone="warning" value={formatDuration(summary.learning_minutes)} />
    </div>

    <div className="instructor-report__insights mt-16">
      <article className="instructor-report__panel bg-white rounded-16 p-20">
        <div className="d-flex align-items-center gap-8"><Icon name="message-question" size={22} /><h2 className="font-16 mb-0">Évaluations</h2></div>
        <div className="instructor-report__assessment-grid mt-16">
          <Assessment title="Quiz" passed={summary.quiz_passed} failed={summary.quiz_failed} pending={summary.quiz_pending} average={summary.quiz_average_percent} />
          <Assessment title="Devoirs" passed={summary.assignment_passed} failed={summary.assignment_failed} pending={summary.assignment_pending} average={summary.assignment_average_percent} />
        </div>
        <div className="d-flex flex-wrap gap-8 mt-16"><Link className="btn btn-outline-primary btn-sm" href="/panel/quizzes/reviews">Corriger les quiz</Link><Link className="btn btn-outline-primary btn-sm" href="/panel/assignments/reviews">Corriger les devoirs</Link></div>
      </article>
      <article className="instructor-report__panel bg-white rounded-16 p-20">
        <div className="d-flex align-items-center gap-8"><Icon name="video-play" size={22} /><h2 className="font-16 mb-0">Sessions en direct</h2></div>
        <dl className="instructor-report__definition mt-16"><div><dt>Sessions actives</dt><dd>{summary.live_sessions_total}</dd></div><div><dt>Présents</dt><dd>{summary.attendance_present}</dd></div><div><dt>En retard</dt><dd>{summary.attendance_late}</dd></div><div><dt>Participants uniques</dt><dd>{summary.unique_attendees}</dd></div></dl>
      </article>
    </div>

    <article className="instructor-report__panel bg-white rounded-16 p-20 mt-16">
      <div className="d-flex align-items-center justify-content-between gap-12"><div><h2 className="font-16 mb-2">Activité mensuelle</h2><p className="font-12 text-gray-500 mb-0">Minutes passées dans l’espace d’apprentissage cette année</p></div><Icon name="clock-1" size={22} /></div>
      <MonthlyActivity items={initial.monthly_activity} />
    </article>

    <form className="instructor-report__filters bg-white rounded-16 p-16 mt-16" method="get" onSubmit={submit}>
      <label><span>Apprenant</span><input defaultValue={filters.search} maxLength={255} name="search" placeholder="Nom d’affichage" type="search" /></label>
      <label><span>Progression</span><select defaultValue={filters.status} name="status"><option value="">Tous</option><option value="completed">Terminés</option><option value="in_progress">En progression</option><option value="not_started">Non commencés</option></select></label>
      <label><span>Trier</span><select defaultValue={filters.sort} name="sort"><option value="newest">Inscrits récemment</option><option value="oldest">Plus anciens</option><option value="progress_high">Progression décroissante</option><option value="progress_low">Progression croissante</option><option value="activity_high">Plus actifs</option><option value="name">Nom</option></select></label>
      <button className="btn btn-primary" disabled={pending} type="submit"><Icon name="search-normal" size={18} /><span className="ml-6">Filtrer</span></button>
    </form>

    <div className="d-flex align-items-center justify-content-between mt-16 mb-12"><p className="font-13 text-gray-500 mb-0">{initial.pagination.total} apprenant{initial.pagination.total > 1 ? "s" : ""}</p>{hasFilters(filters) ? <Link className="font-13 text-primary" href={initial.course.report_path as Route}>Réinitialiser</Link> : null}</div>
    {initial.learners.length ? <div className="instructor-report__learners">{initial.learners.map((learner) => <LearnerCard learner={learner} key={learner.public_id} />)}</div> : <div className="bg-white rounded-16 p-40 text-center"><Icon name="people" size={44} /><h2 className="font-18 mt-12">Aucun apprenant trouvé</h2><p className="font-13 text-gray-500 mb-0">Modifiez les filtres ou attendez une première inscription.</p></div>}
    <ReportPagination base={initial.course.report_path} filters={filters} page={initial.pagination.current_page} pages={initial.pagination.last_page} />
  </section>;
}

function StatCard({ icon, label, value, tone = "primary" }: { icon: IconName; label: string; value: number | string; tone?: string }) { return <article className="instructor-report__stat bg-white rounded-16 p-16"><span className={`instructor-report__stat-icon is-${tone}`}><Icon name={icon} size={22} /></span><span>{label}</span><strong>{value}</strong></article>; }
function Assessment({ title, passed, failed, pending, average }: { title: string; passed: number; failed: number; pending: number; average?: number }) { return <div className="instructor-report__assessment"><div><strong>{title}</strong><span>{average === undefined ? "Moyenne —" : `Moyenne ${formatNumber(average)} %`}</span></div><dl><div><dt>Réussis</dt><dd>{passed}</dd></div><div><dt>Échoués</dt><dd>{failed}</dd></div><div><dt>À corriger</dt><dd>{pending}</dd></div></dl></div>; }

function MonthlyActivity({ items }: { items: InstructorCourseReport["monthly_activity"] }) {
  const maximum = Math.max(1, ...items.map((item) => item.minutes));
  return <div className="instructor-report__chart mt-20" role="img" aria-label="Activité mensuelle en minutes">{items.map((item) => {
    const date = new Date(`${item.month}-01T00:00:00Z`);
    const label = new Intl.DateTimeFormat("fr-FR", { month: "short", timeZone: "UTC" }).format(date).replace(".", "");
    return <div className="instructor-report__bar" key={item.month} title={`${label}: ${formatNumber(item.minutes)} min`}><span className="instructor-report__bar-value">{item.minutes > 0 ? formatNumber(item.minutes) : ""}</span><i style={{ height: `${Math.max(item.minutes > 0 ? 8 : 2, item.minutes * 100 / maximum)}%` }} /><small>{label}</small></div>;
  })}</div>;
}

function LearnerCard({ learner }: { learner: InstructorCourseLearner }) {
  const status: InstructorCourseLearnerStatus = learner.total_items > 0 && learner.completed_items >= learner.total_items ? "completed" : learner.completed_items > 0 ? "in_progress" : "not_started";
  return <article className="instructor-learner bg-white rounded-16 p-16">
    <div className="instructor-learner__avatar" aria-hidden="true">{initials(learner.display_name)}</div>
    <div className="instructor-learner__identity"><div className="d-flex align-items-center flex-wrap gap-8"><h2>{learner.display_name}</h2><span className={`instructor-learner__status is-${status}`}>{statusLabels[status]}</span></div><p>Inscrit le {formatDate(learner.enrolled_at)}{learner.last_activity_at ? ` · Dernière activité ${formatDate(learner.last_activity_at)}` : ""}</p><div className="instructor-learner__progress"><span style={{ width: `${Math.min(100, Math.max(0, learner.progress_percent))}%` }} /></div><small>{learner.completed_items}/{learner.total_items} éléments · {formatNumber(learner.progress_percent)} %</small></div>
    <dl className="instructor-learner__metrics"><div><dt>Temps</dt><dd>{formatDuration(learner.learning_minutes)}</dd></div><div><dt>Quiz</dt><dd>{learner.passed_quizzes}/{learner.quiz_attempts}</dd></div><div><dt>Devoirs</dt><dd>{learner.passed_assignments}/{learner.assignment_attempts}</dd></div><div><dt>Présences</dt><dd>{learner.attended_sessions}</dd></div></dl>
  </article>;
}

function ReportPagination({ base, filters, page, pages }: { base: string; filters: InstructorReportFilters; page: number; pages: number }) {
  if (pages <= 1) return null;
  const href = (target: number) => { const query = new URLSearchParams(); for (const key of ["status", "search", "sort"] as const) if (filters[key] && !(key === "sort" && filters[key] === "newest")) query.set(key, String(filters[key])); query.set("page", String(target)); return `${base}?${query}` as Route; };
  return <nav aria-label="Pagination des apprenants" className="d-flex align-items-center justify-content-center gap-8 mt-20">{page > 1 ? <Link className="btn btn-outline-primary btn-sm" href={href(page - 1)}>Précédent</Link> : null}<span className="font-13 text-gray-500">Page {page} sur {pages}</span>{page < pages ? <Link className="btn btn-outline-primary btn-sm" href={href(page + 1)}>Suivant</Link> : null}</nav>;
}

function hasFilters(filters: InstructorReportFilters) { return Boolean(filters.status || filters.search || filters.sort !== "newest" || filters.page > 1); }
function formatNumber(value: number) { return new Intl.NumberFormat("fr-FR", { maximumFractionDigits: 1 }).format(value); }
function formatDuration(minutes: number) { if (minutes < 60) return `${formatNumber(minutes)} min`; const hours = Math.floor(minutes / 60); const rest = Math.round(minutes % 60); return rest ? `${hours} h ${rest} min` : `${hours} h`; }
function formatDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium" }).format(new Date(value)); }
function initials(value: string) { return value.split(/\s+/).filter(Boolean).slice(0, 2).map((part) => part[0]?.toUpperCase()).join("") || "?"; }
