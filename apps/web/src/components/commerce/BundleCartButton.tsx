"use client";

import Link from "next/link";
import { useRef, useState } from "react";

import { Icon } from "@/components/theme/Icon";

interface MutationResponse {
  success?: boolean;
  data?: { cart?: { item_count?: number }; created?: boolean };
  error?: { code?: string; message?: string };
}

export function BundleCartButton({ slug }: { slug: string }) {
  const requestID = useRef("");
  const [busy, setBusy] = useState(false);
  const [added, setAdded] = useState(false);
  const [owned, setOwned] = useState(false);
  const [error, setError] = useState("");

  const add = async () => {
    if (busy || added || owned) return;
    requestID.current ||= crypto.randomUUID();
    setBusy(true);
    setError("");
    try {
      const response = await fetch(`/api/v3/cart/bundles/${encodeURIComponent(slug)}`, {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": requestID.current },
        body: "{}",
      });
      const payload = await response.json() as MutationResponse;
      if (response.status === 401 || response.status === 403) {
        window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: `/bundles/${slug}` } }));
        return;
      }
      if (response.status === 409 && payload.error?.code === "bundle_already_owned") {
        setOwned(true);
        requestID.current = "";
        return;
      }
      if (!response.ok || !payload.success || typeof payload.data?.cart?.item_count !== "number") {
        throw new Error(payload.error?.message ?? "Le pack n’a pas pu être ajouté au panier.");
      }
      requestID.current = "";
      setAdded(true);
      window.dispatchEvent(new CustomEvent("cart:updated", { detail: { item_count: payload.data.cart.item_count } }));
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "Le pack n’a pas pu être ajouté au panier.");
    } finally {
      setBusy(false);
    }
  };

  return <div className="course-cart mt-16">
    <button className={`btn btn-lg btn-block ${added || owned ? "btn-outline-primary" : "btn-primary"}`} disabled={busy || added || owned} onClick={() => void add()} type="button">
      <Icon name={added || owned ? "tick-circle" : busy ? "refresh-2" : "shopping-cart"} size={19} />
      <span className="ml-6">{owned ? "Pack déjà acquis" : added ? "Ajouté au panier" : busy ? "Ajout…" : "Ajouter le pack au panier"}</span>
    </button>
    {added ? <Link className="course-cart__open mt-8" href="/cart"><span>Voir mon panier</span><Icon name="arrow-right-1" size={16} /></Link> : null}
    {owned ? <Link className="course-cart__open mt-8" href="/panel/courses"><span>Accéder à mes cours</span><Icon name="arrow-right-1" size={16} /></Link> : null}
    {error ? <p className="course-cart__error mt-8 mb-0" role="alert">{error}</p> : null}
  </div>;
}

function csrfToken() {
  const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? "";
  try { return decodeURIComponent(raw); } catch { return raw; }
}
