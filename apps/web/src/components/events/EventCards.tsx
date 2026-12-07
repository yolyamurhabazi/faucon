import type { Route } from "next";
import Link from "next/link";

import { Icon } from "@/components/theme/Icon";
import { ResilientImage } from "@/components/theme/ResilientImage";
import { eventAssetURL } from "@/lib/event-api";
import type { CommunityEvent, EventPagination } from "@/lib/event-types";

export function EventCard({ item }: { item: CommunityEvent }) {
  const image = eventAssetURL(item.thumbnail || item.cover);
  return <div className="col-12 col-md-6 mt-24"><Link className="event-native-card bg-white rounded-20" href={`/events/${item.slug}` as Route}>
    <span className="event-native-card__media"><ResilientImage alt={item.title} className="img-cover" fallback={<span className="event-native-card__fallback"><Icon name="calendar" size={44} /></span>} fill sizes="(max-width: 767px) 100vw, 380px" src={image} unoptimized /><span className="event-native-card__type"><Icon name={item.type === "online" ? "video-play" : "location"} size={14} />{item.type === "online" ? "En ligne" : "En présentiel"}</span></span>
    <span className="event-native-card__body"><span className="event-native-card__date"><Icon name="calendar-tick" size={17} />{formatEventDate(item.starts_at, item.timezone)}</span><strong>{item.title}</strong><span className="event-native-card__summary">{plainText(item.summary || item.subtitle || "")}</span><span className="event-native-card__meta"><span><Icon name="profile-circle" size={17} />{item.creator.display_name}</span><b>{formatPrice(item.price.minimum_minor, item.price.maximum_minor, item.price.currency)}</b></span></span>
  </Link></div>;
}

export function EventPaginationLinks({ pagination, parameters }: { pagination: EventPagination; parameters: URLSearchParams }) {
  if (pagination.last_page <= 1) return null;
  const hrefFor = (page: number) => { const next = new URLSearchParams(parameters); next.set("page", String(page)); next.delete("locale"); next.delete("per_page"); return `/events?${next}` as Route; };
  return <nav aria-label="Pagination des événements" className="event-pagination">
    {pagination.current_page > 1 ? <Link aria-label="Page précédente" href={hrefFor(pagination.current_page - 1)}><Icon name="arrow-left" size={18} /></Link> : <span aria-disabled="true"><Icon name="arrow-left" size={18} /></span>}
    <strong>Page {pagination.current_page} sur {pagination.last_page}</strong>
    {pagination.current_page < pagination.last_page ? <Link aria-label="Page suivante" href={hrefFor(pagination.current_page + 1)}><Icon name="arrow-right" size={18} /></Link> : <span aria-disabled="true"><Icon name="arrow-right" size={18} /></span>}
  </nav>;
}

export function formatEventDate(value: string | null, timezone = "UTC") {
  if (!value) return "Date à confirmer";
  try { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short", timeZone: timezone || "UTC" }).format(new Date(value)); }
  catch { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short" }).format(new Date(value)); }
}

export function formatPrice(minimum: number | null, maximum: number | null, currency: string) {
  if (minimum === null) return "Tarif à confirmer";
  if (minimum === 0 && (maximum === null || maximum === 0)) return "Gratuit";
  const format = (value: number) => new Intl.NumberFormat("fr-FR", { style: "currency", currency }).format(value / 100);
  return maximum !== null && maximum !== minimum ? `${format(minimum)} – ${format(maximum)}` : format(minimum);
}

export function plainText(value: string) { return value.replace(/<[^>]*>/g, " ").replace(/&nbsp;/gi, " ").replace(/\s+/g, " ").trim(); }
