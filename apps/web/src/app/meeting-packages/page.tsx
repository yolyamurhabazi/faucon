import type { Metadata, Route } from "next";
import Form from "next/form";
import Link from "next/link";

import { MeetingPackagePurchaseButton } from "@/components/meetings/MeetingPackagePurchaseButton";
import { ResilientImage } from "@/components/theme/ResilientImage";
import { Icon } from "@/components/theme/Icon";
import { getMeetingPackageCatalog, meetingPackageAssetURL, normalizedMeetingPackageParameters, type MeetingPackageSearchParameters, type PublicMeetingPackage } from "@/lib/meeting-package-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Forfaits de rendez-vous", description: "Réservez des séances d’accompagnement avec les experts de la plateforme.", alternates: { canonical: "/meeting-packages" } };

export default async function MeetingPackagesPage({ searchParams }: { searchParams: Promise<MeetingPackageSearchParameters> }) {
  const raw = await searchParams;
  const catalog = await getMeetingPackageCatalog(raw);
  const parameters = normalizedMeetingPackageParameters(raw);
  const hasFilters = Array.from(parameters.keys()).some((key) => !["locale", "per_page"].includes(key));
  return <main className="pb-120">
    <section className="meeting-package-catalog__hero"><span><Icon name="calendar" size={32} /></span><div><small>ACCOMPAGNEMENT PERSONNALISÉ</small><h1>Forfaits de rendez-vous</h1><p>Choisissez un expert, activez votre forfait et organisez toutes vos séances depuis votre tableau de bord.</p></div></section>
    <div className="container mt-24">
      <Form action="/meeting-packages" className="store-catalog__filters" role="search">
        <div className="public-catalog-search__field"><Icon name="search-normal" size={21} /><input aria-label="Rechercher un forfait" className="form-control" defaultValue={parameters.get("search") ?? parameters.get("q") ?? ""} maxLength={200} name="search" placeholder="Forfait, expert ou spécialité…" type="search" /></div>
        <select aria-label="Tarification" className="form-control" defaultValue={parameters.get("pricing") ?? ""} name="pricing"><option value="">Tous les prix</option><option value="free">Gratuits</option><option value="paid">Payants</option></select>
        <select aria-label="Tri" className="form-control" defaultValue={parameters.get("sort") ?? ""} name="sort"><option value="">Plus récents</option><option value="popular">Plus réservés</option><option value="title">Titre</option><option value="price_asc">Prix croissant</option><option value="price_desc">Prix décroissant</option></select>
        <button className="btn btn-primary" type="submit"><Icon name="search-normal" size={18} /><span>Filtrer</span></button>
        {hasFilters ? <Link className="btn btn-outline-primary" href="/meeting-packages"><Icon name="close-circle" size={18} /><span>Réinitialiser</span></Link> : null}
      </Form>
      <div aria-live="polite" className="store-catalog__count mt-16"><strong>{catalog.pagination.total.toLocaleString("fr-FR")}</strong> forfait{catalog.pagination.total > 1 ? "s" : ""}</div>
      {catalog.packages.length ? <div className="row">{catalog.packages.map((item) => <MeetingPackageCard item={item} key={item.public_id} />)}</div> : <section className="bg-white rounded-20 p-40 mt-24 text-center text-gray-500"><Icon className="text-primary" name="calendar" size={40} /><h2 className="font-18 mt-12">Aucun forfait trouvé</h2><p className="font-12 mt-6 mb-0">Modifiez les filtres ou revenez prochainement.</p></section>}
      <Pagination current={catalog.pagination.current_page} last={catalog.pagination.last_page} parameters={parameters} />
    </div>
  </main>;
}

function MeetingPackageCard({ item }: { item: PublicMeetingPackage }) {
  const icon = meetingPackageAssetURL(item.icon_url);
  const avatar = meetingPackageAssetURL(item.creator.avatar_url);
  const creatorPath = item.creator.username ? (`/users/${item.creator.username}/profile` as Route) : null;
  return <div className="col-12 col-md-6 mt-24"><article className="meeting-package-card bg-white rounded-20 h-100">
    <div className="meeting-package-card__visual">{icon ? <ResilientImage alt="" className="img-cover" fallback={<Icon name="calendar" size={44} />} fill sizes="(max-width: 767px) 100vw, 380px" src={icon} unoptimized /> : <Icon name="calendar" size={44} />}{item.discount_percent > 0 ? <span>−{item.discount_percent}%</span> : null}</div>
    <div className="meeting-package-card__body"><div className="meeting-package-card__creator">{avatar ? <ResilientImage alt="" fallback={<span><Icon name="profile-circle" size={21} /></span>} height={42} src={avatar} unoptimized width={42} /> : <span><Icon name="profile-circle" size={21} /></span>}<div>{creatorPath ? <Link href={creatorPath}>{item.creator.name}</Link> : <strong>{item.creator.name}</strong>}<small>{item.sales_count} réservation{item.sales_count > 1 ? "s" : ""}</small></div></div>
      <h2>{item.title}</h2>
      <div className="meeting-package-card__metrics"><span><Icon name="video-play" size={17} />{item.session_count} séance{item.session_count > 1 ? "s" : ""}</span><span><Icon name="clock-1" size={17} />{item.session_duration_minutes} min</span><span><Icon name="calendar" size={17} />{formatValidity(item.duration_quantity, item.duration_unit)}</span></div>
      <div className="meeting-package-card__footer"><div>{item.discount_percent > 0 ? <del>{formatMoney(item.original_price_minor, item.currency)}</del> : null}<strong>{item.price_minor === 0 ? "Gratuit" : formatMoney(item.price_minor, item.currency)}</strong></div><MeetingPackagePurchaseButton free={item.price_minor === 0} identifier={item.public_id} /></div>
    </div>
  </article></div>;
}

function Pagination({ current, last, parameters }: { current: number; last: number; parameters: URLSearchParams }) {
  if (last <= 1) return null;
  const href = (page: number) => { const next = new URLSearchParams(parameters); next.set("page", String(page)); next.delete("locale"); next.delete("per_page"); return `/meeting-packages?${next}` as const; };
  return <nav aria-label="Pagination des forfaits" className="d-flex-center mt-24"><ul className="design1-pagination"><li className={`page-item ${current === 1 ? "disabled" : ""}`}>{current === 1 ? <span className="page-link">‹</span> : <Link className="page-link" href={href(current - 1)}>‹</Link>}</li>{Array.from({ length: last }, (_, index) => index + 1).map((page) => <li className={`page-item ${page === current ? "active" : ""}`} key={page}>{page === current ? <span className="page-link">{page}</span> : <Link className="page-link" href={href(page)}>{page}</Link>}</li>)}<li className={`page-item ${current === last ? "disabled" : ""}`}>{current === last ? <span className="page-link">›</span> : <Link className="page-link" href={href(current + 1)}>›</Link>}</li></ul></nav>;
}

function formatMoney(amount: number, currency: string) { return new Intl.NumberFormat("fr-FR", { style: "currency", currency }).format(amount / 100); }
function formatValidity(quantity: number, unit: PublicMeetingPackage["duration_unit"]) {
  const labels = { day: ["jour", "jours"], week: ["semaine", "semaines"], month: ["mois", "mois"], year: ["an", "ans"] } as const;
  return `${quantity} ${labels[unit][quantity > 1 ? 1 : 0]}`;
}
