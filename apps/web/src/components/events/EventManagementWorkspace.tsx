"use client";

import type { Route } from "next";
import Link from "next/link";
import { Icon } from "@/components/theme/Icon";
import type { ManagedEventPage } from "@/lib/event-management-api";

const labels = { draft: "Brouillon", pending: "En vérification", published: "Publié", rejected: "À corriger", unpublished: "Dépublié", canceled: "Annulé" };

export function EventManagementWorkspace({ initial }: { initial: ManagedEventPage }) {
  const counts = initial.items.reduce<Record<string, number>>((result, item) => ({ ...result, [item.status]: (result[item.status] ?? 0) + 1 }), {});
  return <div className="event-manager">
    <header className="store-manager__hero bg-white rounded-24 p-24"><span className="store-manager__hero-icon"><Icon name="calendar" size={27}/></span><div><span className="font-11 text-gray-500 text-uppercase">Organisation événementielle</span><h1 className="font-24 mb-2">Mes événements</h1><p className="font-12 text-gray-500 mb-0">Préparez les billets, intervenants et informations avant la validation éditoriale.</p></div><Link className="btn btn-primary ml-auto" href="/panel/events/new"><Icon name="add-square" size={19}/><span className="ml-6">Nouvel événement</span></Link></header>
    <div className="store-manager__stats mt-16">{(["draft","pending","published","rejected"] as const).map((status)=><div className="bg-white rounded-16 p-16" key={status}><span>{labels[status]}</span><strong>{counts[status] ?? 0}</strong></div>)}</div>
    <section className="event-manager__list mt-16">{initial.items.length?initial.items.map((item)=><article className="bg-white rounded-16 p-18" key={item.public_id}><span className="event-manager__item-icon"><Icon name={item.type === "online" ? "video" : "location"} size={24}/></span><div className="event-manager__item-body"><div><h2>{item.title}</h2><span className={`store-manager__status is-${item.status}`}>{labels[item.status]}</span></div><p>{item.summary || "Aucun résumé."}</p><small>{item.starts_at ? new Intl.DateTimeFormat("fr-FR", { dateStyle:"medium", timeStyle:"short" }).format(new Date(item.starts_at)) : "Date à définir"} · {item.tickets.length} billet{item.tickets.length > 1 ? "s" : ""} · {item.sales_count} vente{item.sales_count > 1 ? "s" : ""}</small>{item.reviewer_message?<div className="store-manager__feedback"><Icon name="message-question" size={17}/><span>{item.reviewer_message}</span></div>:null}</div><div className="store-manager__actions"><Link aria-label={`Modifier ${item.title}`} href={item.editor_path as Route} title="Modifier"><Icon name="edit-2" size={20}/></Link>{item.status === "published"?<Link aria-label={`Voir ${item.title}`} href={item.public_path as Route} title="Voir la page publique"><Icon name="eye" size={20}/></Link>:null}<Link aria-label={`Contrôler les billets de ${item.title}`} href={`/panel/events/check-in?event=${item.public_id}` as Route} title="Contrôler les entrées"><Icon name="ticket" size={20}/></Link></div></article>):<div className="bg-white rounded-24 p-40 text-center"><Icon name="calendar" size={42}/><h2 className="font-20 mt-12">Aucun événement</h2><p className="font-12 text-gray-500">Créez votre premier événement depuis cet espace.</p></div>}</section>
  </div>;
}
