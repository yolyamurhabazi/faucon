"use client";

import type { Route } from "next";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useRef, useState, useTransition, type FormEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import type { CommerceProductFulfillment } from "@/lib/commerce-api";

export interface FulfillmentFilters { status: string; page: number; }
interface InitialData { items: CommerceProductFulfillment[]; pagination: { current_page: number; last_page: number; per_page: number; total: number }; }
interface Envelope { success: boolean; data?: CommerceProductFulfillment; error?: { message?: string }; }
const labels: Record<CommerceProductFulfillment["status"], string> = { pending: "À préparer", processing: "En préparation", shipped: "Expédié", delivered: "Livré" };

export function ProductFulfillmentWorkspace({ initial, filters }: { initial: InitialData; filters: FulfillmentFilters }) {
  const router = useRouter();
  const [items, setItems] = useState(initial.items), [busy, setBusy] = useState(""), [message, setMessage] = useState("");
  const [pendingNavigation, startTransition] = useTransition();
  const keys = useRef<Record<string, string>>({});
  const filter = (event: FormEvent<HTMLFormElement>) => { event.preventDefault(); const status = String(new FormData(event.currentTarget).get("status") ?? ""); startTransition(() => router.push(`/panel/products/fulfillments${status ? `?status=${status}` : ""}` as Route)); };
  const update = async (item: CommerceProductFulfillment, status: "processing" | "shipped" | "delivered") => {
    const operation = `${item.public_id}:${status}`; if (busy) return; keys.current[operation] ||= crypto.randomUUID(); setBusy(operation); setMessage("");
    try {
      const response = await fetch(`/api/v3/me/product-fulfillments/${item.public_id}`, { method: "PATCH", credentials: "same-origin", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": keys.current[operation] }, body: JSON.stringify({ status }) });
      const payload = await response.json() as Envelope; if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "La livraison n’a pas pu être mise à jour.");
      delete keys.current[operation]; setItems((current) => current.map((value) => value.public_id === item.public_id ? payload.data! : value)); setMessage(`Commande ${item.order_reference} : ${labels[payload.data.status].toLowerCase()}.`); router.refresh();
    } catch (caught) { setMessage(caught instanceof Error ? caught.message : "La livraison n’a pas pu être mise à jour."); }
    finally { setBusy(""); }
  };
  return <section aria-busy={Boolean(busy) || pendingNavigation} className="product-fulfillments">
    <header className="commerce-report-hero bg-white rounded-16 p-24"><div><span className="font-12 text-gray-500 text-uppercase">Boutique professionnelle</span><h1 className="font-24 font-weight-bold mb-0">Livraisons produits</h1><p className="font-13 text-gray-500 mt-8 mb-0">Préparez et suivez uniquement les commandes physiques de vos propres produits.</p></div><span className="commerce-report-hero__icon"><Icon name="shopping-bag" size={28}/></span></header>
    {message ? <p aria-live="polite" className="store-manager__notice mt-16" role="status">{message}</p> : null}
    <form className="commerce-report-filters bg-white rounded-16 p-16 mt-16" method="get" onSubmit={filter}><label><span>État</span><select defaultValue={filters.status} name="status"><option value="">Toutes les livraisons</option><option value="pending">À préparer</option><option value="processing">En préparation</option><option value="shipped">Expédiées</option><option value="delivered">Livrées</option></select></label><button className="btn btn-primary" disabled={pendingNavigation} type="submit"><Icon name="search-status" size={18}/><span className="ml-6">Appliquer</span></button>{filters.status ? <Link className="font-13 text-primary" href="/panel/products/fulfillments">Réinitialiser</Link> : null}</form>
    {items.length ? <div className="product-fulfillments__list mt-16">{items.map((item) => <FulfillmentCard busy={busy} item={item} key={item.public_id} onUpdate={update}/>)}</div> : <div className="bg-white rounded-16 p-40 mt-16 text-center"><Icon name="shopping-bag" size={44}/><h2 className="font-18 mt-12">Aucune livraison</h2><p className="font-13 text-gray-500 mb-0">Les commandes payées de vos produits physiques apparaîtront ici.</p></div>}
    <Pagination filters={filters} page={initial.pagination.current_page} pages={initial.pagination.last_page}/>
  </section>;
}

function FulfillmentCard({ item, busy, onUpdate }: { item: CommerceProductFulfillment; busy: string; onUpdate: (item: CommerceProductFulfillment, status: "processing" | "shipped" | "delivered") => Promise<void> }) {
  const address = item.shipping_address; const actions: Array<{ status: "processing" | "shipped" | "delivered"; label: string; icon: "task-square" | "send-2" | "tick-circle" }> = item.status === "pending" ? [{ status: "processing", label: "Préparer", icon: "task-square" }, { status: "shipped", label: "Expédier", icon: "send-2" }] : item.status === "processing" ? [{ status: "shipped", label: "Expédier", icon: "send-2" }] : item.status === "shipped" ? [{ status: "delivered", label: "Marquer livrée", icon: "tick-circle" }] : [];
  return <article className="product-fulfillment-card bg-white rounded-16 p-18"><div className="product-fulfillment-card__head"><span className="product-fulfillment-card__icon"><Icon name="shopping-bag" size={23}/></span><div><h2>{item.product_title}</h2><p>Commande {item.order_reference} · {item.quantity} article{item.quantity > 1 ? "s" : ""}</p></div><span className={`product-fulfillment-card__status is-${item.status}`}>{labels[item.status]}</span></div><div className="product-fulfillment-card__body"><section><h3><Icon name="profile-circle" size={17}/> Acheteur</h3><strong>{item.buyer_name}</strong><span>{address.recipient}</span><a href={`tel:${address.phone}`}>{address.phone}</a></section><address><h3><Icon name="location" size={17}/> Adresse de livraison</h3><span>{address.address_line_1}</span>{address.address_line_2 ? <span>{address.address_line_2}</span> : null}<span>{[address.postal_code, address.city].filter(Boolean).join(" ")}</span>{address.region ? <span>{address.region}</span> : null}<strong>{address.country_code}</strong></address></div><div className="product-fulfillment-card__footer"><small>Mis à jour le {formatDate(item.updated_at)}</small><div>{actions.map((action) => <button className="btn btn-primary btn-sm" disabled={Boolean(busy)} key={action.status} onClick={() => void onUpdate(item, action.status)} type="button"><Icon name={busy === `${item.public_id}:${action.status}` ? "refresh-2" : action.icon} size={17}/><span className="ml-6">{action.label}</span></button>)}</div></div></article>;
}

function Pagination({ filters, page, pages }: { filters: FulfillmentFilters; page: number; pages: number }) { if (pages <= 1) return null; const href = (target: number) => `/panel/products/fulfillments?${new URLSearchParams({ ...(filters.status ? { status: filters.status } : {}), page: String(target) })}` as Route; return <nav aria-label="Pagination des livraisons" className="d-flex align-items-center justify-content-center gap-8 mt-20">{page > 1 ? <Link className="btn btn-outline-primary btn-sm" href={href(page - 1)}>Précédent</Link> : null}<span className="font-13 text-gray-500">Page {page} sur {pages}</span>{page < pages ? <Link className="btn btn-outline-primary btn-sm" href={href(page + 1)}>Suivant</Link> : null}</nav>; }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function formatDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short", timeZone: "Africa/Johannesburg" }).format(new Date(value)); }
