"use client";

import type { Route } from "next";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useTransition, type FormEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import type { CommercePurchase } from "@/lib/commerce-api";

export interface PurchaseFilters { status: string; page: number; }
interface InitialData { items: CommercePurchase[]; pagination: { current_page: number; last_page: number; per_page: number; total: number }; }

export function PurchaseHistoryWorkspace({ initial, filters }: { initial: InitialData; filters: PurchaseFilters }) {
  const router = useRouter(); const [pending, startTransition] = useTransition();
  const submit = (event: FormEvent<HTMLFormElement>) => { event.preventDefault(); const status = String(new FormData(event.currentTarget).get("status") ?? ""); startTransition(() => router.push(`/panel/purchases${status ? `?status=${status}` : ""}` as Route)); };
  const active = initial.items.filter((item) => item.status === "active").length, refunded = initial.items.filter((item) => item.status === "refunded").length;
  return <section className="purchase-history" aria-busy={pending}>
    <header className="commerce-report-hero bg-white rounded-16 p-24"><div><span className="font-12 text-gray-500 text-uppercase">Finance personnelle</span><h1 className="font-24 font-weight-bold mb-0">Mes achats</h1><p className="font-13 text-gray-500 mt-8 mb-0">Retrouvez chaque cours, pack, produit et billet acheté, avec son état financier.</p></div><span className="commerce-report-hero__icon"><Icon name="shopping-bag" size={28} /></span></header>
    <div className="commerce-report-stats mt-16"><ReportStat icon="receipt-item" label="Achats affichés" value={initial.pagination.total} /><ReportStat icon="tick-circle" label="Actifs sur cette page" value={active} tone="success" /><ReportStat icon="repeat" label="Remboursés sur cette page" value={refunded} tone="danger" /></div>
    <form className="commerce-report-filters bg-white rounded-16 p-16 mt-16" method="get" onSubmit={submit}><label><span>État</span><select defaultValue={filters.status} name="status"><option value="">Tous les achats</option><option value="active">Actifs</option><option value="refunded">Remboursés</option></select></label><button className="btn btn-primary" disabled={pending} type="submit"><Icon name="search-status" size={18} /><span className="ml-6">Appliquer</span></button>{filters.status ? <Link className="font-13 text-primary" href="/panel/purchases">Réinitialiser</Link> : null}</form>
    {initial.items.length ? <div className="purchase-history__list mt-16">{initial.items.map((item) => <PurchaseCard item={item} key={item.public_id} />)}</div> : <div className="bg-white rounded-16 p-40 mt-16 text-center"><Icon name="shopping-bag" size={44} /><h2 className="font-18 mt-12">Aucun achat trouvé</h2><p className="font-13 text-gray-500 mb-0">Vos achats validés apparaîtront ici.</p></div>}
    <PurchasePagination filters={filters} page={initial.pagination.current_page} pages={initial.pagination.last_page} />
  </section>;
}

function PurchaseCard({ item }: { item: CommercePurchase }) {
  const product = item.item_kind === "product";
  const bundle = item.item_kind === "bundle";
  const eventTicket = item.item_kind === "event_ticket";
  const title = product ? item.product_title || "Produit" : bundle ? item.bundle_title || "Pack de cours" : eventTicket ? `${item.event_title || "Événement"} — ${item.event_ticket_title || "Billet"}` : item.course_title;
  const href = (product ? `/products/${item.product_slug}` : bundle ? `/bundles/${item.bundle_slug}` : eventTicket ? `/events/${item.event_slug}` : `/course/${item.course_slug}`) as Route;
  const fulfillmentLabels: Record<string, string> = { available: "Téléchargement disponible", pending: "À préparer", processing: "En préparation", shipped: "Expédié", delivered: "Livré", refunded: "Remboursé", cancelled: "Annulé" };
  return <article className="purchase-card bg-white rounded-16 p-16"><span className="purchase-card__icon"><Icon name={product ? "shopping-bag" : bundle ? "category-2" : eventTicket ? "ticket" : "book-1"} size={25} /></span><div className="purchase-card__content"><div className="d-flex align-items-start justify-content-between gap-12"><div><h2>{title}</h2><p>{item.seller_name} · {formatDate(item.sold_at)}</p></div><span className={`commerce-status is-${item.status}`}>{item.status === "active" ? "Actif" : "Remboursé"}</span></div><div className="purchase-card__meta"><span>{item.order_reference ? `Commande ${item.order_reference}` : "Achat historique"}</span><strong>{formatMoney(item.total_minor, item.currency)}</strong></div>{product && item.fulfillment_status ? <p className="font-11 text-primary mt-8 mb-0"><Icon name={item.product_type === "virtual" ? "document-download" : "shopping-bag"} size={15} /> <span className="ml-4">{fulfillmentLabels[item.fulfillment_status] ?? item.fulfillment_status}</span></p> : null}{item.refunded_at ? <p className="purchase-card__refund"><Icon name="repeat" size={15} /> Remboursé le {formatDate(item.refunded_at)}</p> : null}<div className="d-flex flex-wrap gap-8">{eventTicket && item.status === "active" ? <Link className="btn btn-primary btn-sm" href="/panel/event-tickets"><Icon name="ticket" size={16} /><span className="ml-6">Afficher mon billet</span></Link> : null}{item.tax_document_ready && item.order_id ? <Link className="btn btn-outline-primary btn-sm" href={`/panel/orders/${item.order_id}/receipt` as Route}><Icon name="receipt-item" size={16} /><span className="ml-6">Reçu</span></Link> : null}<Link className="btn btn-outline-primary btn-sm" href={href}><Icon name="eye" size={16} /><span className="ml-6">{product ? "Voir le produit" : bundle ? "Voir le pack" : eventTicket ? "Voir l’événement" : "Voir le cours"}</span></Link></div></div></article>;
}

function ReportStat({ icon, label, value, tone = "primary" }: { icon: "receipt-item" | "tick-circle" | "repeat"; label: string; value: number; tone?: string }) { return <article className="commerce-report-stat bg-white rounded-16 p-16"><span className={`commerce-report-stat__icon is-${tone}`}><Icon name={icon} size={21} /></span><span>{label}</span><strong>{value}</strong></article>; }
function PurchasePagination({ filters, page, pages }: { filters: PurchaseFilters; page: number; pages: number }) { if (pages <= 1) return null; const href = (target: number) => `/panel/purchases?${new URLSearchParams({ ...(filters.status ? { status: filters.status } : {}), page: String(target) })}` as Route; return <nav aria-label="Pagination des achats" className="d-flex align-items-center justify-content-center gap-8 mt-20">{page > 1 ? <Link className="btn btn-outline-primary btn-sm" href={href(page - 1)}>Précédent</Link> : null}<span className="font-13 text-gray-500">Page {page} sur {pages}</span>{page < pages ? <Link className="btn btn-outline-primary btn-sm" href={href(page + 1)}>Suivant</Link> : null}</nav>; }
function formatMoney(amount: number, currency: string) { return new Intl.NumberFormat("fr-FR", { style: "currency", currency }).format(amount / 100); }
function formatDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeZone: "Africa/Johannesburg" }).format(new Date(value)); }
