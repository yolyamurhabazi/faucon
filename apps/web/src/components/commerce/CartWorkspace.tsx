"use client";

import type { Route } from "next";
import Image from "next/image";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useRef, useState, type ChangeEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import type { CommerceCart, CommerceCartItem, CommerceCouponPreview, CommerceItemKind } from "@/lib/commerce-api";

interface MutationResponse { success?: boolean; data?: { cart?: CommerceCart }; error?: { message?: string }; }
interface CheckoutResponse { success?: boolean; data?: { order?: { checkout_path?: string } }; error?: { message?: string }; }
interface CouponResponse { success?: boolean; data?: CommerceCouponPreview; error?: { message?: string }; }
interface ShippingAddress { recipient: string; phone: string; address_line_1: string; address_line_2: string; city: string; region: string; postal_code: string; country_code: string; }
const emptyShippingAddress: ShippingAddress = { recipient: "", phone: "", address_line_1: "", address_line_2: "", city: "", region: "", postal_code: "", country_code: "" };

export function CartWorkspace({ initial }: { initial: CommerceCart }) {
  const router = useRouter();
  const [cart, setCart] = useState(initial);
  const [busyItem, setBusyItem] = useState("");
  const [busyGroup, setBusyGroup] = useState("");
  const [couponCodes, setCouponCodes] = useState<Record<string, string>>({});
  const [couponPreviews, setCouponPreviews] = useState<Record<string, CommerceCouponPreview>>({});
  const [couponBusy, setCouponBusy] = useState("");
  const [shippingAddress, setShippingAddress] = useState<ShippingAddress>(emptyShippingAddress);
  const [taxCountries, setTaxCountries] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const requestIDs = useRef<Record<string, string>>({});

  const applyCart = (next: CommerceCart) => {
    setCart(next);
    setCouponPreviews({});
    window.dispatchEvent(new CustomEvent("cart:updated", { detail: { item_count: next.item_count } }));
  };

  const remove = async (itemID: string) => {
    if (busyItem) return;
    const requestKey = `remove:${itemID}`;
    requestIDs.current[requestKey] ||= crypto.randomUUID();
    setBusyItem(itemID); setError("");
    try {
      const response = await fetch(`/api/v3/cart/items/${itemID}`, { method: "DELETE", credentials: "same-origin", headers: mutationHeaders(requestIDs.current[requestKey]), body: "{}" });
      const payload = await response.json() as MutationResponse;
      if (!response.ok || !payload.success || !payload.data?.cart) throw new Error(payload.error?.message ?? "Cet élément n’a pas pu être retiré.");
      delete requestIDs.current[requestKey]; applyCart(payload.data.cart);
    } catch (caught) { setError(message(caught, "Cet élément n’a pas pu être retiré.")); }
    finally { setBusyItem(""); }
  };

  const updateQuantity = async (itemID: string, quantity: number) => {
    if (busyItem || quantity < 1 || quantity > 99) return;
    const requestKey = `quantity:${itemID}:${quantity}`;
    requestIDs.current[requestKey] ||= crypto.randomUUID();
    setBusyItem(itemID); setError("");
    try {
      const response = await fetch(`/api/v3/cart/items/${itemID}`, { method: "PATCH", credentials: "same-origin", headers: mutationHeaders(requestIDs.current[requestKey]), body: JSON.stringify({ quantity }) });
      const payload = await response.json() as MutationResponse;
      if (!response.ok || !payload.success || !payload.data?.cart) throw new Error(payload.error?.message ?? "La quantité n’a pas pu être modifiée.");
      delete requestIDs.current[requestKey]; applyCart(payload.data.cart);
    } catch (caught) { setError(message(caught, "La quantité n’a pas pu être modifiée.")); }
    finally { setBusyItem(""); }
  };

  const validateCoupon = async (group: string, currency: string) => {
    if (couponBusy || busyGroup) return;
    const code = (couponCodes[group] ?? "").trim();
    if (!code) { setError("Saisissez un code de réduction."); return; }
    setCouponBusy(group); setError("");
    try {
      const response = await fetch("/api/v3/cart/coupons/validate", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken() }, body: JSON.stringify({ currency, coupon_code: code }) });
      const payload = await response.json() as CouponResponse;
      if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Ce code de réduction n’est pas valide.");
      setCouponCodes((current) => ({ ...current, [group]: payload.data!.code }));
      setCouponPreviews((current) => ({ ...current, [group]: payload.data! }));
    } catch (caught) {
      setCouponPreviews((current) => { const next = { ...current }; delete next[group]; return next; });
      setError(message(caught, "Ce code de réduction n’est pas valide."));
    } finally { setCouponBusy(""); }
  };

  const prepareOrder = async (kind: CommerceItemKind, currency: string) => {
    if (busyItem || busyGroup) return;
    const group = `${kind}:${currency}`;
    const requestKey = `checkout:${group}`;
    const needsShipping = kind === "product" && cart.items.some((item) => item.kind === "product" && item.currency === currency && item.product?.product_type === "physical");
    if (needsShipping && !shippingAddressComplete(shippingAddress)) { setError("Complétez l’adresse de livraison avant de réserver les produits physiques."); return; }
    const taxCountry = (needsShipping ? shippingAddress.country_code : taxCountries[group] ?? "").trim().toUpperCase();
    if (!/^[A-Z]{2}$/.test(taxCountry)) { setError("Indiquez le pays fiscal avec son code ISO à deux lettres, par exemple CD, ZA ou FR."); return; }
    requestIDs.current[requestKey] ||= crypto.randomUUID();
    setBusyGroup(group); setError("");
    try {
      const response = await fetch("/api/v3/checkout/orders", { method: "POST", credentials: "same-origin", headers: mutationHeaders(requestIDs.current[requestKey]), body: JSON.stringify({ currency, item_kind: kind, tax_country: taxCountry, ...(kind === "course" && couponPreviews[group] ? { coupon_code: couponPreviews[group].code } : {}), ...(needsShipping ? { shipping_address: { ...shippingAddress, country_code: taxCountry } } : {}) }) });
      const payload = await response.json() as CheckoutResponse;
      if (!response.ok || !payload.success || !payload.data?.order?.checkout_path) throw new Error(payload.error?.message ?? "La commande n’a pas pu être préparée.");
      delete requestIDs.current[requestKey]; router.push(payload.data.order.checkout_path as Route);
    } catch (caught) { setError(message(caught, "La commande n’a pas pu être préparée.")); setBusyGroup(""); }
  };

  return <div className="commerce-cart">
    <header className="commerce-cart__hero bg-white rounded-24 p-24"><span className="commerce-cart__hero-icon"><Icon name="shopping-cart" size={26} /></span><div><span className="font-11 text-gray-500 text-uppercase">Achat sécurisé</span><h1 className="font-24 mb-2">Mon panier</h1><p className="font-12 text-gray-500 mb-0">{cart.item_count} article{cart.item_count > 1 ? "s" : ""} sélectionné{cart.item_count > 1 ? "s" : ""}</p></div></header>
    {error ? <p className="commerce-cart__error mt-16" role="alert">{error}</p> : null}
    {cart.items.length === 0 ? <section className="commerce-cart__empty bg-white rounded-24 p-40 mt-16 text-center"><Icon name="shopping-cart" size={42} /><h2 className="font-20 mt-16">Votre panier est vide</h2><p className="font-12 text-gray-500 mt-8">Explorez les cours et la boutique pour construire votre parcours.</p><div className="d-flex-center flex-wrap gap-8 mt-16"><Link className="btn btn-primary" href="/classes">Découvrir les cours</Link><Link className="btn btn-outline-primary" href="/products">Voir la boutique</Link></div></section> : <div className="commerce-cart__layout mt-16">
      <section className="commerce-cart__items">{cart.items.map((item) => <CartItemCard busy={busyItem === item.public_id} item={item} key={item.public_id} onQuantity={updateQuantity} onRemove={remove} />)}</section>
      <aside className="commerce-cart__summary bg-white rounded-16 p-20"><h2 className="font-18">Résumé</h2>{cart.totals.map((total) => {
        const group = `${total.kind}:${total.currency}`;
        const preview = couponPreviews[group];
        const unavailable = cart.items.some((item) => item.kind === total.kind && item.currency === total.currency && !item.available);
        const needsShipping = total.kind === "product" && cart.items.some((item) => item.kind === "product" && item.currency === total.currency && item.product?.product_type === "physical");
        const groupLabel = total.kind === "course" ? "Cours" : total.kind === "bundle" ? "Packs de cours" : total.kind === "event_ticket" ? "Billets d’événements" : total.kind === "meeting_package" ? "Forfaits de rendez-vous" : total.kind === "meeting_booking" ? "Rendez-vous" : "Produits";
        const actionLabel = total.kind === "product" ? `Réserver les produits ${total.currency}` : total.kind === "bundle" ? `Préparer les packs ${total.currency}` : total.kind === "event_ticket" ? `Réserver les billets ${total.currency}` : total.kind === "meeting_package" ? `Préparer les forfaits ${total.currency}` : total.kind === "meeting_booking" ? `Réserver le rendez-vous ${total.currency}` : `Préparer la commande ${total.currency}`;
        return <div className="commerce-cart__checkout-group" key={group}><p className="font-10 text-primary text-uppercase mb-6">{groupLabel}</p><div className="commerce-cart__total"><span>Sous-total ({total.currency})</span><strong>{formatMoney(total.subtotal_minor, total.currency)}</strong></div>{total.kind === "course" ? <div className="commerce-cart__coupon"><label htmlFor={`coupon-${group}`}>Code de réduction</label><div><input autoComplete="off" id={`coupon-${group}`} maxLength={64} onChange={(event) => { const value = event.target.value; setCouponCodes((current) => ({ ...current, [group]: value })); if (preview && value !== preview.code) setCouponPreviews((current) => { const next = { ...current }; delete next[group]; return next; }); }} placeholder="Votre code" value={couponCodes[group] ?? ""} /><button aria-label="Appliquer le code" disabled={couponBusy === group} onClick={() => void validateCoupon(group, total.currency)} title="Appliquer" type="button"><Icon name={couponBusy === group ? "refresh-2" : "tick-circle"} size={19} /></button></div></div> : total.kind === "product" ? <><p className="font-10 text-gray-500 mt-8">Livraison et taxes sont recalculées lors de la réservation du stock.</p>{needsShipping ? <ShippingAddressFields onChange={(value) => { setShippingAddress(value); for (const key of Object.keys(requestIDs.current)) if (key.startsWith("checkout:product:")) delete requestIDs.current[key]; }} value={shippingAddress} /> : null}</> : total.kind === "event_ticket" ? <p className="font-10 text-gray-500 mt-8">Les places sont réservées pendant 30 minutes lors de la préparation.</p> : total.kind === "meeting_package" ? <p className="font-10 text-gray-500 mt-8">Les séances seront créées automatiquement dès la confirmation du paiement.</p> : total.kind === "meeting_booking" ? <p className="font-10 text-gray-500 mt-8">Le créneau reste bloqué pendant 30 minutes. Il est confirmé uniquement après le paiement.</p> : <p className="font-10 text-gray-500 mt-8">Tous les cours du pack seront revérifiés avant la création de la commande.</p>}{!needsShipping ? <TaxCountryField group={group} onChange={(value) => { setTaxCountries((current) => ({ ...current, [group]: value })); delete requestIDs.current[`checkout:${group}`]; }} value={taxCountries[group] ?? ""} /> : null}{preview ? <div className="commerce-cart__coupon-result" role="status"><span><Icon name="discount-shape" size={17} /> {preview.title}</span><strong>− {formatMoney(preview.discount_minor, preview.currency)}</strong></div> : null}<div className="commerce-cart__total is-final"><span>Total avant calcul fiscal</span><strong>{formatMoney(preview?.total_minor ?? total.subtotal_minor, total.currency)}</strong></div><p className="font-10 text-gray-500 mt-6">Le serveur applique la règle fiscale active et fige le montant exact dans la commande.</p>{unavailable ? <p className="commerce-cart__error font-11" role="status">Un article de ce groupe n’est plus disponible.</p> : null}<button className="btn btn-primary btn-block" disabled={Boolean(busyItem || busyGroup || couponBusy || unavailable)} onClick={() => void prepareOrder(total.kind, total.currency)} type="button"><Icon name={busyGroup === group ? "refresh-2" : "card"} size={19} /><span className="ml-6">{busyGroup === group ? "Réservation…" : actionLabel}</span></button></div>;
      })}<div className="commerce-cart__notice"><Icon name="shield-tick" size={20} /><p>Les prix, droits et stocks sont revérifiés par le serveur. Un produit limité est réservé 30 minutes seulement après préparation de la commande.</p></div></aside>
    </div>}
  </div>;
}

function TaxCountryField({ group, value, onChange }: { group: string; value: string; onChange: (value: string) => void }) {
  return <label className="commerce-cart__tax-country" htmlFor={`tax-country-${group}`}><span><Icon name="location" size={16} /> Pays fiscal (ISO)</span><input autoComplete="country" id={`tax-country-${group}`} inputMode="text" maxLength={2} minLength={2} onChange={(event) => onChange(event.target.value.toUpperCase())} pattern="[A-Za-z]{2}" placeholder="CD" required value={value} /></label>;
}

function ShippingAddressFields({ value, onChange }: { value: ShippingAddress; onChange: (value: ShippingAddress) => void }) {
  const field = (name: keyof ShippingAddress) => (event: ChangeEvent<HTMLInputElement>) => onChange({ ...value, [name]: event.target.value });
  return <fieldset className="commerce-cart__shipping mt-12"><legend><Icon name="location" size={17} /> Livraison privée</legend><label><span>Destinataire</span><input autoComplete="name" maxLength={160} onChange={field("recipient")} required value={value.recipient} /></label><label><span>Téléphone</span><input autoComplete="tel" maxLength={32} onChange={field("phone")} required type="tel" value={value.phone} /></label><label className="is-wide"><span>Adresse</span><input autoComplete="address-line1" maxLength={240} onChange={field("address_line_1")} required value={value.address_line_1} /></label><label className="is-wide"><span>Complément</span><input autoComplete="address-line2" maxLength={240} onChange={field("address_line_2")} value={value.address_line_2} /></label><label><span>Ville</span><input autoComplete="address-level2" maxLength={120} onChange={field("city")} required value={value.city} /></label><label><span>Province / région</span><input autoComplete="address-level1" maxLength={120} onChange={field("region")} value={value.region} /></label><label><span>Code postal</span><input autoComplete="postal-code" maxLength={32} onChange={field("postal_code")} value={value.postal_code} /></label><label><span>Pays (ISO)</span><input autoComplete="country" maxLength={2} minLength={2} onChange={field("country_code")} pattern="[A-Za-z]{2}" placeholder="CD" required value={value.country_code} /></label><p><Icon name="shield-tick" size={15} /> Chiffrée avant stockage et jamais publiée.</p></fieldset>;
}

function CartItemCard({ item, busy, onRemove, onQuantity }: { item: CommerceCartItem; busy: boolean; onRemove: (id: string) => Promise<void>; onQuantity: (id: string, quantity: number) => Promise<void> }) {
  const target = item.kind === "course" ? item.course : item.kind === "product" ? item.product : item.kind === "bundle" ? item.bundle : item.kind === "event_ticket" ? item.event_ticket : item.kind === "meeting_package" ? item.meeting_package : item.meeting_booking;
  if (!target) return null;
  const title = item.kind === "course" ? item.course!.title : item.kind === "product" ? item.product!.title : item.kind === "bundle" ? item.bundle!.title : item.kind === "event_ticket" ? item.event_ticket!.title : item.kind === "meeting_package" ? item.meeting_package!.title : `Rendez-vous avec ${item.meeting_booking!.instructor}`;
  const path = item.kind === "course" ? item.course!.course_path : item.kind === "product" ? item.product!.product_path : item.kind === "bundle" ? item.bundle!.bundle_path : item.kind === "event_ticket" ? item.event_ticket!.event_path : item.kind === "meeting_package" ? item.meeting_package!.package_path : item.meeting_booking!.meeting_path;
  const owner = item.kind === "course" ? `Par ${item.course!.teacher}` : item.kind === "product" ? `Vendu par ${item.product!.seller}` : item.kind === "bundle" ? `Par ${item.bundle!.teacher} · ${item.bundle!.course_count} cours` : item.kind === "event_ticket" ? `${item.event_ticket!.event_title} · ${item.event_ticket!.organizer}` : item.kind === "meeting_package" ? `Par ${item.meeting_package!.creator} · ${item.meeting_package!.session_count} séances` : `${item.meeting_booking!.booking_date} · ${item.meeting_booking!.time_label} · ${item.meeting_booking!.participant_count} participant${item.meeting_booking!.participant_count > 1 ? "s" : ""}`;
  const label = item.kind === "course" ? "Cours" : item.kind === "bundle" ? "Pack de cours" : item.kind === "event_ticket" ? "Billet d’événement" : item.kind === "meeting_package" ? "Forfait de rendez-vous" : item.kind === "meeting_booking" ? "Rendez-vous" : item.product!.product_type === "virtual" ? "Produit numérique" : "Produit physique";
  const icon = item.kind === "course" ? "book-1" : item.kind === "bundle" ? "category-2" : item.kind === "event_ticket" ? "ticket" : item.kind === "meeting_package" ? "calendar" : item.kind === "meeting_booking" ? "video-play" : "shopping-bag";
  const thumbnail = item.kind === "course" ? item.course?.thumbnail : item.kind === "product" ? item.product?.thumbnail : item.kind === "bundle" ? item.bundle?.thumbnail : item.kind === "event_ticket" ? item.event_ticket?.thumbnail : item.kind === "meeting_package" ? item.meeting_package?.icon : item.meeting_booking?.instructor_avatar;
  const adjustable = item.kind === "product" || item.kind === "event_ticket";
  return <article className={`commerce-cart-item bg-white rounded-16 p-16 ${item.available ? "" : "is-unavailable"}`}><Link className="commerce-cart-item__media" href={path as Route}>{thumbnail ? <Image alt="" fill sizes="112px" src={assetURL(thumbnail)} unoptimized /> : <Icon name={icon} size={32} />}</Link><div className="commerce-cart-item__body"><span className="font-9 text-primary text-uppercase">{label}</span><h2><Link href={path as Route}>{title}</Link></h2><p>{owner}</p>{adjustable ? <div className="d-flex align-items-center gap-6 mt-8"><button aria-label="Réduire la quantité" className="public-discovery-icon-btn" disabled={busy || item.quantity <= 1} onClick={() => void onQuantity(item.public_id, item.quantity - 1)} type="button"><Icon name="minus" size={15} /></button><strong aria-label={`Quantité ${item.quantity}`} className="font-13">{item.quantity}</strong><button aria-label="Augmenter la quantité" className="public-discovery-icon-btn" disabled={busy || item.quantity >= 99} onClick={() => void onQuantity(item.public_id, item.quantity + 1)} type="button"><Icon name="add" size={15} /></button></div> : null}<strong>{formatMoney(item.total_minor, item.currency)}</strong>{!item.available ? <small className="text-danger d-block mt-4">Indisponible</small> : null}</div><button aria-label={`Retirer ${title}`} className="commerce-cart-item__remove" disabled={busy} onClick={() => void onRemove(item.public_id)} title="Retirer du panier" type="button"><Icon name={busy ? "refresh-2" : "trash"} size={20} /></button></article>;
}

function mutationHeaders(key: string) { return { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": key }; }
function message(caught: unknown, fallback: string) { return caught instanceof Error ? caught.message : fallback; }
function formatMoney(amount: number, currency: string) { return new Intl.NumberFormat("fr-FR", { style: "currency", currency }).format(amount / 100); }
function assetURL(path: string) { return /^https?:\/\//i.test(path) ? path : `/${path.replace(/^\/+/, "")}`; }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function shippingAddressComplete(value: ShippingAddress) { return value.recipient.trim().length >= 2 && value.phone.trim().length >= 5 && value.address_line_1.trim().length >= 3 && value.city.trim().length >= 1 && /^[A-Za-z]{2}$/.test(value.country_code.trim()); }
