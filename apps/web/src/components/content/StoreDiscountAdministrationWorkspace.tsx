"use client";

import type { Route } from "next";
import Link from "next/link";
import { useRef, useState, type FormEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import type { AdminStoreDiscount, StoreDiscountAdministrationPage, StoreDiscountFilters } from "@/lib/store-discount-administration-api";

interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string } }
interface Draft {
  productID: string;
  name: string;
  percent: string;
  usageCap: string;
  status: "active" | "inactive";
  startsAt: string;
  endsAt: string;
}

export function StoreDiscountAdministrationWorkspace({ initial, filters, initialMode, initialDiscount }: {
  initial: StoreDiscountAdministrationPage;
  filters: StoreDiscountFilters;
  initialMode: "list" | "create" | "edit";
  initialDiscount: string;
}) {
  const requested = initial.discounts.find((item) => item.public_id === initialDiscount || String(item.legacy_id) === initialDiscount);
  const [discounts, setDiscounts] = useState(initial.discounts);
  const [editing, setEditing] = useState<AdminStoreDiscount | null>(initialMode === "edit" ? requested ?? null : null);
  const [composing, setComposing] = useState(initialMode === "create" || (initialMode === "edit" && Boolean(requested)));
  const [draft, setDraft] = useState<Draft>(() => requested && initialMode === "edit" ? fromDiscount(requested) : emptyDraft(initial.products[0]?.public_id));
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const keys = useRef<Record<string, string>>({});

  const clear = () => { setError(""); setNotice(""); };
  const beginCreate = () => { setEditing(null); setDraft(emptyDraft(initial.products[0]?.public_id)); setComposing(true); clear(); };
  const beginEdit = (item: AdminStoreDiscount) => { setEditing(item); setDraft(fromDiscount(item)); setComposing(true); clear(); };
  const close = () => { setComposing(false); setEditing(null); clear(); };

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    const percent = Number(draft.percent);
    const cap = draft.usageCap.trim() === "" ? null : Number(draft.usageCap);
    const starts = new Date(draft.startsAt);
    const ends = new Date(draft.endsAt);
    if (!draft.productID || !Number.isInteger(percent) || percent < 1 || percent > 100
      || (cap !== null && (!Number.isInteger(cap) || cap < 1))
      || Number.isNaN(starts.valueOf()) || Number.isNaN(ends.valueOf()) || ends <= starts) {
      setError("Vérifiez le produit, le pourcentage entre 1 et 100, et une période qui se termine après son début.");
      return;
    }
    const body = {
      product_id: draft.productID,
      name: draft.name.trim() || undefined,
      percent,
      usage_cap: cap,
      status: draft.status,
      starts_at: starts.toISOString(),
      ends_at: ends.toISOString(),
      ...(editing ? { version: editing.version } : {}),
    };
    const operation = editing ? `update:${editing.public_id}:${editing.version}` : `create:${draft.productID}:${percent}:${draft.startsAt}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      const url = editing ? `/api/v3/admin/store-discounts/${editing.public_id}` : "/api/v3/admin/store-discounts";
      const result = await request<{ discount: AdminStoreDiscount }>(url, {
        method: editing ? "PATCH" : "POST",
        headers: mutationHeaders(keys.current[operation]),
        body: JSON.stringify(body),
      });
      delete keys.current[operation];
      setDiscounts((items) => items.some((item) => item.public_id === result.discount.public_id)
        ? items.map((item) => item.public_id === result.discount.public_id ? result.discount : item)
        : [result.discount, ...items]);
      setEditing(result.discount);
      setDraft(fromDiscount(result.discount));
      setNotice(editing ? "La remise est enregistrée." : "La remise est créée.");
    } catch (caught) {
      setError(messageOf(caught, "La remise n’a pas été enregistrée."));
    } finally { setBusy(""); }
  };

  const remove = async (item: AdminStoreDiscount) => {
    if (busy || !window.confirm(`Supprimer la remise de ${item.percent} % sur ${item.product_title || item.product_slug} ?`)) return;
    const operation = `delete:${item.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      await request<{ discount_id: string }>(`/api/v3/admin/store-discounts/${item.public_id}`, {
        method: "DELETE",
        headers: mutationHeaders(keys.current[operation]),
        body: JSON.stringify({ version: item.version }),
      });
      delete keys.current[operation];
      setDiscounts((items) => items.filter((value) => value.public_id !== item.public_id));
      if (editing?.public_id === item.public_id) close();
      setNotice("La remise a été supprimée.");
    } catch (caught) {
      setError(messageOf(caught, "La remise n’a pas été supprimée."));
    } finally { setBusy(""); }
  };

  const summary = initial.summary;

  return <div className="role-admin store-discount-admin">
    <header className="role-admin__hero bg-white rounded-24 p-24">
      <span><Icon name="discount-shape" size={28}/></span>
      <div>
        <small>REMISES PRODUITS</small>
        <h1>Remises</h1>
        <p>{summary.total} remise{summary.total === 1 ? "" : "s"}, dont {summary.live} en cours sur {summary.discounted_products} produit{summary.discounted_products === 1 ? "" : "s"}. Un produit ne porte jamais deux remises actives sur la même période.</p>
      </div>
      <button className="btn btn-primary" onClick={beginCreate} type="button"><Icon name="add-square" size={18}/><span>Nouvelle remise</span></button>
    </header>

    <section className="role-admin__filters bg-white rounded-16 p-12 mt-12" aria-label="Synthèse des remises">
      <SummaryTile icon="discount-shape" label="En cours" value={String(summary.live)}/>
      <SummaryTile icon="clock-1" label="Programmées" value={String(summary.scheduled)}/>
      <SummaryTile icon="archive" label="Expirées" value={String(summary.expired)}/>
      <SummaryTile icon="eye-slash" label="Inactives" value={String(summary.inactive)}/>
      <SummaryTile icon="shopping-bag" label="Produits remisés" value={String(summary.discounted_products)}/>
    </section>

    <form action="/panel/admin/store-discounts" className="role-admin__filters bg-white rounded-16 p-12 mt-12" method="get">
      <label><Icon name="search-normal" size={18}/><span className="sr-only">Rechercher une remise</span><input defaultValue={filters.search} maxLength={160} name="search" placeholder="Rechercher un nom de remise"/></label>
      <label><span className="sr-only">Statut</span><select defaultValue={filters.status} name="status"><option value="">Tous les statuts</option><option value="active">Actives</option><option value="inactive">Inactives</option></select></label>
      <label><span className="sr-only">Tri</span><select defaultValue={filters.sort} name="sort">
        <option value="">Plus récentes</option>
        <option value="created_at_asc">Plus anciennes</option>
        <option value="percent_desc">Pourcentage décroissant</option>
        <option value="percent_asc">Pourcentage croissant</option>
        <option value="expire_at_asc">Expire bientôt</option>
        <option value="expire_at_desc">Expire tard</option>
      </select></label>
      <label><span className="sr-only">Commence après</span><input defaultValue={filters.from} name="from" type="date"/></label>
      <label><span className="sr-only">Se termine avant</span><input defaultValue={filters.to} name="to" type="date"/></label>
      <button className="btn btn-primary" type="submit"><Icon name="search-status" size={18}/><span>Filtrer</span></button>
      {filters.search || filters.status || filters.sort || filters.from || filters.to || filters.product
        ? <Link className="btn btn-outline-secondary" href="/panel/admin/store-discounts"><Icon name="refresh-2" size={18}/><span>Réinitialiser</span></Link>
        : null}
    </form>

    {error ? <p className="role-admin__alert is-error mt-12" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}
    {notice ? <p className="role-admin__alert is-success mt-12" role="status"><Icon name="tick-circle" size={18}/>{notice}</p> : null}

    {composing ? <form className="store-discount-admin__editor bg-white rounded-20 p-20 mt-16" onSubmit={save}>
      <header>
        <div><strong>{editing ? "Modifier la remise" : "Nouvelle remise"}</strong><small>{editing ? `Version ${editing.version} · ${editing.usage_count} utilisation${editing.usage_count === 1 ? "" : "s"}` : "Le produit ne doit pas déjà porter une remise active sur cette période."}</small></div>
        <button className="btn btn-outline-secondary" onClick={close} type="button"><Icon name="close-circle" size={17}/><span>Fermer</span></button>
      </header>
      <div className="store-discount-admin__fields">
        <label><span>Produit</span>
          <select onChange={(event) => setDraft((current) => ({ ...current, productID: event.target.value }))} required value={draft.productID}>
            <option value="">Choisir un produit</option>
            {initial.products.map((product) => <option key={product.public_id} value={product.public_id}>
              {(product.title || product.slug)}{product.active_discount ? " — remise active" : ""}
            </option>)}
          </select>
        </label>
        <label><span>Nom (optionnel)</span><input maxLength={255} onChange={(event) => setDraft((current) => ({ ...current, name: event.target.value }))} placeholder="Soldes d’hiver" value={draft.name}/></label>
        <label><span>Pourcentage</span><input max={100} min={1} onChange={(event) => setDraft((current) => ({ ...current, percent: event.target.value }))} required step={1} type="number" value={draft.percent}/></label>
        <label><span>Plafond d’utilisations (optionnel)</span><input min={1} onChange={(event) => setDraft((current) => ({ ...current, usageCap: event.target.value }))} placeholder="Illimité" step={1} type="number" value={draft.usageCap}/></label>
        <label><span>Début</span><input onChange={(event) => setDraft((current) => ({ ...current, startsAt: event.target.value }))} required type="datetime-local" value={draft.startsAt}/></label>
        <label><span>Fin</span><input onChange={(event) => setDraft((current) => ({ ...current, endsAt: event.target.value }))} required type="datetime-local" value={draft.endsAt}/></label>
        <label className="store-discount-admin__switch">
          <input checked={draft.status === "active"} onChange={(event) => setDraft((current) => ({ ...current, status: event.target.checked ? "active" : "inactive" }))} type="checkbox"/>
          <span>Remise active</span>
        </label>
      </div>
      <footer>
        <small><Icon name="shield-tick" size={16}/>Les montants sont calculés en centimes entiers, sans arrondi flottant.</small>
        <button className="btn btn-primary" disabled={Boolean(busy)} type="submit"><Icon name="tick-circle" size={17}/><span>{busy ? "Enregistrement…" : "Enregistrer"}</span></button>
      </footer>
    </form> : null}

    <section className="role-admin__list bg-white rounded-20 mt-16" aria-label="Liste des remises">
      {discounts.map((item) => <article className="store-discount-admin__item" key={item.public_id}>
        <header>
          <span className={`store-discount-admin__status is-${state(item)}`}><Icon name={badge(item)} size={17}/>{label(item)}</span>
          <strong>-{item.percent} %</strong>
          <small>{item.name || "Sans nom"} · {item.product_title || item.product_slug} · V{item.version}</small>
        </header>
        <dl className="store-discount-admin__details">
          <div><dt>Prix normal</dt><dd>{money(item.price_minor, item.currency)}</dd></div>
          <div><dt>Prix remisé</dt><dd>{money(item.discounted_price_minor, item.currency)}</dd></div>
          <div><dt>Début</dt><dd>{moment(item.starts_at)}</dd></div>
          <div><dt>Fin</dt><dd>{moment(item.ends_at)}</dd></div>
          <div><dt>Utilisations</dt><dd>{item.usage_count}{item.usage_cap ? ` / ${item.usage_cap}` : " / illimité"}</dd></div>
          {item.remaining_uses === undefined ? null : <div><dt>Restantes</dt><dd>{item.remaining_uses}</dd></div>}
        </dl>
        <footer>
          <span><Icon name="profile-circle" size={17}/>{item.seller_name || "Vendeur inconnu"}</span>
          <div>
            <button className="btn btn-outline-secondary" disabled={Boolean(busy)} onClick={() => beginEdit(item)} type="button"><Icon name="edit-2" size={17}/><span>Modifier</span></button>
            <button className="btn btn-outline-danger" disabled={Boolean(busy)} onClick={() => void remove(item)} type="button"><Icon name="trash" size={17}/><span>Supprimer</span></button>
          </div>
        </footer>
      </article>)}
      {discounts.length === 0 ? <p className="role-admin__permission-empty">Aucune remise ne correspond à ces filtres.</p> : null}
      <DiscountPagination current={initial.pagination.current_page} filters={filters} last={initial.pagination.last_page}/>
    </section>
  </div>;
}

function SummaryTile({ icon, label, value }: { icon: "discount-shape" | "clock-1" | "archive" | "eye-slash" | "shopping-bag"; label: string; value: string }) {
  return <span className="store-discount-admin__tile"><Icon name={icon} size={20}/><strong>{value}</strong><small>{label}</small></span>;
}

// state distingue les quatre situations réelles d'une remise, que Laravel
// réduisait à son seul champ `status`.
function state(item: AdminStoreDiscount) {
  if (item.status === "inactive") return "inactive";
  if (item.live) return "live";
  return new Date(item.ends_at) <= new Date() ? "expired" : "scheduled";
}

function label(item: AdminStoreDiscount) {
  switch (state(item)) {
    case "live": return "En cours";
    case "scheduled": return "Programmée";
    case "expired": return "Expirée";
    default: return "Inactive";
  }
}

function badge(item: AdminStoreDiscount): "discount-shape" | "clock-1" | "archive" | "eye-slash" {
  switch (state(item)) {
    case "live": return "discount-shape";
    case "scheduled": return "clock-1";
    case "expired": return "archive";
    default: return "eye-slash";
  }
}

function money(minor: number, currency: string) {
  try {
    return new Intl.NumberFormat("fr-FR", { style: "currency", currency }).format(minor / 100);
  } catch {
    return `${(minor / 100).toFixed(2)} ${currency}`;
  }
}

function moment(value: string) {
  return new Date(value).toLocaleString("fr-FR", { dateStyle: "short", timeStyle: "short" });
}

function emptyDraft(productID?: string): Draft {
  const start = new Date();
  const end = new Date(start.valueOf() + 7 * 24 * 60 * 60 * 1000);
  return { productID: productID ?? "", name: "", percent: "10", usageCap: "", status: "inactive", startsAt: local(start), endsAt: local(end) };
}

function fromDiscount(item: AdminStoreDiscount): Draft {
  return {
    productID: item.product_id,
    name: item.name ?? "",
    percent: String(item.percent),
    usageCap: item.usage_cap === undefined ? "" : String(item.usage_cap),
    status: item.status,
    startsAt: local(new Date(item.starts_at)),
    endsAt: local(new Date(item.ends_at)),
  };
}

// local rend l'instant dans le fuseau du navigateur pour `datetime-local`, et
// le formulaire le renvoie en UTC explicite : l'API refuse toute date sans
// fuseau, là où Laravel devinait celui de la plateforme.
function local(value: Date) {
  const shifted = new Date(value.valueOf() - value.getTimezoneOffset() * 60_000);
  return shifted.toISOString().slice(0, 16);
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

function DiscountPagination({ current, filters, last }: { current: number; filters: StoreDiscountFilters; last: number }) {
  if (last <= 1) return null;
  const href = (page: number) => {
    const query = new URLSearchParams({ page: String(page) });
    for (const [key, value] of Object.entries(filters)) {
      if (value) query.set(key, value);
    }
    return `/panel/admin/store-discounts?${query}` as Route;
  };
  return <nav aria-label="Pagination des remises" className="role-admin__pagination">{current > 1 ? <Link href={href(current - 1)}><Icon name="arrow-left" size={17}/>Précédent</Link> : <span/>}<strong>{current}/{last}</strong>{current < last ? <Link href={href(current + 1)}>Suivant<Icon name="arrow-right" size={17}/></Link> : <span/>}</nav>;
}
