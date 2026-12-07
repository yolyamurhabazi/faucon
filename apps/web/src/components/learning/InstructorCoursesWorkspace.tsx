"use client";

import type { Route } from "next";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useTransition, type FormEvent } from "react";

import { Icon, type IconName } from "@/components/theme/Icon";
import type { InstructorCourseItem, InstructorCoursePage } from "@/lib/learning-session-api";

export interface InstructorCourseFilters { status: string; type: string; search: string; sort: string; page: number; }
const statusLabels: Record<InstructorCourseItem["status"], string> = { active: "Publié", pending: "En validation", is_draft: "Brouillon", inactive: "Refusé / inactif" };
const typeLabels: Record<InstructorCourseItem["type"], string> = { webinar: "Cours en direct", course: "Cours", text_lesson: "Cours texte" };

export function InstructorCoursesWorkspace({ initial, filters }: { initial: InstructorCoursePage; filters: InstructorCourseFilters }) {
  const router = useRouter();
  const [pending, startTransition] = useTransition();
  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const query = new URLSearchParams();
    for (const key of ["status", "type", "search", "sort"]) {
      const value = String(data.get(key) ?? "").trim();
      if (value && !(key === "sort" && value === "newest")) query.set(key, value);
    }
    startTransition(() => router.push(`/panel/courses${query.size ? `?${query}` : ""}` as Route));
  };
  const stats = initial.summary;
  return <section className="instructor-courses" aria-busy={pending}>
    <header className="instructor-courses__hero bg-white rounded-16 p-24">
      <div className="d-flex align-items-center gap-12"><span className="d-flex-center size-48 rounded-circle bg-primary-20 text-primary"><Icon name="teacher" size={27} /></span><div><span className="font-12 text-gray-500 text-uppercase">Espace formateur</span><h1 className="font-24 font-weight-bold mb-0">Mes cours</h1></div></div><Link className="btn btn-primary btn-sm" href="/panel/courses/new"><Icon name="add" size={17} /><span className="ml-6">Créer un cours</span></Link>
      <p className="font-14 text-gray-500 mt-12 mb-0">Retrouvez les cours que vous créez ou enseignez, puis ouvrez leur rapport pédagogique sans quitter le nouveau tableau de bord.</p>
    </header>
    <div className="instructor-courses__stats mt-16">
      <StatCard icon="book-1" label="Cours" value={stats.total_courses} />
      <StatCard icon="medal" label="Publiés" tone="success" value={stats.active_courses} />
      <StatCard icon="people" label="Apprenants" value={stats.learners_total} />
      <StatCard icon="message-question" label="Corrections en attente" tone="warning" value={stats.pending_reviews} />
    </div>
    <form className="instructor-courses__filters bg-white rounded-16 p-16 mt-16" method="get" onSubmit={submit}>
      <label><span>Recherche</span><input defaultValue={filters.search} maxLength={255} name="search" placeholder="Titre ou résumé" type="search" /></label>
      <label><span>Statut</span><select defaultValue={filters.status} name="status"><option value="">Tous</option><option value="active">Publiés</option><option value="pending">En validation</option><option value="is_draft">Brouillons</option><option value="inactive">Inactifs</option></select></label>
      <label><span>Type</span><select defaultValue={filters.type} name="type"><option value="">Tous</option><option value="course">Cours</option><option value="webinar">Cours en direct</option><option value="text_lesson">Cours texte</option></select></label>
      <label><span>Trier</span><select defaultValue={filters.sort} name="sort"><option value="newest">Modifiés récemment</option><option value="oldest">Plus anciens</option><option value="title">Titre</option><option value="learners_high">Plus d’apprenants</option><option value="pending_reviews">Corrections en attente</option></select></label>
      <button className="btn btn-primary" disabled={pending} type="submit"><Icon name="search-normal" size={18} /><span className="ml-6">Filtrer</span></button>
    </form>
    <div className="d-flex align-items-center justify-content-between mt-16 mb-12"><p className="font-13 text-gray-500 mb-0">{initial.pagination.total} cours</p>{hasFilters(filters) ? <Link className="font-13 text-primary" href="/panel/courses">Réinitialiser</Link> : null}</div>
    {initial.items.length ? <div className="instructor-courses__grid">{initial.items.map((course) => <CourseCard course={course} key={course.public_id} />)}</div> : <div className="bg-white rounded-16 p-40 text-center"><Icon name="book-1" size={44} /><h2 className="font-18 mt-12">Aucun cours trouvé</h2><p className="font-13 text-gray-500">Modifiez les filtres ou créez votre premier cours.</p><Link className="btn btn-primary btn-sm" href="/panel/courses/new"><Icon name="add" size={17} /><span className="ml-6">Créer un cours</span></Link></div>}
    <CoursePagination filters={filters} page={initial.pagination.current_page} pages={initial.pagination.last_page} />
  </section>;
}

function StatCard({ icon, label, value, tone = "primary" }: { icon: IconName; label: string; value: number; tone?: string }) { return <article className="instructor-courses__stat bg-white rounded-16 p-16"><span className={`instructor-courses__stat-icon is-${tone}`}><Icon name={icon} size={22} /></span><span>{label}</span><strong>{value}</strong></article>; }

function CourseCard({ course }: { course: InstructorCourseItem }) {
  return <article className="instructor-course-card bg-white rounded-16">
    <div className="instructor-course-card__cover"><Icon name={course.type === "webinar" ? "video-play" : "book-1"} size={34} /><span className={`instructor-course-card__status is-${course.status}`}>{statusLabels[course.status]}</span></div>
    <div className="instructor-course-card__body p-16"><span className="instructor-course-card__type">{typeLabels[course.type]}</span><h2>{course.title}</h2><p>{course.summary || "Aucun résumé n’a encore été ajouté."}</p><dl><div><dt>Durée</dt><dd>{formatDuration(course.duration_minutes)}</dd></div><div><dt>Apprenants</dt><dd>{course.learners_count}</dd></div><div><dt>Terminés</dt><dd>{course.completed_learners}</dd></div><div><dt>À corriger</dt><dd>{course.pending_reviews}</dd></div></dl><div className="instructor-course-card__actions"><Link className="btn btn-primary btn-sm" href={course.report_path as Route}><Icon name="teacher" size={17} /><span className="ml-6">Rapport</span></Link><Link aria-label={`Modifier ${course.title}`} className="instructor-course-card__open" href={`/panel/courses/${course.public_id}/edit` as Route}><Icon name="edit-2" size={18} /></Link>{course.status === "active" ? <Link aria-label={`Voir ${course.title}`} className="instructor-course-card__open" href={course.public_path as Route}><Icon name="eye" size={18} /></Link> : null}</div></div>
  </article>;
}

function CoursePagination({ filters, page, pages }: { filters: InstructorCourseFilters; page: number; pages: number }) {
  if (pages <= 1) return null;
  const href = (target: number) => { const query = new URLSearchParams(); for (const key of ["status", "type", "search", "sort"] as const) if (filters[key] && !(key === "sort" && filters[key] === "newest")) query.set(key, String(filters[key])); query.set("page", String(target)); return `/panel/courses?${query}` as Route; };
  return <nav aria-label="Pagination des cours" className="d-flex align-items-center justify-content-center gap-8 mt-20">{page > 1 ? <Link className="btn btn-outline-primary btn-sm" href={href(page - 1)}>Précédent</Link> : null}<span className="font-13 text-gray-500">Page {page} sur {pages}</span>{page < pages ? <Link className="btn btn-outline-primary btn-sm" href={href(page + 1)}>Suivant</Link> : null}</nav>;
}

function hasFilters(filters: InstructorCourseFilters) { return Boolean(filters.status || filters.type || filters.search || filters.sort !== "newest" || filters.page > 1); }
function formatDuration(minutes: number) { const hours = Math.floor(minutes / 60); const rest = minutes % 60; if (!hours) return `${rest} min`; return rest ? `${hours} h ${rest} min` : `${hours} h`; }
