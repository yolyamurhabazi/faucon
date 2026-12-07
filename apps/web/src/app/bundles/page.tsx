import type { Metadata } from "next";
import Form from "next/form";
import Link from "next/link";

import { ResilientImage } from "@/components/theme/ResilientImage";
import { Icon } from "@/components/theme/Icon";
import { bundleAssetURL, formatBundlePrice, getBundleCatalog, normalizedBundleParameters, type BundleSearchParameters, type LearningBundle } from "@/lib/bundle-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Packs de cours", description: "Découvrez des parcours regroupant plusieurs cours complémentaires.", alternates: { canonical: "/bundles" } };

export default async function BundlesPage({ searchParams }: { searchParams: Promise<BundleSearchParameters> }) {
  const raw = await searchParams;
  const catalog = await getBundleCatalog(raw);
  const parameters = normalizedBundleParameters(raw);
  const search = parameters.get("search") ?? parameters.get("q") ?? "";
  const hasFilters = Array.from(parameters.keys()).some((key) => !["locale", "per_page"].includes(key));

  return <main className="pb-120">
    <div className="container"><div className="courses-lists-header catalog-header-without-hero position-relative"><div className="courses-lists-header__mask" /><div className="position-relative d-flex align-items-start bg-white rounded-32 z-index-2"><div className="d-flex flex-column p-32"><div className="d-flex-center size-64 rounded-12 bg-primary-30"><Icon className="text-primary" name="category-2" size={32} /></div><div className="d-flex align-items-center mt-16 text-gray-500"><Link className="text-gray-500" href="/">Faucon Tech</Link><Icon className="mx-4" name="arrow-right-1" size={16} /><span>Packs de cours</span></div><h1 className="font-24 font-weight-bold mt-12">Parcours groupés</h1><p className="font-12 text-gray-500 mt-8 mb-0">Progressez avec plusieurs cours complémentaires réunis dans un même parcours.</p></div></div></div></div>
    <div className="container mt-24">
      <Form action="/bundles" className="store-catalog__filters" role="search">
        <div className="public-catalog-search__field"><Icon name="search-normal" size={22} /><input aria-label="Rechercher dans les packs" autoComplete="off" className="form-control" defaultValue={search} maxLength={200} name="search" placeholder="Titre, cours, formateur ou catégorie…" type="search" /></div>
        <select aria-label="Tarification" className="form-control" defaultValue={parameters.get("pricing") ?? ""} name="pricing"><option value="">Tous les prix</option><option value="free">Gratuit</option><option value="paid">Payant</option></select>
        <select aria-label="Certificat" className="form-control" defaultValue={parameters.get("certificate") ?? ""} name="certificate"><option value="">Tous les packs</option><option value="1">Avec certificat</option></select>
        <select aria-label="Tri" className="form-control" defaultValue={parameters.get("sort") ?? ""} name="sort"><option value="">Plus récents</option><option value="title">Titre</option><option value="price_asc">Prix croissant</option><option value="price_desc">Prix décroissant</option></select>
        {parameters.get("category") ? <input name="category" type="hidden" value={parameters.get("category") ?? ""} /> : null}
        <button aria-label="Appliquer les filtres" className="btn btn-primary" type="submit"><Icon name="search-normal" size={19} /><span>Filtrer</span></button>
        {hasFilters ? <Link className="btn btn-outline-primary" href="/bundles"><Icon name="close-circle" size={19} /><span>Réinitialiser</span></Link> : null}
      </Form>
      <div aria-live="polite" className="store-catalog__count mt-16"><strong>{catalog.pagination.total.toLocaleString("fr-FR")}</strong> pack{catalog.pagination.total > 1 ? "s" : ""}</div>
      {catalog.bundles.length ? <div className="row">{catalog.bundles.map((bundle) => <BundleCard bundle={bundle} key={bundle.public_id} />)}</div> : <div className="bg-white rounded-16 p-40 mt-24 text-center text-gray-500"><Icon className="text-primary mb-8" name="search-status" size={36} /><h2 className="font-16">Aucun pack trouvé</h2><p className="font-12 mt-8 mb-0">Modifiez la recherche ou réinitialisez les filtres.</p></div>}
      <Pagination current={catalog.pagination.current_page} last={catalog.pagination.last_page} parameters={parameters} perPage={catalog.pagination.per_page} total={catalog.pagination.total} />
    </div>
  </main>;
}

function BundleCard({ bundle }: { bundle: LearningBundle }) {
  const image = bundleAssetURL(bundle.thumbnail || bundle.cover_image);
  return <div className="col-12 col-md-6 mt-24"><Link className="text-decoration-none d-block h-100" href={`/bundles/${bundle.slug}`}><article className="bundle-card position-relative h-100"><div className="course-grid-card-1__mask" /><div className="position-relative bg-white rounded-16 z-index-2 h-100 overflow-hidden"><div className="bundle-card__image position-relative bg-gray-200"><ResilientImage alt={bundle.title} className="img-cover" fallback={<span className="d-flex-center h-100 text-primary"><Icon name="category-2" size={42} /></span>} fill sizes="(max-width: 767px) 100vw, 380px" src={image} unoptimized /></div><div className="p-16 d-flex flex-column bundle-card__body"><div className="d-flex align-items-center justify-content-between"><span className="store-product__format">{bundle.metrics.courses} cours</span>{bundle.certificate ? <span className="d-flex align-items-center font-10 text-primary"><Icon name="medal" size={15} /><span className="ml-4">Certificat</span></span> : null}</div><h2 className="font-16 font-weight-bold text-dark mt-8">{bundle.title}</h2><p className="bundle-card__summary text-gray-500 mt-6">{plainText(bundle.summary ?? "")}</p><div className="d-flex align-items-center mt-auto"><div className="size-32 rounded-circle bg-primary-20 d-flex-center"><Icon className="text-primary" name="teacher" size={18} /></div><div className="d-flex flex-column ml-4"><span className="font-12 font-weight-bold text-dark">{bundle.teacher.display_name}</span>{bundle.category ? <span className="font-10 text-gray-500">{bundle.category.title}</span> : null}</div></div><div className="d-flex align-items-center justify-content-between mt-12 pt-12 border-top-gray-100"><span className="d-flex align-items-center font-12 text-gray-500"><Icon name="clock-1" size={16} /><span className="ml-4">{formatDuration(bundle.metrics.duration_minutes)}</span></span><strong className="font-15 text-primary">{formatBundlePrice(bundle)}</strong></div></div></div></article></Link></div>;
}

function Pagination({ current, last, parameters, perPage, total }: { current: number; last: number; parameters: URLSearchParams; perPage: number; total: number }) {
  if (last <= 1) return null;
  const hrefFor = (page: number) => { const next = new URLSearchParams(parameters); next.set("page", String(page)); next.delete("locale"); next.delete("per_page"); return `/bundles?${next.toString()}` as const; };
  const start = (current - 1) * perPage + 1;
  const end = Math.min(current * perPage, total);
  return <div className="position-relative d-flex flex-column flex-lg-row align-items-center justify-content-lg-center w-100 p-16 border-top-gray-200 mt-16"><div className="design1-pagination__display-stat text-gray-400 font-14 pl-lg-16">Affichage de {start} à {end} sur {total}</div><ul className="design1-pagination mt-12 mt-lg-0"><li className={`page-item ${current === 1 ? "disabled" : ""}`}>{current === 1 ? <span className="page-link">‹</span> : <Link className="page-link" href={hrefFor(current - 1)}>‹</Link>}</li>{Array.from({ length: last }, (_, index) => index + 1).map((page) => <li className={`page-item ${page === current ? "active" : ""}`} key={page}>{page === current ? <span className="page-link">{page}</span> : <Link className="page-link" href={hrefFor(page)}>{page}</Link>}</li>)}<li className={`page-item ${current === last ? "disabled" : ""}`}>{current === last ? <span className="page-link">›</span> : <Link className="page-link" href={hrefFor(current + 1)}>›</Link>}</li></ul></div>;
}

function formatDuration(minutes: number) { const hours = Math.floor(minutes / 60); const rest = minutes % 60; return hours ? `${hours} h${rest ? ` ${rest} min` : ""}` : `${rest} min`; }
function plainText(value: string) { return value.replace(/<[^>]*>/g, " ").replace(/\s+/g, " ").trim(); }
