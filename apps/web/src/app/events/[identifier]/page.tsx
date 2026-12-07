import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { EventActions } from "@/components/events/EventActions";
import { EventTicketPurchase } from "@/components/events/EventTicketPurchase";
import { formatEventDate, formatPrice, plainText } from "@/components/events/EventCards";
import { Icon } from "@/components/theme/Icon";
import { ResilientImage } from "@/components/theme/ResilientImage";
import { EventNotFoundError, eventAssetURL, getEvent } from "@/lib/event-api";

export const dynamic = "force-dynamic";
type Context = { params: Promise<{ identifier: string }> };

export async function generateMetadata({ params }: Context): Promise<Metadata> {
  try { const item = await getEvent((await params).identifier); return { title: item.title, description: plainText(item.seo_description || item.summary || item.subtitle || "").slice(0, 160), alternates: { canonical: item.canonical_path }, openGraph: { title: item.title, description: plainText(item.summary || item.subtitle || "").slice(0, 200), images: item.cover || item.thumbnail ? [eventAssetURL(item.cover || item.thumbnail)] : [] } }; }
  catch { return { title: "Événement introuvable" }; }
}

export default async function EventDetailPage({ params }: Context) {
  let item;
  try { item = await getEvent((await params).identifier); } catch (error) { if (error instanceof EventNotFoundError) notFound(); throw error; }
  const cover = eventAssetURL(item.cover || item.thumbnail);
  return <main className="event-detail pb-120">
    <article className="event-detail__hero bg-white rounded-20">
      <div className="event-detail__cover"><ResilientImage alt={item.title} className="img-cover" fallback={<span className="event-native-card__fallback"><Icon name="calendar" size={58} /></span>} fill priority sizes="(max-width: 991px) 100vw, 760px" src={cover} unoptimized /></div>
      <div className="event-detail__intro"><div className="event-detail__badges"><span><Icon name={item.type === "online" ? "video-play" : "location"} size={15} />{item.type === "online" ? "En ligne" : "En présentiel"}</span>{item.category ? <span>{item.category.title}</span> : null}</div><h1>{item.title}</h1>{item.subtitle ? <p>{plainText(item.subtitle)}</p> : null}<div className="event-detail__keyfacts"><span><Icon name="calendar-tick" size={20} /><b>{formatEventDate(item.starts_at, item.timezone)}</b></span><span><Icon name="clock-1" size={20} /><b>{item.duration_minutes ? `${item.duration_minutes} minutes` : "Durée à confirmer"}</b></span><span><Icon name="profile-circle" size={20} /><b>{item.creator.display_name}</b></span></div><EventActions identifier={item.public_id} title={item.title} /></div>
    </article>
    <div className="event-detail__grid">
      <div className="event-detail__main">
        <section className="event-detail__section bg-white rounded-20"><h2><Icon name="document" size={22} />À propos</h2><p>{plainText(item.description || item.summary || "Les informations détaillées seront bientôt disponibles.")}</p></section>
        {item.speakers.length ? <section className="event-detail__section bg-white rounded-20"><h2><Icon name="people" size={22} />Intervenants</h2><div className="event-speakers">{item.speakers.map((speaker) => <article key={speaker.public_id}><span className="event-speaker__avatar"><ResilientImage alt="" fallback={<Icon name="profile-circle" size={30} />} fill sizes="64px" src={eventAssetURL(speaker.image)} unoptimized /></span><div><strong>{speaker.name}</strong>{speaker.job_title ? <small>{speaker.job_title}</small> : null}{speaker.description ? <p>{plainText(speaker.description)}</p> : null}</div></article>)}</div></section> : null}
      </div>
      <aside className="event-detail__aside bg-white rounded-20"><h2>Billetterie</h2>{item.tickets.length ? item.tickets.map((ticket) => <article className="event-ticket" key={ticket.public_id}><div><strong>{ticket.title}</strong>{ticket.description ? <small>{plainText(ticket.description)}</small> : null}</div><b>{formatPrice(ticket.effective_price_minor, ticket.effective_price_minor, ticket.currency)}</b>{ticket.discount_percent && ticket.effective_price_minor < ticket.price_minor ? <del>{formatPrice(ticket.price_minor, ticket.price_minor, ticket.currency)}</del> : null}{ticket.available !== null ? <span>{ticket.available} place{ticket.available > 1 ? "s" : ""} disponible{ticket.available > 1 ? "s" : ""}</span> : null}<EventTicketPurchase available={ticket.available} ticketID={ticket.public_id} title={ticket.title} /></article>) : <p className="text-gray-500">Les billets ne sont pas encore disponibles.</p>}<div className="event-detail__aside-meta"><span><Icon name="people" size={18} />{item.metrics.sales} participant{item.metrics.sales > 1 ? "s" : ""}</span>{item.location?.address ? <span><Icon name="location" size={18} />{item.location.address}{item.location.zip_code ? ` · ${item.location.zip_code}` : ""}</span> : null}{item.certificate_enabled ? <span><Icon name="award" size={18} />Certificat disponible</span> : null}{item.support_enabled ? <span><Icon name="message-question" size={18} />Support inclus</span> : null}</div></aside>
    </div>
  </main>;
}
