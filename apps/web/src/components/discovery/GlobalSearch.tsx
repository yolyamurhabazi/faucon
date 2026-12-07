"use client";

import type { Route } from "next";
import Link from "next/link";
import { useEffect, useMemo, useRef, useState, type FormEvent } from "react";

import { Icon, type IconName } from "@/components/theme/Icon";
import type { GlobalSearchEnvelope, GlobalSearchPage, GlobalSearchResult, GlobalSearchType } from "@/lib/discovery-types";

const labels: Record<GlobalSearchType, string> = {
  courses: "Cours", research: "Recherche", jobs: "Emplois", profiles: "Portfolios",
  bundles: "Packs de cours", blog: "Blog", forums: "Forums", events: "Événements", instructors: "Formateurs", organizations: "Organisations", projects: "Projets", startups: "Startups", products: "Produits",
};
const icons: Record<GlobalSearchType, IconName> = {
  courses: "book-1", research: "archive-book", jobs: "briefcase", profiles: "profile-2user",
  bundles: "category-2", blog: "note-2", forums: "messages", events: "calendar", instructors: "teacher", organizations: "building-4", projects: "folder-open", startups: "building-4", products: "shopping-bag",
};
const typeOrder = Object.keys(labels) as GlobalSearchType[];

export function GlobalSearch({ initial, initialType = "" }: { initial: GlobalSearchPage; initialType?: string }) {
  const [query, setQuery] = useState(initial.query);
  const [selectedType, setSelectedType] = useState<GlobalSearchType | "">(isSearchType(initialType) ? initialType : "");
  const [page, setPage] = useState(initial);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const initialRender = useRef(true);
  const controller = useRef<AbortController | null>(null);

  useEffect(() => () => controller.current?.abort(), []);
  useEffect(() => {
    if (initialRender.current) {
      initialRender.current = false;
      return;
    }
    const timer = window.setTimeout(() => void search(query), 280);
    return () => window.clearTimeout(timer);
    // The type selector filters the already grouped result locally.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [query]);

  const visibleGroups = useMemo(() => selectedType ? page.groups.filter((group) => group.type === selectedType) : page.groups, [page.groups, selectedType]);
  const counts = useMemo(() => new Map(page.groups.map((group) => [group.type, group.count])), [page.groups]);

  async function search(value: string) {
    const normalized = value.trim().slice(0, 200);
    updateAddress(normalized, selectedType);
    if ([...normalized].length < 2) {
      controller.current?.abort();
      setPage({ query: normalized, total: 0, groups: [] });
      setLoading(false);
      setError("");
      return;
    }
    controller.current?.abort();
    const nextController = new AbortController();
    controller.current = nextController;
    setLoading(true);
    setError("");
    try {
      const parameters = new URLSearchParams({ q: normalized, locale: "fr", per_type: "6" });
      const response = await fetch(`/api/v3/search?${parameters}`, { cache: "no-store", credentials: "same-origin", signal: nextController.signal });
      const payload = await response.json() as GlobalSearchEnvelope;
      if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Recherche indisponible.");
      setPage(payload.data);
    } catch (cause) {
      if ((cause as Error).name !== "AbortError") setError(cause instanceof Error ? cause.message : "Recherche indisponible.");
    } finally {
      if (controller.current === nextController) setLoading(false);
    }
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    void search(query);
  }

  function selectType(value: GlobalSearchType | "") {
    setSelectedType(value);
    updateAddress(query.trim(), value);
  }

  return <section className="global-search">
    <header className="global-search__hero">
      <span className="global-search__eyebrow"><Icon name="search-normal" size={17}/>Recherche globale</span>
      <h1>Trouvez tout depuis un seul espace</h1>
      <p>Cours, publications, opportunités, talents, projets, startups et produits sont recherchés ensemble, sans exposer les contenus privés.</p>
      <form className="global-search__form" onSubmit={submit} role="search">
        <Icon name="search-normal" size={22}/>
        <input aria-label="Recherche globale" autoComplete="off" autoFocus maxLength={200} onChange={(event) => setQuery(event.target.value)} placeholder="Compétence, sujet, métier, projet…" type="search" value={query}/>
        <button className="btn btn-primary" disabled={loading || [...query.trim()].length < 2} type="submit">{loading ? "Recherche…" : "Rechercher"}</button>
      </form>
    </header>

    <nav aria-label="Types de résultats" className="global-search__tabs">
      <button aria-pressed={selectedType === ""} className={selectedType === "" ? "is-active" : ""} onClick={() => selectType("")} type="button"><Icon name="category-2" size={18}/><span>Tout</span>{page.total > 0 ? <b>{page.total}</b> : null}</button>
      {typeOrder.map((type) => <button aria-pressed={selectedType === type} className={selectedType === type ? "is-active" : ""} key={type} onClick={() => selectType(type)} type="button"><Icon name={icons[type]} size={18}/><span>{labels[type]}</span>{counts.get(type) ? <b>{counts.get(type)}</b> : null}</button>)}
    </nav>

    {error ? <div className="alert alert-danger" role="alert">{error}</div> : null}
    {loading ? <div aria-label="Recherche en cours" className="global-search__loading"><span/><span/><span/></div> : null}
    {!loading && [...query.trim()].length < 2 ? <Empty icon="search-normal" title="Saisissez au moins deux caractères" text="Les résultats apparaîtront automatiquement pendant votre saisie."/> : null}
    {!loading && [...query.trim()].length >= 2 && !error && visibleGroups.length === 0 ? <Empty icon="search-status" title="Aucun résultat public" text="Essayez un terme plus général ou consultez un autre espace."/> : null}

    {!loading ? visibleGroups.map((group) => <section className="global-search__group" key={group.type}>
      <header><h2><Icon name={icons[group.type]} size={21}/>{labels[group.type]}</h2><span>{group.count} résultat{group.count > 1 ? "s" : ""}</span></header>
      <div className="global-search__grid">{group.items.map((item) => <ResultCard item={item} key={`${item.type}-${item.public_id}`}/>)}</div>
      {group.count > group.items.length ? <Link className="global-search__more" href={moduleSearchURL(group.type, query) as Route}>Voir les {group.count} résultats dans {labels[group.type].toLowerCase()}<Icon name="arrow-right-3" size={16}/></Link> : null}
    </section>) : null}
  </section>;
}

function ResultCard({ item }: { item: GlobalSearchResult }) {
  return <Link className="global-search-card" href={item.canonical_url as Route}>
    <span className="global-search-card__icon"><Icon name={icons[item.type]} size={24}/></span>
    <span className="global-search-card__body"><small>{labels[item.type]}{item.meta ? ` · ${item.meta}` : ""}</small><strong>{item.title}</strong>{item.summary ? <span>{item.summary}</span> : null}</span>
    <Icon className="global-search-card__arrow" name="arrow-right-3" size={18}/>
  </Link>;
}

function Empty({ icon, title, text }: { icon: IconName; title: string; text: string }) {
  return <div className="global-search__empty"><Icon name={icon} size={40}/><strong>{title}</strong><span>{text}</span></div>;
}

function isSearchType(value: string): value is GlobalSearchType {
  return typeOrder.includes(value as GlobalSearchType);
}

function updateAddress(query: string, type: GlobalSearchType | "") {
  const parameters = new URLSearchParams();
  if (query) parameters.set("q", query);
  if (type) parameters.set("type", type);
  const target = parameters.size ? `/search?${parameters}` : "/search";
  window.history.replaceState(window.history.state, "", target);
}

function moduleSearchURL(type: GlobalSearchType, query: string) {
  const paths: Record<GlobalSearchType, string> = { courses: "/classes", bundles: "/bundles", blog: "/blog", forums: "/forums/search", events: "/events", research: "/research", jobs: "/jobs", profiles: "/portfolios", instructors: "/instructors", organizations: "/organizations", projects: "/projects", startups: "/startups", products: "/products" };
  return `${paths[type]}?search=${encodeURIComponent(query)}`;
}
