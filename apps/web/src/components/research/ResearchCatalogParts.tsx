import type { Route } from "next";
import Link from "next/link";

import { Icon } from "@/components/theme/Icon";
import type { ResearchRecord } from "@/lib/research-api";

const typeLabels: Record<string, string> = {
  journal_article: "Article scientifique",
  preprint: "Prépublication",
  book: "Livre",
  book_chapter: "Chapitre de livre",
  thesis: "Mémoire ou thèse",
  conference_paper: "Communication scientifique",
  report: "Rapport de recherche",
  dataset: "Jeu de données",
};

const claimLabels: Record<string, string> = {
  community_deposit: "Dépôt communautaire",
  external_publication: "Publication externe",
  peer_reviewed: "Évalué par les pairs",
  corrected: "Corrigé",
  withdrawn: "Retiré",
  retracted: "Rétracté",
};

export function ResearchCard({ record }: { record: ResearchRecord }) {
  const publicationURL = `/research/${record.public_id}/${record.slug}` as const;
  const authors = record.contributors.filter((contributor) => contributor.role === "author");
  const year = record.publication_date?.slice(0, 4) ?? record.published_at?.slice(0, 4) ?? "—";

  return (
    <div className="col-12 col-md-6 mt-20">
      <article className="bg-white rounded-24 p-20 h-100 d-flex flex-column border-gray-200">
        <div className="d-flex align-items-start justify-content-between gap-8">
          <span className="badge badge-primary">{typeLabels[record.type] ?? record.type}</span>
          <span className={`badge badge-${["withdrawn", "retracted"].includes(record.status) ? "danger" : "gray"}`}>
            {claimLabels[record.publication_claim] ?? record.publication_claim}
          </span>
        </div>
        <Link className="font-18 font-weight-bold text-dark mt-16 line-height-1-5" href={publicationURL}>{record.title}</Link>
        <div className="ui-stat font-12 text-gray-500 mt-8">
          <Icon name="profile-2user" size={16} />
          {authors.slice(0, 3).map((author, index) => <span key={author.public_id}>{index > 0 ? ", " : ""}<Link className="text-gray-500" href={`/research/authors/${author.public_id}` as Route}>{author.display_name}</Link></span>)}
          {authors.length > 3 ? " et al." : ""}
        </div>
        {record.abstract ? <div className="font-13 text-gray-500 mt-12 flex-grow-1"><div className="ui-expandable-text"><div className="ui-expandable-text__content">{record.abstract}</div></div></div> : null}
        <div className="d-flex flex-wrap gap-6 mt-12">{record.subjects.slice(0, 3).map((subject) => <Link className="badge badge-gray" href={`/research/subjects/${subject.slug}` as Route} key={subject.public_id}>{subject.title} ({subject.records_count ?? 0})</Link>)}</div>
        <div className="d-flex flex-wrap justify-content-between gap-8 mt-16 pt-16 border-top-gray-200 font-11 text-gray-500">
          <span className="ui-stat"><Icon name="calendar" size={15} />{year}</span>
          <span className="ui-stat"><Icon name="eye" size={15} />{record.metrics.views.toLocaleString("fr-FR")}</span>
          <span className="ui-stat"><Icon name="document-download" size={15} />{record.metrics.downloads.toLocaleString("fr-FR")}</span>
          <span className="ui-stat"><Icon name="message-text" size={15} />{record.metrics.comments.toLocaleString("fr-FR")}</span>
        </div>
        <Link aria-label="Consulter" className="ui-action btn btn-outline-primary btn-block mt-14" href={publicationURL}><Icon className="ui-action__icon icons" name="eye" size={20} /><span className="ui-action__label">Consulter</span></Link>
      </article>
    </div>
  );
}

export function ResearchPaginationNav({ basePath = "/research", current, last, parameters, perPage, total }: { basePath?: string; current: number; last: number; parameters: URLSearchParams; perPage: number; total: number }) {
  if (last <= 1) return null;
  const hrefFor = (page: number) => {
    const next = new URLSearchParams(parameters);
    next.set("page", String(page));
    next.delete("locale");
    next.delete("per_page");
    return `${basePath}?${next.toString()}` as Route;
  };
  const start = (current - 1) * perPage + 1;
  const end = Math.min(current * perPage, total);
  const pages = Array.from({ length: last }, (_, index) => index + 1).filter((page) => page <= 2 || page >= last - 1 || Math.abs(page - current) <= 2);

  return (
    <div className="position-relative d-flex flex-column flex-lg-row align-items-center justify-content-lg-center w-100 p-16 border-top-gray-200 mt-16">
      <div className="design1-pagination__display-stat text-gray-400 font-14 pl-lg-16">Affichage de {start} à {end} sur {total}</div>
      <ul className="design1-pagination mt-12 mt-lg-0">
        <li className={`page-item ${current === 1 ? "disabled" : ""}`}>{current === 1 ? <span aria-hidden="true" className="page-link">‹</span> : <Link aria-label="Précédent" className="page-link" href={hrefFor(current - 1)} rel="prev">‹</Link>}</li>
        {pages.map((page, index) => {
          const previous = pages[index - 1];
          return <li className={page === current ? "page-item active" : "page-item"} key={page}>{previous && page - previous > 1 ? <span className="page-link">…</span> : null}{page === current ? <span className="page-link">{page}</span> : <Link className="page-link" href={hrefFor(page)}>{page}</Link>}</li>;
        })}
        <li className={`page-item ${current === last ? "disabled" : ""}`}>{current === last ? <span aria-hidden="true" className="page-link">›</span> : <Link aria-label="Suivant" className="page-link" href={hrefFor(current + 1)} rel="next">›</Link>}</li>
      </ul>
    </div>
  );
}
