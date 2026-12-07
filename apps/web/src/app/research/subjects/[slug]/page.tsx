import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { ResearchCard, ResearchPaginationNav } from "@/components/research/ResearchCatalogParts";
import { Icon } from "@/components/theme/Icon";
import { getResearchCatalog, getResearchSubjects, type ResearchSearchParameters } from "@/lib/research-api";

export const dynamic = "force-dynamic";

interface SubjectPageProps {
  params: Promise<{ slug: string }>;
  searchParams: Promise<ResearchSearchParameters>;
}

export async function generateMetadata({ params }: SubjectPageProps): Promise<Metadata> {
  const { slug } = await params;
  const subjects = await getResearchSubjects();
  const subject = subjects.find((item) => item.slug === slug);
  if (!subject) return { title: "Domaine introuvable" };
  const description = subject.description || `Publications scientifiques classées dans le domaine ${subject.title}.`;
  return {
    title: subject.title,
    description,
    alternates: { canonical: `/research/subjects/${subject.slug}` },
    openGraph: { title: subject.title, description, type: "website", url: `/research/subjects/${subject.slug}` },
  };
}

export default async function ResearchSubjectPage({ params, searchParams }: SubjectPageProps) {
  const [{ slug }, rawParameters, subjects] = await Promise.all([params, searchParams, getResearchSubjects()]);
  const subject = subjects.find((item) => item.slug === slug);
  if (!subject) notFound();
  const page = Array.isArray(rawParameters.page) ? rawParameters.page[0] : rawParameters.page;
  const catalog = await getResearchCatalog({ subject: subject.slug, page, per_page: "12", sort: "newest" });
  const paginationParameters = new URLSearchParams({ subject: subject.slug });

  return (
    <main className="pb-120">
      <section className="bg-white rounded-24 p-24 p-lg-32 research-directory-hero">
        <span className="research-directory-hero__icon"><Icon name="archive-book" size={30} /></span>
        <div>
          <span className="font-11 text-gray-500 text-uppercase">Domaine scientifique</span>
          <h1 className="font-28 font-weight-bold text-dark mb-4">{subject.title}</h1>
          <p className="font-13 text-gray-500 mb-0">{subject.description || "Explorez les publications publiques reliées à ce domaine."}</p>
        </div>
        <strong className="research-directory-hero__count">{catalog.pagination.total.toLocaleString("fr-FR")} publication{catalog.pagination.total > 1 ? "s" : ""}</strong>
      </section>

      <section className="mt-16">
        {catalog.records.length ? (
          <div className="row">{catalog.records.map((record) => <ResearchCard key={record.public_id} record={record} />)}</div>
        ) : (
          <div className="bg-white rounded-24 p-40 text-center text-gray-500">
            <Icon className="text-primary mb-8" name="document" size={36} />
            <p className="mb-0">Aucune publication publique n’est encore classée dans ce domaine.</p>
          </div>
        )}
        <ResearchPaginationNav basePath={`/research/subjects/${subject.slug}`} current={catalog.pagination.current_page} last={catalog.pagination.last_page} parameters={paginationParameters} perPage={catalog.pagination.per_page} total={catalog.pagination.total} />
      </section>
    </main>
  );
}
