import type { Metadata } from "next";
import Link from "next/link";
import { notFound, permanentRedirect } from "next/navigation";

import { Icon } from "@/components/theme/Icon";
import { ResearchDiscussion } from "@/components/research/ResearchDiscussion";
import { ShareButton } from "@/components/theme/ShareButton";
import {
  getResearchRecord,
  ResearchNotFoundError,
  type ResearchRecord,
} from "@/lib/research-api";

export const dynamic = "force-dynamic";

type PageProperties = {
  params: Promise<{ publicId: string; slug: string }>;
};

export async function generateMetadata({ params }: PageProperties): Promise<Metadata> {
  const { publicId } = await params;
  try {
    const record = await getResearchRecord(publicId);
    const description = record.abstract ?? record.description ?? "Publication scientifique";
    const canonical = `/research/${record.public_id}/${record.slug}`;
    return {
      title: record.title,
      description,
      alternates: { canonical },
      openGraph: {
        title: record.title,
        description,
        type: "article",
        url: canonical,
        publishedTime: record.published_at,
        authors: record.contributors.map((contributor) => contributor.display_name),
      },
      other: {
        citation_title: record.title,
        citation_publication_date: record.publication_date ?? "",
        citation_author: record.contributors.map((contributor) => contributor.display_name),
        citation_language: record.language,
      },
    };
  } catch (error) {
    if (error instanceof ResearchNotFoundError) return { title: "Publication introuvable" };
    throw error;
  }
}

export default async function ResearchDetailPage({ params }: PageProperties) {
  const { publicId, slug } = await params;
  const legacyCitationFormat = citationFormatFromLegacySlug(slug);
  if (legacyCitationFormat) {
    permanentRedirect(`/research/${encodeURIComponent(publicId)}/citations/${legacyCitationFormat}`);
  }
  let record: ResearchRecord;
  try {
    record = await getResearchRecord(publicId);
  } catch (error) {
    if (error instanceof ResearchNotFoundError) notFound();
    throw error;
  }

  if (slug !== record.slug) {
    permanentRedirect(`/research/${record.public_id}/${record.slug}`);
  }

  const jsonLD = buildStructuredData(record);
  const publicationURL = `/research/${record.public_id}/${record.slug}`;
  const affiliations = [...new Set(record.contributors.flatMap((contributor) => contributor.affiliations.map((affiliation) => affiliation.name)))];

  return (
    <main className="pb-120">
      <div className="container mt-40">
        {["withdrawn", "retracted"].includes(record.status) ? (
          <div className="alert alert-danger"><strong>{record.status === "retracted" ? "Rétracté" : "Retiré"}</strong></div>
        ) : null}
        <div className="row">
          <div className="col-12 col-lg-8">
            <article className="bg-white rounded-24 p-24 p-lg-40">
              <div className="d-flex flex-wrap gap-8">
                <span className="badge badge-primary">{documentType(record.type)}</span>
                <span className="badge badge-gray">{claimLabel(record.publication_claim)}</span>
                <span className="badge badge-gray">{record.language.toUpperCase()}</span>
              </div>
              <h1 className="font-36 font-weight-bold text-dark mt-20 line-height-1-4">{record.title}</h1>
              <div className="d-flex flex-wrap gap-12 mt-16">
                {record.contributors.map((contributor) => (
                  <a className="font-14 text-primary" href={`/research/authors/${contributor.public_id}`} key={contributor.public_id}>
                    {contributor.display_name}{contributor.orcid_verified ? " · ORCID ✓" : ""}
                  </a>
                ))}
              </div>
              {affiliations.length > 0 ? <div className="font-12 text-gray-500 mt-8">{affiliations.join(" · ")}</div> : null}
              <div className="d-flex flex-wrap gap-16 mt-20 pt-16 border-top-gray-200 font-12 text-gray-500">
                {record.publication_date ? <span>{formatDate(record.publication_date)}</span> : null}
                {record.license.code ? <span>{record.license.code}</span> : null}
                <span className="d-inline-flex align-items-center gap-4"><Icon name="eye" size={16} />{record.metrics.views} consultations</span>
                <span className="d-inline-flex align-items-center gap-4"><Icon name="document-download" size={16} />{record.metrics.downloads} téléchargements</span>
                <span className="d-inline-flex align-items-center gap-4"><Icon name="message-text" size={16} />{record.metrics.comments} commentaires</span>
              </div>

              <DetailSection title="Résumé" value={record.abstract} />
              <DetailSection title="Description" value={record.description} />
              <DetailSection title="Méthodologie" value={record.methodology} />
              <DetailSection title="Résultats" value={record.results} />
              <DetailSection title="Limites" value={record.limitations} />
              <DetailSection title="Contexte ou étude de cas" value={record.context} />

              <div className="d-flex flex-wrap gap-8 mt-32">
                {record.subjects.map((subject) => (
                  <Link className="badge badge-primary" href={{ pathname: "/research", query: { subject: subject.slug } }} key={subject.public_id}>{subject.title}</Link>
                ))}
                {record.keywords.map((keyword) => (
                  <Link className="badge badge-gray" href={{ pathname: "/research", query: { search: keyword } }} key={keyword}>{keyword}</Link>
                ))}
              </div>
            </article>

            {record.references && record.references.length > 0 ? (
              <section className="bg-white rounded-24 p-24 mt-24">
                <h2 className="ui-module-heading font-20 font-weight-bold"><Icon name="book-1" size={22} />Références ({record.references.length})</h2>
                {record.references.map((reference) => (
                  <div className="font-13 text-gray-600 py-12 border-bottom-gray-200" key={`${reference.position}-${reference.raw_citation}`}>
                    <strong>{reference.position}.</strong> {reference.raw_citation}
                    {reference.doi ? <a className="ui-stat" href={`https://doi.org/${encodeURIComponent(reference.doi)}`} rel="noopener noreferrer" target="_blank"><Icon name="link-21" size={15} />DOI</a> : null}
                  </div>
                ))}
              </section>
            ) : null}

            <ResearchDiscussion record={record} />
          </div>

          <aside className="col-12 col-lg-4 mt-24 mt-lg-0">
            <div className="bg-white rounded-24 p-20">
              <h3 className="ui-module-heading font-18 font-weight-bold"><Icon name="document-download" size={21} />Accès et citation</h3>
              <ShareButton title={record.title} url={publicationURL} />
              {record.files?.map((file) => (
                <div className="border-gray-200 rounded-12 p-12 mt-16" key={file.public_id}>
                  <div className="font-12 font-weight-bold text-truncate">{file.name}</div>
                  <div className="font-10 text-gray-500 mt-4">{file.mime_type.toUpperCase()} · {formatBytes(file.size_bytes)} · {accessLabel(file.access_level)}</div>
                  <div className="d-flex gap-6 mt-8">
                    <a className="ui-action btn btn-sm btn-outline-primary" href={`/research/${record.public_id}/files/${file.public_id}/view`} target="_blank" data-no-shell>
                      <Icon className="ui-action__icon icons" name="eye" size={16} /><span className="ui-action__label">Consulter</span>
                    </a>
                    <a className="ui-action btn btn-sm btn-primary" href={`/research/${record.public_id}/files/${file.public_id}/download`} data-no-shell>
                      <Icon className="ui-action__icon icons" name="document" size={16} /><span className="ui-action__label">Télécharger</span>
                    </a>
                  </div>
                </div>
              ))}
              <div className="d-flex flex-wrap gap-6 mt-20">
                <a className="btn btn-sm btn-outline-primary" href={`/research/${record.public_id}/citations/bib`} data-no-shell>BibTeX</a>
                <a className="btn btn-sm btn-outline-primary" href={`/research/${record.public_id}/citations/ris`} data-no-shell>RIS</a>
                <a className="btn btn-sm btn-outline-primary" href={`/research/${record.public_id}/citations/json`} data-no-shell>CSL-JSON</a>
              </div>
            </div>

            <div className="bg-white rounded-24 p-20 mt-20">
              <h3 className="font-18 font-weight-bold">Métadonnées</h3>
              {record.identifiers.map((identifier) => {
                const resolverURL = safeExternalURL(identifier.resolver_url);
                return (
                  <div className="mt-12" key={`${identifier.scheme}-${identifier.value}`}>
                    <span className="font-11 text-gray-500 text-uppercase">{identifier.scheme}</span>
                    <div className="font-13 text-dark text-break">
                      {resolverURL ? <a href={resolverURL} rel="noopener noreferrer" target="_blank">{identifier.value}</a> : identifier.value}
                    </div>
                  </div>
                );
              })}
              {record.journal?.title ? <MetadataValue label="Revue" value={`${record.journal.title} ${record.journal.volume ?? ""}${record.journal.issue ? `(${record.journal.issue})` : ""}${record.journal.pages ? `, ${record.journal.pages}` : ""}`} /> : null}
              {record.institution ? <MetadataValue label="Établissement" value={record.institution} /> : null}
              <MetadataValue label="Accès" value={accessLabel(record.access_level)} />
              {record.license.code ? <MetadataValue label="Licence" value={record.license.code} /> : null}
            </div>
          </aside>
        </div>
      </div>

      <script type="application/ld+json">{JSON.stringify(jsonLD).replaceAll("<", "\\u003c")}</script>
    </main>
  );
}

function DetailSection({ title, value }: { title: string; value?: string }) {
  if (!value) return null;
  return <section className="mt-32"><h2 className="font-22 font-weight-bold">{title}</h2><div className="font-15 text-gray-600 line-height-1-8 mt-12 preserve-lines">{value}</div></section>;
}

function MetadataValue({ label, value }: { label: string; value: string }) {
  return <div className="mt-12"><span className="font-11 text-gray-500">{label}</span><div className="font-13">{value}</div></div>;
}

function buildStructuredData(record: ResearchRecord) {
  const type = record.type === "book" || record.type === "book_chapter" ? "Book" : record.type === "dataset" ? "Dataset" : "ScholarlyArticle";
  return {
    "@context": "https://schema.org",
    "@type": type,
    name: record.title,
    description: record.abstract ?? record.description,
    url: record.url,
    datePublished: record.publication_date,
    inLanguage: record.language,
    author: record.contributors.map((contributor) => ({
      "@type": "Person",
      name: contributor.display_name,
      ...(contributor.orcid_verified && contributor.orcid ? { sameAs: `https://orcid.org/${contributor.orcid}` } : {}),
    })),
    ...(record.publisher ? { publisher: { "@type": "Organization", name: record.publisher } } : {}),
    license: record.license.url,
    keywords: record.keywords.join(", "),
    identifier: record.identifiers.map((identifier) => `${identifier.scheme.toUpperCase()}:${identifier.value}`),
  };
}

function documentType(value: string) {
  return ({ journal_article: "Article scientifique", preprint: "Prépublication", book: "Livre", book_chapter: "Chapitre de livre", thesis: "Mémoire ou thèse", conference_paper: "Communication scientifique", report: "Rapport de recherche", dataset: "Jeu de données" } as Record<string, string>)[value] ?? value;
}

function claimLabel(value: string) {
  return ({ community_deposit: "Dépôt communautaire", external_publication: "Publication externe", peer_reviewed: "Évalué par les pairs", corrected: "Corrigé", withdrawn: "Retiré", retracted: "Rétracté" } as Record<string, string>)[value] ?? value;
}

function accessLabel(value: string) {
  return ({ public: "Public", authenticated: "Utilisateurs connectés", embargo: "Sous embargo", private: "Privé", inherit: "Accès hérité" } as Record<string, string>)[value] ?? value;
}

function formatDate(value: string) {
  return new Intl.DateTimeFormat("fr-FR", { dateStyle: "long", timeZone: "UTC" }).format(new Date(`${value}T00:00:00Z`));
}

function formatBytes(value: number) {
  if (value < 1024) return `${value} octets`;
  if (value < 1024 * 1024) return `${Math.round(value / 1024)} Ko`;
  return `${(value / (1024 * 1024)).toFixed(2)} Mo`;
}

function safeExternalURL(value?: string) {
  if (!value) return null;
  try {
    const url = new URL(value);
    return url.protocol === "https:" || url.protocol === "http:" ? url.toString() : null;
  } catch {
    return null;
  }
}

function citationFormatFromLegacySlug(slug: string) {
  const match = /^cite\.(bib|ris|json)$/i.exec(slug);
  return match?.[1]?.toLowerCase() ?? null;
}
