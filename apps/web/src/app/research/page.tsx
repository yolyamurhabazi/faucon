import type { Metadata } from "next";
import Form from "next/form";
import Link from "next/link";

import { ResearchCard, ResearchPaginationNav } from "@/components/research/ResearchCatalogParts";
import { Icon } from "@/components/theme/Icon";
import {
  getResearchCatalog,
  normalizedResearchParameters,
  type ResearchSearchParameters,
} from "@/lib/research-api";

export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: "Bibliothèque scientifique",
  description: "Découvrez des articles, livres, mémoires, thèses, rapports et jeux de données reliés à l’apprentissage et à la pratique professionnelle.",
  alternates: { canonical: "/research" },
  openGraph: {
    title: "Bibliothèque scientifique",
    description: "Découvrez les publications scientifiques et les productions de la communauté.",
    type: "website",
    url: "/research",
  },
};

export default async function ResearchCatalogPage({
  searchParams,
}: {
  searchParams: Promise<ResearchSearchParameters>;
}) {
  const rawParameters = await searchParams;
  const catalog = await getResearchCatalog(rawParameters);
  const parameters = normalizedResearchParameters(rawParameters);
  const search = parameters.get("search") ?? parameters.get("q") ?? "";

  return (
    <main className="pb-120">
      <section className="bg-white py-56">
        <div className="container text-center">
          <span className="d-inline-flex-center gap-6 py-8 px-16 rounded-8 border-primary bg-primary-20 font-12 text-primary">
            <Icon name="archive-book" size={18} />
            Savoirs, preuves et apprentissage
          </span>
          <h1 className="font-40 font-weight-bold text-dark mt-16">Bibliothèque scientifique</h1>
          <p className="font-16 text-gray-500 mt-12 mb-0">
            Découvrez des articles, livres, mémoires, thèses, rapports et jeux de données reliés à l’apprentissage et à la pratique professionnelle.
          </p>
        </div>
      </section>

      <div className="container mt-40">
        <Form action="/research" className="public-catalog-search" role="search">
          <div className="public-catalog-search__field">
            <Icon name="search-normal" size={22} />
            <input
              aria-label="Rechercher dans le catalogue"
              autoComplete="off"
              className="form-control"
              defaultValue={search}
              id="researchCatalogSearch"
              maxLength={200}
              name="search"
              placeholder="Titre, résumé, auteur, mot-clé, DOI, établissement…"
              type="search"
            />
          </div>
          <button aria-label="Rechercher dans le catalogue" className="btn btn-primary public-catalog-search__submit" type="submit">
            <Icon name="search-normal" size={19} />
          </button>
          {search ? (
            <Link aria-label="Effacer la recherche" className="btn btn-outline-primary public-catalog-search__clear" href="/research">
              <Icon name="close-circle" size={19} />
              <span>Effacer</span>
            </Link>
          ) : null}
          <div aria-live="polite" className="public-catalog-search__count">
            <strong>{catalog.pagination.total.toLocaleString("fr-FR")}</strong>
            <span>résultat{catalog.pagination.total > 1 ? "s" : ""}</span>
          </div>
        </Form>

        <div className="mt-16" id="researchLists">
          {catalog.records.length > 0 ? (
            <div className="js-lists-body row">
              {catalog.records.map((record) => <ResearchCard key={record.public_id} record={record} />)}
            </div>
          ) : (
            <div className="js-no-search-result bg-white rounded-16 p-40 mt-24 text-center text-gray-500">
              <Icon className="text-primary mb-8" name="search-status" size={32} />
              <div>Aucune publication publique ne correspond à ces filtres.</div>
            </div>
          )}
          <ResearchPaginationNav
            current={catalog.pagination.current_page}
            last={catalog.pagination.last_page}
            parameters={parameters}
            perPage={catalog.pagination.per_page}
            total={catalog.pagination.total}
          />
        </div>
      </div>
    </main>
  );
}
