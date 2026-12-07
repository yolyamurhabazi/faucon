import type { Metadata } from "next";
import Form from "next/form";
import Link from "next/link";

import { EventCard, EventPaginationLinks } from "@/components/events/EventCards";
import { Icon } from "@/components/theme/Icon";
import { getEventCatalog, getEventCategories, normalizedEventParameters } from "@/lib/event-api";
import type { EventSearchParameters } from "@/lib/event-types";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Événements", description: "Découvrez les événements, conférences et rencontres proposés par la communauté.", alternates: { canonical: "/events" } };

export default async function EventsPage({ searchParams }: { searchParams: Promise<EventSearchParameters> }) {
  const raw = await searchParams;
  const [catalog, categories] = await Promise.all([getEventCatalog(raw), getEventCategories()]);
  const parameters = normalizedEventParameters(raw);
  const hasFilters = Array.from(parameters.keys()).some((key) => !["locale", "per_page"].includes(key));
  return <main className="pb-120">
    <section className="event-catalog-hero"><span className="event-catalog-hero__icon"><Icon name="calendar" size={31} /></span><div><span>RENCONTRES & OPPORTUNITÉS</span><h1>Événements</h1><p>Participez aux conférences, ateliers et rencontres de la communauté.</p></div></section>
    <div className="container mt-24">
      <Form action="/events" className="event-catalog__filters" role="search">
        <div className="public-catalog-search__field"><Icon name="search-normal" size={21} /><input aria-label="Rechercher un événement" className="form-control" defaultValue={parameters.get("search") ?? parameters.get("q") ?? ""} maxLength={200} name="search" placeholder="Titre, intervenant, catégorie…" type="search" /></div>
        <select aria-label="Format" className="form-control" defaultValue={parameters.get("type") ?? ""} name="type"><option value="">Tous les formats</option><option value="online">En ligne</option><option value="in_person">En présentiel</option></select>
        <select aria-label="Période" className="form-control" defaultValue={parameters.get("timing") ?? ""} name="timing"><option value="">Toutes les dates</option><option value="upcoming">À venir</option><option value="ongoing">En cours</option><option value="past">Terminés</option></select>
        <select aria-label="Catégorie" className="form-control" defaultValue={parameters.get("category") ?? ""} name="category"><option value="">Toutes les catégories</option>{categories.map((category) => <option key={category.public_id} value={category.slug}>{category.title}</option>)}</select>
        <select aria-label="Tri" className="form-control" defaultValue={parameters.get("sort") ?? ""} name="sort"><option value="">Plus récents</option><option value="upcoming">Date la plus proche</option><option value="popular">Plus populaires</option><option value="title">Titre</option></select>
        <button className="btn btn-primary" type="submit"><Icon name="search-normal" size={18} /><span>Filtrer</span></button>{hasFilters ? <Link className="btn btn-outline-primary" href="/events"><Icon name="close-circle" size={18} /><span>Réinitialiser</span></Link> : null}
      </Form>
      <div aria-live="polite" className="store-catalog__count mt-16"><strong>{catalog.pagination.total.toLocaleString("fr-FR")}</strong> événement{catalog.pagination.total > 1 ? "s" : ""}</div>
      {catalog.events.length ? <div className="row">{catalog.events.map((item) => <EventCard item={item} key={item.public_id} />)}</div> : <div className="event-empty bg-white rounded-20"><Icon name="calendar" size={38} /><h2>Aucun événement trouvé</h2><p>Modifiez vos filtres ou revenez prochainement.</p></div>}
      <EventPaginationLinks pagination={catalog.pagination} parameters={parameters} />
    </div>
  </main>;
}
