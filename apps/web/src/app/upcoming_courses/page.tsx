import type { Metadata } from "next";
import Form from "next/form";
import Link from "next/link";

import { Icon } from "@/components/theme/Icon";
import { ResilientImage } from "@/components/theme/ResilientImage";
import { formatUpcomingPrice, getUpcomingCatalog, normalizedUpcomingParameters, upcomingAssetURL, type UpcomingCourse, type UpcomingSearchParameters } from "@/lib/upcoming-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Cours à venir", description: "Découvrez les prochains cours et webinaires de la plateforme.", alternates: { canonical: "/upcoming_courses" } };

export default async function UpcomingCoursesPage({ searchParams }: { searchParams: Promise<UpcomingSearchParameters> }) {
  const raw = await searchParams;
  const catalog = await getUpcomingCatalog(raw);
  const parameters = normalizedUpcomingParameters(raw);
  const search = parameters.get("search") ?? parameters.get("q") ?? "";
  const hasFilters = Array.from(parameters.keys()).some((key) => !["locale", "per_page"].includes(key));

  return <main className="pb-120">
    <div className="container"><div className="courses-lists-header catalog-header-without-hero position-relative"><div className="courses-lists-header__mask" /><div className="position-relative d-flex align-items-start bg-white rounded-32 z-index-2"><div className="d-flex flex-column p-32"><div className="d-flex-center size-64 rounded-12 bg-primary-30"><Icon className="text-primary" name="calendar-tick" size={32} /></div><div className="d-flex align-items-center mt-16 text-gray-500"><Link className="text-gray-500" href="/">Faucon Tech</Link><Icon className="mx-4" name="arrow-right-1" size={16} /><span>Cours à venir</span></div><h1 className="font-24 font-weight-bold mt-12">Prochains cours et webinaires</h1><p className="font-12 text-gray-500 mt-8 mb-0">Anticipez les lancements, comparez les formats et découvrez les futurs parcours.</p></div></div></div></div>
    <div className="container mt-24">
      <Form action="/upcoming_courses" className="store-catalog__filters" role="search">
        <div className="public-catalog-search__field"><Icon name="search-normal" size={22} /><input aria-label="Rechercher dans les cours à venir" autoComplete="off" className="form-control" defaultValue={search} maxLength={200} name="search" placeholder="Titre, formateur ou catégorie…" type="search" /></div>
        <select aria-label="Type de contenu" className="form-control" defaultValue={parameters.get("type") ?? ""} name="type"><option value="">Tous les formats</option><option value="course">Cours</option><option value="webinar">Webinaires</option><option value="text_lesson">Leçons texte</option></select>
        <select aria-label="Tri" className="form-control" defaultValue={parameters.get("sort") ?? ""} name="sort"><option value="">Plus récents</option><option value="publish_soon">Date la plus proche</option><option value="popular">Plus suivis</option><option value="title">Titre</option></select>
        {parameters.get("category") ? <input name="category" type="hidden" value={parameters.get("category") ?? ""} /> : null}
        <button aria-label="Appliquer les filtres" className="btn btn-primary" type="submit"><Icon name="search-normal" size={19} /><span>Filtrer</span></button>
        {hasFilters ? <Link className="btn btn-outline-primary" href="/upcoming_courses"><Icon name="close-circle" size={19} /><span>Réinitialiser</span></Link> : null}
      </Form>
      <div aria-live="polite" className="store-catalog__count mt-16"><strong>{catalog.pagination.total.toLocaleString("fr-FR")}</strong> cours à venir</div>
      {catalog.courses.length ? <div className="row">{catalog.courses.map((course) => <UpcomingCourseCard course={course} key={course.public_id} />)}</div> : <div className="bg-white rounded-16 p-40 mt-24 text-center text-gray-500"><Icon className="text-primary mb-8" name="calendar-tick" size={36} /><h2 className="font-16">Aucun cours à venir</h2><p className="font-12 mt-8 mb-0">Modifiez la recherche ou revenez prochainement.</p></div>}
      <Pagination current={catalog.pagination.current_page} last={catalog.pagination.last_page} parameters={parameters} perPage={catalog.pagination.per_page} total={catalog.pagination.total} />
    </div>
  </main>;
}

function UpcomingCourseCard({ course }: { course: UpcomingCourse }) {
  const image = upcomingAssetURL(course.thumbnail || course.cover_image);
  return <div className="col-12 col-md-6 mt-24"><Link className="text-decoration-none d-block" href={`/upcoming_courses/${course.slug}`}><article className="upcoming-course-card position-relative"><div className="upcoming-course-card__image position-relative overflow-hidden rounded-16 bg-gray-100"><ResilientImage alt={course.title} className="img-cover rounded-16" fallback={<span className="d-flex-center h-100 text-primary"><Icon name="calendar-tick" size={48} /></span>} fill sizes="(max-width: 767px) 100vw, 380px" src={image} unoptimized /><div className="bottom-content px-12"><div className="d-inline-flex align-items-center mb-8 px-8 py-4 border-success bg-success-20 rounded-16"><Icon className="text-success" name="calendar" size={16} /><span className="font-14 text-success ml-4">{course.publish_at ? formatDate(course.publish_at) : "Date à confirmer"}</span></div><h2 className="upcoming-course-card__title font-16 font-weight-bold text-white">{course.title}</h2></div></div><div className="upcoming-course-card__body position-relative px-12 pb-12"><div className="upcoming-course-card__content d-flex flex-column bg-white py-12 rounded-16"><div className="d-flex align-items-center mb-16 px-12"><div className="size-32 rounded-circle bg-primary-20 d-flex-center"><Icon className="text-primary" name="teacher" size={18} /></div><div className="d-flex flex-column ml-4"><span className="font-14 font-weight-bold text-dark">{course.teacher.display_name}</span>{course.category ? <span className="font-12 text-gray-500 mt-2">Dans {course.category.title}</span> : null}</div></div><div className="d-flex align-items-center justify-content-between mt-auto pt-12 px-12 border-top-gray-100"><strong className="font-16 text-primary">{formatUpcomingPrice(course)}</strong><span className="d-flex align-items-center font-14 text-gray-500"><Icon name="clock-1" size={16} /><span className="ml-4">{formatDuration(course.duration_minutes)}</span></span></div></div></div></article></Link></div>;
}

function Pagination({ current, last, parameters, perPage, total }: { current: number; last: number; parameters: URLSearchParams; perPage: number; total: number }) {
  if (last <= 1) return null;
  const hrefFor = (page: number) => { const next = new URLSearchParams(parameters); next.set("page", String(page)); next.delete("locale"); next.delete("per_page"); return `/upcoming_courses?${next.toString()}` as const; };
  const start = (current - 1) * perPage + 1;
  const end = Math.min(current * perPage, total);
  return <div className="position-relative d-flex flex-column flex-lg-row align-items-center justify-content-lg-center w-100 p-16 border-top-gray-200 mt-16"><div className="design1-pagination__display-stat text-gray-400 font-14 pl-lg-16">Affichage de {start} à {end} sur {total}</div><ul className="design1-pagination mt-12 mt-lg-0"><li className={`page-item ${current === 1 ? "disabled" : ""}`}>{current === 1 ? <span className="page-link">‹</span> : <Link className="page-link" href={hrefFor(current - 1)}>‹</Link>}</li>{Array.from({ length: last }, (_, index) => index + 1).map((page) => <li className={`page-item ${page === current ? "active" : ""}`} key={page}>{page === current ? <span className="page-link">{page}</span> : <Link className="page-link" href={hrefFor(page)}>{page}</Link>}</li>)}<li className={`page-item ${current === last ? "disabled" : ""}`}>{current === last ? <span className="page-link">›</span> : <Link className="page-link" href={hrefFor(current + 1)}>›</Link>}</li></ul></div>;
}

function formatDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short" }).format(new Date(value)); }
function formatDuration(minutes?: number) { if (!minutes) return "Durée à confirmer"; const hours = Math.floor(minutes / 60); const rest = minutes % 60; return hours ? `${hours} h${rest ? ` ${rest} min` : ""}` : `${rest} min`; }
