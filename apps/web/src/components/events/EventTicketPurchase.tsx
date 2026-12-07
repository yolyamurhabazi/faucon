"use client";

import Link from "next/link";
import { useRef, useState } from "react";

import { Icon } from "@/components/theme/Icon";

interface CartEnvelope { success?: boolean; data?: { cart?: { item_count: number } }; error?: { message?: string } }

export function EventTicketPurchase({ ticketID, title, available }: { ticketID: string; title: string; available: number | null }) {
  const [quantity, setQuantity] = useState(1);
  const [busy, setBusy] = useState(false);
  const [added, setAdded] = useState(false);
  const [message, setMessage] = useState("");
  const request = useRef(crypto.randomUUID());
  const maximum = Math.max(1, Math.min(99, available ?? 99));

  async function add() {
    if (busy || available === 0) return;
    setBusy(true); setMessage("");
    try {
      const response = await fetch(`/api/v3/cart/event-tickets/${encodeURIComponent(ticketID)}`, {
        method: "POST", credentials: "same-origin",
        headers: { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": request.current },
        body: JSON.stringify({ quantity }),
      });
      const payload = await response.json() as CartEnvelope;
      if (response.status === 401) openLogin();
      if (!response.ok || !payload.success || !payload.data?.cart) throw new Error(payload.error?.message ?? "Ce billet n’a pas pu être ajouté.");
      window.dispatchEvent(new CustomEvent("cart:updated", { detail: { item_count: payload.data.cart.item_count } }));
      setAdded(true); setMessage(`${quantity} billet${quantity > 1 ? "s" : ""} ajouté${quantity > 1 ? "s" : ""} au panier.`); request.current = crypto.randomUUID();
    } catch (caught) { setMessage(caught instanceof Error ? caught.message : "Action impossible pour le moment."); }
    finally { setBusy(false); }
  }

  return <div className="event-ticket-purchase">
    <div className="event-ticket-purchase__quantity" aria-label={`Quantité pour ${title}`}>
      <button aria-label="Réduire la quantité" disabled={busy || quantity <= 1} onClick={() => { setQuantity((value) => Math.max(1, value - 1)); setAdded(false); request.current = crypto.randomUUID(); }} type="button"><Icon name="minus" size={14} /></button>
      <strong>{quantity}</strong>
      <button aria-label="Augmenter la quantité" disabled={busy || quantity >= maximum} onClick={() => { setQuantity((value) => Math.min(maximum, value + 1)); setAdded(false); request.current = crypto.randomUUID(); }} type="button"><Icon name="add" size={14} /></button>
    </div>
    {added ? <Link className="btn btn-primary" href="/cart"><Icon name="shopping-cart" size={17} />Voir le panier</Link> : <button className="btn btn-primary" disabled={busy || available === 0} onClick={() => void add()} type="button"><Icon name={busy ? "refresh-2" : "ticket"} size={17} />{available === 0 ? "Complet" : busy ? "Ajout…" : "Réserver"}</button>}
    {message ? <small aria-live="polite" className={added ? "text-success" : "text-danger"}>{message}</small> : null}
  </div>;
}

function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function openLogin() { window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: window.location.pathname + window.location.search } })); }
