"use client";

import type { Route } from "next";
import Link from "next/link";
import { useRef, useState } from "react";

import { Icon } from "@/components/theme/Icon";
import type { AdminStoreReview, StoreReviewAdministrationPage, StoreReviewFilters } from "@/lib/store-review-administration-api";

interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string } }

export function StoreReviewAdministrationWorkspace({ initial, filters }: { initial: StoreReviewAdministrationPage; filters: StoreReviewFilters }) {
  const [reviews, setReviews] = useState(initial.reviews);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const keys = useRef<Record<string, string>>({});

  const clear = () => { setError(""); setNotice(""); };

  const moderate = async (review: AdminStoreReview, status: "pending" | "active") => {
    if (busy) return;
    const operation = `status:${review.public_id}:${status}:${review.version}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      const result = await request<{ review: AdminStoreReview }>(`/api/v3/admin/store-reviews/${review.public_id}/status`, { method: "PATCH", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify({ version: review.version, status }) });
      delete keys.current[operation];
      setReviews((items) => items.map((item) => (item.public_id === result.review.public_id ? result.review : item)));
      setNotice(status === "active" ? "L’avis est publié, et la note du produit a été recalculée." : "L’avis est retiré, et la note du produit a été recalculée.");
    } catch (caught) {
      setError(messageOf(caught, "L’avis n’a pas été modéré."));
    } finally { setBusy(""); }
  };

  const remove = async (review: AdminStoreReview) => {
    if (busy || !window.confirm("Supprimer définitivement cet avis ? La note du produit sera recalculée.")) return;
    const operation = `delete:${review.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      await request<{ review_id: string }>(`/api/v3/admin/store-reviews/${review.public_id}`, { method: "DELETE", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify({ version: review.version }) });
      delete keys.current[operation];
      setReviews((items) => items.filter((item) => item.public_id !== review.public_id));
      setNotice("L’avis a été supprimé, et la note du produit a été recalculée.");
    } catch (caught) {
      setError(messageOf(caught, "L’avis n’a pas été supprimé."));
    } finally { setBusy(""); }
  };

  const summary = initial.summary;

  return <div className="role-admin store-review-admin">
    <header className="role-admin__hero bg-white rounded-24 p-24"><span><Icon name="star-1" size={28}/></span><div><small>MODÉRATION DES AVIS</small><h1>Avis produits</h1><p>{summary.total} avis, dont {summary.published} publié{summary.published === 1 ? "" : "s"}. La note affichée en vitrine suit la modération.</p></div></header>

    <section className="role-admin__filters bg-white rounded-16 p-12 mt-12" aria-label="Synthèse des avis">
      <SummaryTile icon="star-1" label="Note moyenne publiée" value={summary.average_rating.toFixed(2)}/>
      <SummaryTile icon="tick-circle" label="Avis publiés" value={String(summary.published)}/>
      <SummaryTile icon="clock-1" label="Avis en attente" value={String(summary.pending)}/>
      <SummaryTile icon="archive" label="Produits sans avis" value={String(summary.products_without_review)}/>
    </section>

    <form action="/panel/admin/store-reviews" className="role-admin__filters bg-white rounded-16 p-12 mt-12" method="get">
      <label><Icon name="search-normal" size={18}/><span className="sr-only">Rechercher dans les avis</span><input defaultValue={filters.search} maxLength={160} name="search" placeholder="Rechercher un texte d’avis"/></label>
      <label><span className="sr-only">Statut</span><select defaultValue={filters.status} name="status"><option value="">Tous les statuts</option><option value="active">Publiés</option><option value="pending">En attente</option></select></label>
      <label><span className="sr-only">Depuis</span><input defaultValue={filters.from} name="from" type="date"/></label>
      <label><span className="sr-only">Jusqu’au</span><input defaultValue={filters.to} name="to" type="date"/></label>
      <button className="btn btn-primary" type="submit"><Icon name="search-status" size={18}/><span>Filtrer</span></button>
      {filters.search || filters.status || filters.from || filters.to || filters.product ? <Link className="btn btn-outline-secondary" href="/panel/admin/store-reviews"><Icon name="refresh-2" size={18}/><span>Réinitialiser</span></Link> : null}
    </form>

    {error ? <p className="role-admin__alert is-error mt-12" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}
    {notice ? <p className="role-admin__alert is-success mt-12" role="status"><Icon name="tick-circle" size={18}/>{notice}</p> : null}

    <section className="role-admin__list bg-white rounded-20 mt-16" aria-label="Liste des avis">
      {reviews.map((review) => <article className="store-review-admin__item" key={review.public_id}>
        <header>
          <span className={`store-review-admin__status is-${review.status}`}><Icon name={review.status === "active" ? "tick-circle" : "clock-1"} size={17}/>{review.status === "active" ? "Publié" : "En attente"}</span>
          <strong>{review.rating.toFixed(2)} / 5</strong>
          <small>{review.product_title || review.product_slug} · {review.author_name || "Acheteur"} · V{review.version}</small>
        </header>
        <p>{review.body || <em>Aucun commentaire écrit.</em>}</p>
        <dl className="store-review-admin__details">
          <div><dt>Qualité du produit</dt><dd>{review.product_quality}/5</dd></div>
          <div><dt>Rapport qualité-prix</dt><dd>{review.purchase_worth}/5</dd></div>
          <div><dt>Livraison</dt><dd>{review.delivery_quality}/5</dd></div>
          <div><dt>Vendeur</dt><dd>{review.seller_quality}/5</dd></div>
        </dl>
        <footer>
          <span><Icon name="shield-security" size={17}/>{review.moderator_name ? `Modéré par ${review.moderator_name}` : "Jamais modéré"}</span>
          <div>
            {review.status === "active"
              ? <button className="btn btn-outline-secondary" disabled={Boolean(busy)} onClick={() => void moderate(review, "pending")} type="button"><Icon name="eye-slash" size={17}/><span>Retirer</span></button>
              : <button className="btn btn-primary" disabled={Boolean(busy)} onClick={() => void moderate(review, "active")} type="button"><Icon name="tick-circle" size={17}/><span>Publier</span></button>}
            <button className="btn btn-outline-danger" disabled={Boolean(busy)} onClick={() => void remove(review)} type="button"><Icon name="trash" size={17}/><span>Supprimer</span></button>
          </div>
        </footer>
      </article>)}
      {reviews.length === 0 ? <p className="role-admin__permission-empty">Aucun avis ne correspond à ces filtres.</p> : null}
      <ReviewPagination current={initial.pagination.current_page} filters={filters} last={initial.pagination.last_page}/>
    </section>
  </div>;
}

function SummaryTile({ icon, label, value }: { icon: "star-1" | "tick-circle" | "clock-1" | "archive"; label: string; value: string }) {
  return <span className="store-review-admin__tile"><Icon name={icon} size={20}/><strong>{value}</strong><small>{label}</small></span>;
}

function mutationHeaders(key: string) {
  return { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": key };
}

function csrfToken() {
  const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? "";
  try { return decodeURIComponent(raw); } catch { return raw; }
}

function messageOf(value: unknown, fallback: string) {
  return value instanceof Error && value.message ? value.message : fallback;
}

async function request<T>(url: string, init: RequestInit = {}): Promise<T> {
  const response = await fetch(url, { ...init, credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json", ...Object.fromEntries(new Headers(init.headers).entries()) } });
  const payload = await response.json() as Envelope<T>;
  if (!response.ok || !payload.success || payload.data === undefined) throw new Error(payload.error?.message ?? "La requête a échoué.");
  return payload.data;
}

function ReviewPagination({ current, filters, last }: { current: number; filters: StoreReviewFilters; last: number }) {
  if (last <= 1) return null;
  const href = (page: number) => {
    const query = new URLSearchParams({ page: String(page) });
    for (const [key, value] of Object.entries(filters)) {
      if (value) query.set(key, value);
    }
    return `/panel/admin/store-reviews?${query}` as Route;
  };
  return <nav aria-label="Pagination des avis" className="role-admin__pagination">{current > 1 ? <Link href={href(current - 1)}><Icon name="arrow-left" size={17}/>Précédent</Link> : <span/>}<strong>{current}/{last}</strong>{current < last ? <Link href={href(current + 1)}>Suivant<Icon name="arrow-right" size={17}/></Link> : <span/>}</nav>;
}
