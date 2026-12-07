import type { Metadata } from "next";
import Form from "next/form";
import Link from "next/link";

import { Icon } from "@/components/theme/Icon";
import { ResilientImage } from "@/components/theme/ResilientImage";
import { blogAssetURL, getBlogCatalog, getBlogCategories, normalizedBlogParameters, type BlogPost, type BlogSearchParameters } from "@/lib/blog-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Blog", description: "Conseils, actualités et ressources de la communauté.", alternates: { canonical: "/blog" } };

export default async function BlogPage({ searchParams }: { searchParams: Promise<BlogSearchParameters> }) {
  const raw = await searchParams;
  const [catalog, categories] = await Promise.all([getBlogCatalog(raw), getBlogCategories()]);
  const parameters = normalizedBlogParameters(raw);
  const search = parameters.get("search") ?? parameters.get("q") ?? "";
  const category = parameters.get("category") ?? "";
  const hasFilters = Array.from(parameters.keys()).some((key) => !["locale", "per_page"].includes(key));
  return <main className="pb-120">
    <section className="blog-catalog-hero"><div className="blog-catalog-hero__content"><span className="blog-catalog-hero__icon"><Icon name="note-2" size={30} /></span><div><span className="font-12 text-primary font-weight-bold">CONNAISSANCE & COMMUNAUTÉ</span><h1 className="font-28 font-weight-bold mt-4">Articles et ressources</h1><p className="font-13 text-gray-500 mt-6 mb-0">Découvrez les analyses, méthodes et retours d’expérience publiés sur la plateforme.</p></div></div></section>
    <div className="container mt-24">
      <Form action="/blog" className="blog-catalog__filters" role="search">
        <div className="public-catalog-search__field"><Icon name="search-normal" size={22} /><input aria-label="Rechercher dans le blog" autoComplete="off" className="form-control" defaultValue={search} maxLength={200} name="search" placeholder="Titre, sujet, auteur ou contenu…" type="search" /></div>
        <select aria-label="Catégorie" className="form-control" defaultValue={category} name="category"><option value="">Toutes les catégories</option>{categories.map((item) => <option key={item.public_id} value={item.slug}>{item.title}</option>)}</select>
        <select aria-label="Tri" className="form-control" defaultValue={parameters.get("sort") ?? ""} name="sort"><option value="">Plus récents</option><option value="popular">Plus consultés</option><option value="title">Titre</option></select>
        <button aria-label="Appliquer les filtres" className="btn btn-primary" type="submit"><Icon name="search-normal" size={19} /><span>Filtrer</span></button>
        {hasFilters ? <Link className="btn btn-outline-primary" href="/blog"><Icon name="close-circle" size={19} /><span>Réinitialiser</span></Link> : null}
      </Form>
      <div aria-live="polite" className="store-catalog__count mt-16"><strong>{catalog.pagination.total.toLocaleString("fr-FR")}</strong> article{catalog.pagination.total > 1 ? "s" : ""}</div>
      {catalog.posts.length ? <div className="row">{catalog.posts.map((post) => <BlogCard key={post.public_id} post={post} />)}</div> : <div className="bg-white rounded-16 p-40 mt-24 text-center text-gray-500"><Icon className="text-primary mb-8" name="search-status" size={38} /><h2 className="font-16">Aucun article trouvé</h2><p className="font-12 mt-8 mb-0">Modifiez votre recherche ou réinitialisez les filtres.</p></div>}
      <Pagination current={catalog.pagination.current_page} last={catalog.pagination.last_page} parameters={parameters} perPage={catalog.pagination.per_page} total={catalog.pagination.total} />
    </div>
  </main>;
}

function BlogCard({ post }: { post: BlogPost }) {
  const image = blogAssetURL(post.image);
  return <div className="col-12 col-md-6 mt-24"><Link className="text-decoration-none d-block h-100" href={`/blog/${post.slug}`}><article className="blog-native-card h-100 overflow-hidden bg-white rounded-16"><div className="blog-native-card__image position-relative bg-gray-200"><ResilientImage alt={post.title} className="img-cover" fallback={<span className="d-flex-center h-100 text-primary"><Icon name="note-2" size={42} /></span>} fill sizes="(max-width: 767px) 100vw, 380px" src={image} unoptimized />{post.category ? <span className="blog-native-card__category">{post.category.title}</span> : null}</div><div className="blog-native-card__body p-16 d-flex flex-column"><div className="d-flex align-items-center font-11 text-gray-500"><Icon name="calendar" size={15} /><span className="ml-4">{formatDate(post.created_at)}</span>{post.metrics.reading_time_minutes > 0 ? <><span className="mx-6">·</span><Icon name="clock-1" size={15} /><span className="ml-4">{post.metrics.reading_time_minutes} min</span></> : null}</div><h2 className="font-16 font-weight-bold text-dark mt-10">{post.title}</h2><p className="blog-native-card__summary text-gray-500 mt-6">{plainText(post.description || post.subtitle || "")}</p><div className="d-flex align-items-center justify-content-between mt-auto pt-12 border-top-gray-100"><span className="d-flex align-items-center"><span className="size-32 rounded-circle bg-primary-20 d-flex-center"><Icon className="text-primary" name="profile-circle" size={18} /></span><strong className="font-12 text-dark ml-6">{post.author.display_name}</strong></span><span className="d-flex align-items-center font-11 text-gray-500"><Icon name="eye" size={16} /><span className="ml-4">{post.metrics.views}</span></span></div></div></article></Link></div>;
}

function Pagination({ current, last, parameters, perPage, total }: { current: number; last: number; parameters: URLSearchParams; perPage: number; total: number }) {
  if (last <= 1) return null;
  const hrefFor = (page: number) => { const next = new URLSearchParams(parameters); next.set("page", String(page)); next.delete("locale"); next.delete("per_page"); return `/blog?${next.toString()}` as const; };
  const start = (current - 1) * perPage + 1; const end = Math.min(current * perPage, total);
  return <div className="position-relative d-flex flex-column flex-lg-row align-items-center justify-content-lg-center w-100 p-16 border-top-gray-200 mt-16"><div className="design1-pagination__display-stat text-gray-400 font-14 pl-lg-16">Affichage de {start} à {end} sur {total}</div><ul className="design1-pagination mt-12 mt-lg-0"><li className={`page-item ${current === 1 ? "disabled" : ""}`}>{current === 1 ? <span className="page-link">‹</span> : <Link className="page-link" href={hrefFor(current - 1)}>‹</Link>}</li>{Array.from({ length: last }, (_, index) => index + 1).map((page) => <li className={`page-item ${page === current ? "active" : ""}`} key={page}>{page === current ? <span className="page-link">{page}</span> : <Link className="page-link" href={hrefFor(page)}>{page}</Link>}</li>)}<li className={`page-item ${current === last ? "disabled" : ""}`}>{current === last ? <span className="page-link">›</span> : <Link className="page-link" href={hrefFor(current + 1)}>›</Link>}</li></ul></div>;
}

function formatDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { day: "numeric", month: "short", year: "numeric", timeZone: "UTC" }).format(new Date(value)); }
function plainText(value: string) { return value.replace(/<[^>]*>/g, " ").replace(/&nbsp;/gi, " ").replace(/\s+/g, " ").trim(); }
