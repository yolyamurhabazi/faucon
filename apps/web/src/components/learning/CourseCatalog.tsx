import type { Route } from "next";
import Form from "next/form";
import Image from "next/image";
import Link from "next/link";

import { Icon } from "@/components/theme/Icon";
import {
  getCourseCatalog,
  learningAssetURL,
  normalizedLearningParameters,
  type LearningCourse,
  type LearningSearchParameters,
} from "@/lib/learning-api";

interface CourseCatalogProps {
  basePath: Route;
  category?: string;
  description?: string;
  searchParams: LearningSearchParameters;
  title?: string;
}

export async function CourseCatalog({
  basePath,
  category,
  description = "Apprenez, pratiquez et transformez chaque acquis en preuve professionnelle.",
  searchParams,
  title = "Tous les cours",
}: CourseCatalogProps) {
  const source = category ? { ...searchParams, category } : searchParams;
  const catalog = await getCourseCatalog(source);
  const parameters = normalizedLearningParameters(source);
  const search = parameters.get("search") ?? parameters.get("q") ?? "";

  return <main className="pb-120">
    <div className="container">
      <div className="courses-lists-header catalog-header-without-hero position-relative">
        <div className="courses-lists-header__mask" />
        <div className="position-relative d-flex align-items-start bg-white rounded-32 z-index-2">
          <div className="d-flex flex-column p-32">
            <div className="d-flex-center size-64 rounded-12 bg-primary-30"><Icon className="text-primary" name="video-play" size={32} /></div>
            <div className="d-flex align-items-center mt-16 text-gray-500"><Link className="text-gray-500" href="/">Faucon Tech</Link><Icon className="mx-4" name="arrow-right-1" size={16} /><Link className="text-gray-500" href="/classes">Cours</Link>{category ? <><Icon className="mx-4" name="arrow-right-1" size={16} /><span>{title}</span></> : null}</div>
            <h1 className="font-24 font-weight-bold mt-12">{title}</h1>
            <div className="font-12 text-gray-500 mt-8">{description}</div>
          </div>
        </div>
      </div>
    </div>

    <div className="container mt-24">
      <Form action={basePath} className="public-catalog-search" role="search">
        <div className="public-catalog-search__field"><Icon name="search-normal" size={22} /><input aria-label="Rechercher dans les cours" autoComplete="off" className="form-control" defaultValue={search} maxLength={200} name="search" placeholder="Titre, compétence, formateur ou catégorie…" type="search" /></div>
        <button aria-label="Rechercher" className="btn btn-primary public-catalog-search__submit" type="submit"><Icon name="search-normal" size={19} /></button>
        {search ? <Link aria-label="Effacer la recherche" className="btn btn-outline-primary public-catalog-search__clear" href={basePath}><Icon name="close-circle" size={19} /><span>Effacer</span></Link> : null}
        <div aria-live="polite" className="public-catalog-search__count"><strong>{catalog.pagination.total.toLocaleString("fr-FR")}</strong><span>cours</span></div>
      </Form>

      <div className="mt-4" id="listsContainer">
        {catalog.courses.length ? <div className="js-lists-body row">{catalog.courses.map((course) => <CourseCard course={course} key={course.public_id} />)}</div> : <div className="bg-white rounded-16 p-40 mt-24 text-center text-gray-500"><Icon className="text-primary mb-8" name="search-status" size={32} /><div>Aucun cours public ne correspond à cette recherche.</div></div>}
        <Pagination basePath={basePath} current={catalog.pagination.current_page} last={catalog.pagination.last_page} parameters={parameters} perPage={catalog.pagination.per_page} total={catalog.pagination.total} />
      </div>
    </div>
  </main>;
}

function CourseCard({ course }: { course: LearningCourse }) {
  const image = learningAssetURL(course.thumbnail || course.cover_image);
  return <div className="col-12 col-md-6 col-lg-4 mt-24">
    <Link className="text-decoration-none d-block" href={`/course/${course.slug}`}>
      <article className="course-grid-card-1 position-relative">
        <div className="course-grid-card-1__mask" />
        <div className="position-relative z-index-2">
          <div className="course-grid-card-1__image position-relative overflow-hidden bg-gray-200">{image ? <Image alt={course.title} className="img-cover" fill sizes="(max-width: 767px) 100vw, (max-width: 1199px) 50vw, 360px" src={image} unoptimized /> : <span className="d-flex-center h-100 text-primary"><Icon name="book-1" size={42} /></span>}</div>
          <div className="course-grid-card-1__body d-flex flex-column py-12">
            <div className="d-flex flex-column px-12 w-100 h-100 mb-16">
              <h2 className="course-title font-16 font-weight-bold text-dark">{course.title}</h2>
              <div className="d-flex align-items-center mt-12 text-warning"><Icon name="star-1" size={17} /><span className="font-12 ml-4">Nouveau</span></div>
              <div className="d-flex align-items-center mt-auto">
                <div className="size-32 rounded-circle bg-primary-20 d-flex-center"><Icon className="text-primary" name="teacher" size={18} /></div>
                <div className="d-flex flex-column ml-4"><div className="font-14 font-weight-bold text-dark">{course.teacher.display_name}</div>{course.category ? <div className="d-inline-flex align-items-center gap-4 mt-2 font-12 text-gray-500"><span>dans</span><span className="font-14 text-gray-500 text-ellipsis">{course.category.title}</span></div> : null}</div>
              </div>
            </div>
            <div className="d-flex align-items-center justify-content-between mt-auto pt-12 border-top-gray-100 px-12">
              <div className="font-16 font-weight-bold text-primary">{formatPrice(course)}</div>
              <div className="d-flex align-items-center font-14 text-gray-500"><Icon name="clock-1" size={16} /><span className="ml-4">{formatDuration(course.duration_minutes)}</span></div>
            </div>
          </div>
        </div>
      </article>
    </Link>
  </div>;
}

function formatPrice(course: LearningCourse) {
  if (course.price_minor === 0) return "Gratuit";
  return new Intl.NumberFormat("fr-FR", { style: "currency", currency: course.currency }).format(course.price_minor / 100);
}

function formatDuration(minutes: number) {
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  return hours ? `${hours} h${rest ? ` ${rest} min` : ""}` : `${rest} min`;
}

function Pagination({ basePath, current, last, parameters, perPage, total }: { basePath: Route; current: number; last: number; parameters: URLSearchParams; perPage: number; total: number }) {
  if (last <= 1) return null;
  const hrefFor = (page: number) => { const next = new URLSearchParams(parameters); next.set("page", String(page)); next.delete("locale"); next.delete("per_page"); next.delete("category"); return `${basePath}?${next.toString()}` as Route; };
  const start = (current - 1) * perPage + 1;
  const end = Math.min(current * perPage, total);
  return <div className="position-relative d-flex flex-column flex-lg-row align-items-center justify-content-lg-center w-100 p-16 border-top-gray-200 mt-16"><div className="design1-pagination__display-stat text-gray-400 font-14 pl-lg-16">Affichage de {start} à {end} sur {total}</div><ul className="design1-pagination mt-12 mt-lg-0"><li className={`page-item ${current === 1 ? "disabled" : ""}`}>{current === 1 ? <span className="page-link">‹</span> : <Link className="page-link" href={hrefFor(current - 1)}>‹</Link>}</li>{Array.from({ length: last }, (_, index) => index + 1).map((page) => <li className={`page-item ${page === current ? "active" : ""}`} key={page}>{page === current ? <span className="page-link">{page}</span> : <Link className="page-link" href={hrefFor(page)}>{page}</Link>}</li>)}<li className={`page-item ${current === last ? "disabled" : ""}`}>{current === last ? <span className="page-link">›</span> : <Link className="page-link" href={hrefFor(current + 1)}>›</Link>}</li></ul></div>;
}
