"use client";

import type { Route } from "next";
import Link from "next/link";
import { useEffect, useRef, useState, type FormEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import type { CommerceOrder, CommercePaymentMethod, OnlinePaymentAvailability } from "@/lib/commerce-api";

const statusLabels: Record<CommerceOrder["status"], string> = {
  pending_payment: "En attente de paiement", processing: "Paiement en vérification", paid: "Payée", failed: "Paiement refusé",
  cancelled: "Annulée", expired: "Expirée", refunded: "Remboursée",
};

interface OrderEnvelope { success?: boolean; data?: CommerceOrder; error?: { message?: string }; }
interface OnlinePaymentEnvelope { success?: boolean; data?: { checkout_url?: string }; error?: { message?: string }; }

export function CheckoutWorkspace({ order: initialOrder, onlinePayment }: { order: CommerceOrder; onlinePayment: OnlinePaymentAvailability }) {
  const [order, setOrder] = useState(initialOrder);
  const [selected, setSelected] = useState(initialOrder.payment_methods[0]?.account_id ?? "");
  const [busy, setBusy] = useState(false), [onlineBusy, setOnlineBusy] = useState(false), [error, setError] = useState(""), [onlineError, setOnlineError] = useState("");
  const requestID = useRef(crypto.randomUUID());
  const onlineRequestID = useRef(crypto.randomUUID());
  const pending = order.status === "pending_payment";
  const hasProducts = order.items.some((item) => item.kind === "product");
  const hasBundles = order.items.some((item) => item.kind === "bundle");
  const hasEventTickets = order.items.some((item) => item.kind === "event_ticket");
  const hasPhysicalProducts = order.items.some((item) => item.kind === "product" && item.product_type === "physical");

  useEffect(() => {
    if (order.status !== "processing") return;
    const timer = window.setInterval(() => { if (!document.hidden) void refreshOrder(order.public_id, setOrder); }, 15_000);
    return () => window.clearInterval(timer);
  }, [order.public_id, order.status]);

  const submitPayment = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault(); setBusy(true); setError(""); const form = new FormData(event.currentTarget);
    try {
      const response = await fetch(`/api/v3/orders/${encodeURIComponent(order.public_id)}`, {
        method: "POST", credentials: "same-origin",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": requestID.current },
        body: JSON.stringify({ payment_account_id: selected, reference_number: String(form.get("reference_number") ?? "").trim(), paid_at: new Date(String(form.get("paid_at") ?? "")).toISOString() }),
      });
      const payload = await response.json() as OrderEnvelope;
      if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "La preuve de paiement n’a pas été enregistrée.");
      setOrder(payload.data);
    } catch (caught) { setError(caught instanceof Error ? caught.message : "La preuve de paiement n’a pas été enregistrée."); }
    finally { setBusy(false); }
  };

  const startOnlinePayment = async () => {
    setOnlineBusy(true); setOnlineError("");
    try {
      const response = await fetch(`/api/v3/orders/${encodeURIComponent(order.public_id)}/online-payment`, {
        method: "POST", credentials: "same-origin",
        headers: { "X-CSRF-Token": csrfToken(), "Idempotency-Key": onlineRequestID.current },
      });
      const payload = await response.json() as OnlinePaymentEnvelope;
      if (!response.ok || !payload.success || !payload.data?.checkout_url) throw new Error(payload.error?.message ?? "Le paiement sécurisé n’a pas pu démarrer.");
      const checkout = new URL(payload.data.checkout_url, window.location.origin);
      const safe = checkout.protocol === "https:" || (checkout.protocol === "http:" && ["localhost", "127.0.0.1", "::1"].includes(checkout.hostname));
      if (!safe) throw new Error("Le prestataire de paiement a retourné une adresse non sécurisée.");
      window.location.assign(checkout.toString());
    } catch (caught) {
      setOnlineError(caught instanceof Error ? caught.message : "Le paiement sécurisé n’a pas pu démarrer.");
      setOnlineBusy(false);
    }
  };

  return <div className="commerce-checkout">
    <header className="commerce-checkout__hero bg-white rounded-24 p-24"><span className="commerce-cart__hero-icon"><Icon name="shield-tick" size={26} /></span><div className="commerce-checkout__heading"><span className="font-11 text-gray-500 text-uppercase">Commande sécurisée</span><h1 className="font-24 mb-2">Vérifier votre commande</h1><p className="font-12 text-gray-500 mb-0">Référence {order.reference}</p></div><span className={`commerce-checkout__status is-${order.status}`}>{statusLabels[order.status]}</span></header>
    <div className="commerce-checkout__layout mt-16">
      <section aria-labelledby="checkout-items-title" className="commerce-checkout__items bg-white rounded-16 p-20">
        <div className="commerce-checkout__section-title"><div><span className="font-10 text-gray-500 text-uppercase">Snapshot immuable</span><h2 className="font-18 mb-0" id="checkout-items-title">Éléments de la commande</h2></div><span>{order.items.length} élément{order.items.length > 1 ? "s" : ""}</span></div>
        <div className="commerce-checkout__item-list">{order.items.map((item) => { const href = (item.kind === "product" ? `/products/${item.product_slug}` : item.kind === "bundle" ? `/bundles/${item.bundle_slug}` : item.kind === "event_ticket" ? `/events/${item.event_slug}` : `/course/${item.course_slug}`) as Route; const icon = item.kind === "product" ? "shopping-bag" : item.kind === "bundle" ? "category-2" : item.kind === "event_ticket" ? "ticket" : "book-1"; return <article className="commerce-checkout__item" key={item.public_id}><span className="commerce-checkout__item-icon"><Icon name={icon} size={22} /></span><div><h3><Link href={href}>{item.title}</Link></h3><p>{item.kind === "bundle" ? "Pack vérifié" : `Quantité ${item.quantity}`} · prix figé lors de la préparation</p></div><strong>{formatMoney(item.total_minor, order.currency)}</strong></article>; })}</div>
        <div className="commerce-checkout__integrity"><Icon name="shield-tick" size={19} /><p>Modifier le prix du catalogue ne change pas cette commande. Aucun montant venant du navigateur n’a été utilisé.</p></div>
        {hasPhysicalProducts && order.shipping_address_configured ? <div className="commerce-checkout__integrity"><Icon name="location" size={19} /><p>L’adresse de livraison a été chiffrée et liée à cette commande. Elle reste accessible uniquement aux personnes autorisées au fulfillment.</p></div> : null}
        {pending && onlinePayment.enabled ? <OnlinePaymentForm busy={onlineBusy} error={onlineError} onSubmit={() => void startOnlinePayment()} provider={onlinePayment.provider} /> : null}
        {pending && order.payment_methods.length ? <OfflinePaymentForm busy={busy} error={error} methods={order.payment_methods} onSelect={setSelected} onSubmit={submitPayment} selected={selected} /> : null}
        {order.offline_payment ? <PaymentEvidence order={order} onRefresh={() => void refreshOrder(order.public_id, setOrder)} /> : null}
      </section>
      <aside className="commerce-checkout__summary bg-white rounded-16 p-20">
        <h2 className="font-18">Total</h2>
        {order.coupon_code ? <p className="commerce-checkout__coupon"><Icon name="discount-shape" size={18} /><span>Code appliqué</span><strong>{order.coupon_code}</strong></p> : null}
        <dl><div><dt>Sous-total</dt><dd>{formatMoney(order.subtotal_minor, order.currency)}</dd></div><div><dt>Remise{order.coupon_code ? ` · ${order.coupon_code}` : ""}</dt><dd>{formatMoney(order.discount_minor, order.currency)}</dd></div><div><dt>Taxes</dt><dd>{formatMoney(order.tax_minor, order.currency)}</dd></div>{order.shipping_minor > 0 ? <div><dt>Livraison</dt><dd>{formatMoney(order.shipping_minor, order.currency)}</dd></div> : null}<div className="is-total"><dt>Total</dt><dd>{formatMoney(order.total_minor, order.currency)}</dd></div></dl>
        {pending ? <p className="commerce-checkout__expiry"><Icon name="clock-1" size={18} />Commande réservée jusqu’au {formatDate(order.expires_at)}.</p> : null}
        {pending && !order.can_pay && !onlinePayment.enabled ? <div className="commerce-checkout__provider-state" role="status"><Icon name="card" size={26} /><h3>Aucun moyen de paiement configuré</h3><p>Votre commande est préparée, mais aucun prestataire vérifié n’accepte actuellement la devise {order.currency}. Aucune donnée financière ne vous sera demandée.</p></div> : null}
        {!pending ? <div className="commerce-checkout__provider-state" role="status"><Icon name={order.status === "paid" ? "tick-circle" : order.status === "processing" ? "refresh-2" : "close-circle"} size={26} /><h3>{statusLabels[order.status]}</h3><p>{order.status === "processing" ? "Votre paiement attend une confirmation sécurisée. Le stock et les places restent retenus, sans délivrance avant validation." : order.status === "paid" ? hasProducts ? "Le paiement est validé. Les produits numériques sont disponibles et les produits physiques passent au fulfillment." : hasEventTickets ? "La commande est validée. Vos billets individuels ont été émis et figurent dans vos achats." : "Le paiement est validé et vos accès pédagogiques sont disponibles." : "Cette commande ne peut plus recevoir de nouvelle tentative de paiement."}</p></div> : null}
        <Link className="btn btn-outline-primary btn-block mt-12" href={order.status === "paid" ? hasProducts || hasEventTickets ? "/panel/purchases" : "/panel/courses" : "/cart"}><Icon name={order.status === "paid" ? hasProducts ? "shopping-bag" : hasEventTickets ? "ticket" : hasBundles ? "category-2" : "book-1" : "shopping-cart"} size={18} /><span className="ml-6">{order.status === "paid" ? hasProducts ? "Voir mes produits" : hasEventTickets ? "Voir mes billets" : hasBundles ? "Accéder aux cours du pack" : "Accéder à mes cours" : "Retour au panier"}</span></Link>
      </aside>
    </div>
  </div>;
}

function OnlinePaymentForm({ provider, busy, error, onSubmit }: { provider?: string; busy: boolean; error: string; onSubmit: () => void }) {
  const label = provider ? provider.replace(/[_-]+/g, " ").replace(/\b\w/g, (letter) => letter.toUpperCase()) : "prestataire sécurisé";
  return <section className="commerce-checkout__online mt-16" aria-labelledby="online-payment-title"><header><span className="commerce-checkout__item-icon"><Icon name="card" size={21} /></span><div><h2 id="online-payment-title">Payer en ligne</h2><p>Vous serez redirigé vers {label}. Seul le webhook signé peut valider la commande.</p></div></header>{error ? <p className="commerce-checkout__error" role="alert">{error}</p> : null}<button className="btn btn-primary" disabled={busy} onClick={onSubmit} type="button"><Icon name={busy ? "refresh-2" : "shield-tick"} size={18} /><span className="ml-6">{busy ? "Ouverture sécurisée…" : "Continuer vers le paiement"}</span></button></section>;
}

function OfflinePaymentForm({ methods, selected, onSelect, onSubmit, busy, error }: { methods: CommercePaymentMethod[]; selected: string; onSelect: (value: string) => void; onSubmit: (event: FormEvent<HTMLFormElement>) => void; busy: boolean; error: string }) {
  const active = methods.find((method) => method.account_id === selected) ?? methods[0];
  return <form className="commerce-checkout__offline mt-16" onSubmit={onSubmit}><header><span className="commerce-checkout__item-icon"><Icon name="card" size={21} /></span><div><h2>Déclarer un paiement hors ligne</h2><p>Effectuez le transfert, puis transmettez sa référence privée pour contrôle.</p></div></header><div className="commerce-checkout__methods" role="radiogroup" aria-label="Compte de paiement">{methods.map((method) => <label className={selected === method.account_id ? "is-selected" : ""} key={method.account_id}><input checked={selected === method.account_id} name="payment_account_id" onChange={() => onSelect(method.account_id)} type="radio" value={method.account_id} /><span><strong>{method.label}</strong><small>{method.currency || "Toutes devises"}</small></span><Icon name={selected === method.account_id ? "tick-circle" : "card"} size={18} /></label>)}</div>{active ? <div className="commerce-checkout__account"><p>{active.instructions}</p><dl>{Object.entries(active.account_details).map(([label, value]) => <div key={label}><dt>{label}</dt><dd>{value}</dd></div>)}</dl></div> : null}<div className="commerce-checkout__evidence-fields"><label><span>Référence de transaction</span><input autoComplete="off" maxLength={128} minLength={1} name="reference_number" placeholder="Ex. TX-2026-001" required /></label><label><span>Date et heure du paiement</span><input name="paid_at" required type="datetime-local" /></label></div><p className="commerce-checkout__privacy"><Icon name="shield-tick" size={17} />La référence est réservée aux contrôleurs autorisés et n’est jamais publiée.</p>{error ? <p className="commerce-checkout__error" role="alert">{error}</p> : null}<button className="btn btn-primary" disabled={busy || !selected} type="submit"><Icon name={busy ? "refresh-2" : "send-2"} size={18} /><span className="ml-6">{busy ? "Envoi sécurisé…" : "Envoyer pour vérification"}</span></button></form>;
}

function PaymentEvidence({ order, onRefresh }: { order: CommerceOrder; onRefresh: () => void }) { const evidence = order.offline_payment!; return <section className={`commerce-checkout__evidence mt-16 is-${evidence.status}`} aria-labelledby="payment-evidence-title"><span><Icon name={evidence.status === "approved" ? "tick-circle" : evidence.status === "rejected" ? "close-circle" : "clock-1"} size={24} /></span><div><h2 id="payment-evidence-title">Preuve {evidence.status === "approved" ? "approuvée" : evidence.status === "rejected" ? "refusée" : "en cours de contrôle"}</h2><p>{evidence.payment_account} · référence {evidence.reference_number}</p><small>Déclarée le {formatDate(evidence.submitted_at)}</small>{evidence.rejection_reason ? <p className="commerce-checkout__rejection"><strong>Motif :</strong> {evidence.rejection_reason}</p> : null}</div>{evidence.status === "submitted" ? <button aria-label="Actualiser le statut" className="public-discovery-icon-btn" onClick={onRefresh} title="Actualiser" type="button"><Icon name="refresh-2" size={19} /></button> : null}</section>; }
async function refreshOrder(identifier: string, update: (order: CommerceOrder) => void) { try { const response = await fetch(`/api/v3/orders/${encodeURIComponent(identifier)}`, { credentials: "same-origin", cache: "no-store" }); const payload = await response.json() as OrderEnvelope; if (response.ok && payload.success && payload.data) update(payload.data); } catch { /* polling de secours silencieux */ } }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function formatMoney(amount: number, currency: string) { return new Intl.NumberFormat("fr-FR", { style: "currency", currency }).format(amount / 100); }
function formatDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short", timeZone: "Africa/Johannesburg" }).format(new Date(value)); }
