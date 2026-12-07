import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { ResearchCard, ResearchPaginationNav } from "@/components/research/ResearchCatalogParts";
import { Icon } from "@/components/theme/Icon";
import { getResearchAuthorCatalog, ResearchNotFoundError, type ResearchSearchParameters } from "@/lib/research-api";

export const dynamic = "force-dynamic";

interface AuthorPageProps {
  params: Promise<{ publicId: string }>;
  searchParams: Promise<ResearchSearchParameters>;
}

export async function generateMetadata({ params }: AuthorPageProps): Promise<Metadata> {
  const { publicId } = await params;
  try {
    const profile = await getResearchAuthorCatalog(publicId, { per_page: "1" });
    const description = `Publications scientifiques, affiliations et identifiants publics de ${profile.contributor.display_name}.`;
    return {
      title: profile.contributor.display_name,
      description,
      alternates: { canonical: `/research/authors/${profile.contributor.public_id}` },
      openGraph: { title: profile.contributor.display_name, description, type: "profile", url: `/research/authors/${profile.contributor.public_id}` },
    };
  } catch (error) {
    if (error instanceof ResearchNotFoundError) return { title: "Auteur introuvable" };
    throw error;
  }
}

export default async function ResearchAuthorPage({ params, searchParams }: AuthorPageProps) {
  const [{ publicId }, rawParameters] = await Promise.all([params, searchParams]);
  const page = Array.isArray(rawParameters.page) ? rawParameters.page[0] : rawParameters.page;
  let profile: Awaited<ReturnType<typeof getResearchAuthorCatalog>>;
  try {
    profile = await getResearchAuthorCatalog(publicId, { page, per_page: "12", sort: "newest" });
  } catch (error) {
    if (error instanceof ResearchNotFoundError) notFound();
    throw error;
  }
  const contributor = profile.contributor;
  const paginationParameters = new URLSearchParams();

  return (
    <main className="pb-120">
      <section className="bg-white rounded-24 p-24 p-lg-32 research-directory-hero">
        <span className="research-directory-hero__icon"><Icon name="profile-circle" size={32} /></span>
        <div>
          <span className="font-11 text-gray-500 text-uppercase">Auteur scientifique</span>
          <h1 className="font-28 font-weight-bold text-dark mb-4">{contributor.display_name}</h1>
          <div className="d-flex flex-wrap gap-8 font-12 text-gray-500">
            {contributor.affiliations.map((affiliation) => <span className="ui-stat" key={`${affiliation.name}-${affiliation.department ?? ""}`}><Icon name="building-4" size={15} />{affiliation.name}{affiliation.department ? ` · ${affiliation.department}` : ""}</span>)}
            {contributor.orcid ? <a className="ui-stat text-primary" href={`https://orcid.org/${contributor.orcid}`} rel="noreferrer" target="_blank"><Icon name="tick-circle" size={15} />ORCID {contributor.orcid}{contributor.orcid_verified ? " · vérifié" : " · déclaré"}</a> : null}
          </div>
        </div>
        <strong className="research-directory-hero__count">{profile.pagination.total.toLocaleString("fr-FR")} publication{profile.pagination.total > 1 ? "s" : ""}</strong>
      </section>

      <section className="mt-16">
        {profile.records.length ? (
          <div className="row">{profile.records.map((record) => <ResearchCard key={record.public_id} record={record} />)}</div>
        ) : (
          <div className="bg-white rounded-24 p-40 text-center text-gray-500"><Icon className="text-primary mb-8" name="document" size={36} /><p className="mb-0">Aucune publication publique n’est disponible.</p></div>
        )}
        <ResearchPaginationNav basePath={`/research/authors/${contributor.public_id}`} current={profile.pagination.current_page} last={profile.pagination.last_page} parameters={paginationParameters} perPage={profile.pagination.per_page} total={profile.pagination.total} />
      </section>
    </main>
  );
}
