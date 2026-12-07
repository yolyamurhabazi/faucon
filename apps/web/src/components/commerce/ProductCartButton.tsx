"use client";

import Link from "next/link";
import { useRef, useState } from "react";

import { Icon } from "@/components/theme/Icon";

interface MutationResponse {
  success?: boolean;
  data?: { cart?: { item_count?: number } };
  error?: { message?: string };
}

export function ProductCartButton({ slug, maximum = 99 }: { slug: string; maximum?: number }) {
  const [quantity, setQuantity] = useState(1);
  const [busy, setBusy] = useState(false);
  const [added, setAdded] = useState(false);
  const [error, setError] = useState("");
  const requestID = useRef("");
  const safeMaximum = Math.max(1, Math.min(maximum, 99));

  const add = async () => {
    if (busy) return;
    if (!requestID.current) requestID.current = crypto.randomUUID();
    setBusy(true);
    setError("");
    try {
      const response = await fetch(`/api/v3/cart/products/${encodeURIComponent(slug)}`, {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": requestID.current },
        body: JSON.stringify({ quantity }),
      });
      const payload = await response.json() as MutationResponse;
      if (response.status === 401 || response.status === 403) {
        window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: `/products/${slug}` } }));
        return;
      }
      if (!response.ok || !payload.success || typeof payload.data?.cart?.item_count !== "number") {
        throw new Error(payload.error?.message ?? "Ce produit n’a pas pu être ajouté au panier.");
      }
      requestID.current = "";
      setAdded(true);
      window.dispatchEvent(new CustomEvent("cart:updated", { detail: { item_count: payload.data.cart.item_count } }));
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "Ce produit n’a pas pu être ajouté au panier.");
    } finally {
      setBusy(false);
    }
  };

  return <div className="course-cart mt-16">
    <label className="d-flex align-items-center justify-content-between font-12 text-gray-500 mb-8" htmlFor="product-cart-quantity">
      <span>Quantité</span>
      <input className="form-control w-80" id="product-cart-quantity" max={safeMaximum} min={1} onChange={(event) => { setQuantity(Math.max(1, Math.min(safeMaximum, Number(event.target.value) || 1))); setAdded(false); requestID.current = ""; }} type="number" value={quantity} />
    </label>
    <button className={`btn btn-lg btn-block ${added ? "btn-outline-primary" : "btn-primary"}`} disabled={busy} onClick={() => void add()} type="button">
      <Icon name={added ? "tick-circle" : busy ? "refresh-2" : "shopping-cart"} size={19} />
      <span className="ml-6">{added ? "Panier mis à jour" : busy ? "Ajout…" : "Ajouter au panier"}</span>
    </button>
    {added ? <Link className="course-cart__open mt-8" href="/cart"><span>Voir mon panier</span><Icon name="arrow-right-1" size={16} /></Link> : null}
    {error ? <p className="course-cart__error mt-8 mb-0" role="alert">{error}</p> : null}
  </div>;
}

function csrfToken() {
  const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? "";
  try { return decodeURIComponent(raw); } catch { return raw; }
}
