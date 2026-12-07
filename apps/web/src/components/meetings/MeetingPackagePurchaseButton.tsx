"use client";

import type { Route } from "next";
import Link from "next/link";
import { useRef, useState } from "react";

import { Icon } from "@/components/theme/Icon";

interface MutationResponse {
  success?: boolean;
  data?: { cart?: { item_count?: number }; sessions_url?: string };
  error?: { code?: string; message?: string };
}

export function MeetingPackagePurchaseButton({ identifier, free }: { identifier: string; free: boolean }) {
  const requestID = useRef("");
  const [busy, setBusy] = useState(false);
  const [complete, setComplete] = useState(false);
  const [owned, setOwned] = useState(false);
  const [sessionsURL, setSessionsURL] = useState("");
  const [error, setError] = useState("");

  const mutate = async () => {
    if (busy || complete || owned) return;
    requestID.current ||= crypto.randomUUID();
    setBusy(true);
    setError("");
    const endpoint = free ? `/api/v3/meeting-packages/${identifier}/acquire` : `/api/v3/cart/meeting-packages/${identifier}`;
    try {
      const response = await fetch(endpoint, { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": requestID.current }, body: "{}" });
      const payload = await response.json() as MutationResponse;
      if (response.status === 401 || response.status === 403) {
        window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: "/meeting-packages" } }));
        return;
      }
      if (response.status === 409 && payload.error?.code === "meeting_package_already_owned") {
        setOwned(true);
        requestID.current = "";
        return;
      }
      if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? "Le forfait n’a pas pu être réservé.");
      if (free) {
        if (!payload.data?.sessions_url) throw new Error("Le serveur n’a pas retourné l’espace des séances.");
        setSessionsURL(payload.data.sessions_url);
      } else {
        if (typeof payload.data?.cart?.item_count !== "number") throw new Error("Le panier n’a pas été actualisé.");
        window.dispatchEvent(new CustomEvent("cart:updated", { detail: { item_count: payload.data.cart.item_count } }));
      }
      requestID.current = "";
      setComplete(true);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "Le forfait n’a pas pu être réservé.");
    } finally {
      setBusy(false);
    }
  };

  const destination = sessionsURL || (owned ? "/panel/meetings/purchased-packages" : "/cart");
  return <div className="meeting-package-card__action">
    <button className={`btn btn-sm ${complete || owned ? "btn-outline-primary" : "btn-primary"}`} disabled={busy || complete || owned} onClick={() => void mutate()} type="button">
      <Icon name={complete || owned ? "tick-circle" : busy ? "refresh-2" : free ? "calendar" : "shopping-cart"} size={17} />
      <span className="ml-4">{owned ? "Déjà acquis" : complete ? free ? "Forfait activé" : "Ajouté" : busy ? "Traitement…" : free ? "Activer gratuitement" : "Ajouter au panier"}</span>
    </button>
    {complete || owned ? <Link aria-label={free || owned ? "Voir mes séances" : "Voir mon panier"} className="meeting-package-card__next" href={destination as Route}><Icon name="arrow-right-1" size={17} /></Link> : null}
    {error ? <p className="meeting-package-card__error" role="alert">{error}</p> : null}
  </div>;
}

function csrfToken() {
  const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? "";
  try { return decodeURIComponent(raw); } catch { return raw; }
}
