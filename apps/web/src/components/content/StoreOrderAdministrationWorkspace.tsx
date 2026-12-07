"use client";

import type { Route } from "next";
import Link from "next/link";
import { useRef, useState } from "react";

import { Icon } from "@/components/theme/Icon";
import type { AdminStoreOrderLine, StoreOrderAdministrationPage, StoreOrderFilters } from "@/lib/store-order-administration-api";

interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string } }

export function StoreOrderAdministrationWorkspace({ initial, filters, inHouse }: {
  initial: StoreOrderAdministrationPage;
  filters: StoreOrderFilters;
  inHouse: boolean;
}) {
  const basePath = inHouse ? "/panel/admin/store-orders/in-house" : "/panel/admin/store-orders";
  const [lines, setLines] = useState(initial.lines);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [tracking, setTracking] = useState<Record<string, string>>({});
  const keys = useRef<Record<string, string>>({});

  const clear = () => { setError(""); setNotice(""); };
  const replaceLine = (line: AdminStoreOrderLine) =>
    setLines((items) => items.map((item) => item.sale_id === line.sale_id ? line : item));

  const ship = async (line: AdminStoreOrderLine) => {
    const code = (tracking[line.sale_id] ?? "").trim();
    if (busy || code.length < 3) {
      setError("Le code de suivi doit comporter au moins trois caractères.");
      return;
    }
    const operation = `tracking:${line.sale_id}:${code}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      const result = await request<{ line: AdminStoreOrderLine }>(`/api/v3/admin/store-orders/${line.sale_id}/tracking-code`, {
        method: "PATCH", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify({ tracking_code: code }),
      });
      delete keys.current[operation];
      replaceLine(result.line);
      setTracking((current) => ({ ...current, [line.sale_id]: "" }));
      setNotice("Le code de suivi est enregistré, et la livraison passe expédiée.");
    } catch (caught) {
      setError(messageOf(caught, "Le code de suivi n’a pas été enregistré."));
    } finally { setBusy(""); }
  };

  // Le remboursement demande une confirmation explicite : c'était une simple
  // visite de lien dans l'ancienne administration.
  const refund = async (line: AdminStoreOrderLine) => {
    if (busy) return;
    const remaining = line.order_total_minor - line.order_refunded_minor;
    if (!window.confirm(
      `Rembourser ${money(line.total_minor, line.currency)} à ${line.buyer_name || "l’acheteur"} ?\n\n`
      + `Cette écriture est définitive et renverse la part de cette ligne au grand livre : `
      + `${money(line.seller_net_minor, line.currency)} au vendeur, `
      + `${money(line.commission_minor, line.currency)} de commission, `
      + `${money(line.tax_minor, line.currency)} de taxe.\n\n`
      + `Reste remboursable sur la commande : ${money(remaining, line.currency)}.`,
    )) return;
    const reason = (window.prompt("Motif du remboursement (au moins trois caractères, optionnel)") ?? "").trim();
    if (reason.length > 0 && reason.length < 3) {
      setError("Le motif doit comporter au moins trois caractères, ou rester vide.");
      return;
    }
    const restock = line.fulfillment_kind === "physical"
      ? window.confirm("Remettre la quantité en stock ?")
      : false;
    const operation = `refund:${line.sale_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      const result = await request<{ refund_id: string; restocked: boolean; amount_minor: number }>(
        `/api/v3/admin/store-orders/${line.sale_id}/refund`,
        { method: "POST", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify({ ...(reason ? { reason } : {}), restock }) },
      );
      delete keys.current[operation];
      const reloaded = await request<AdminStoreOrderLine>(`/api/v3/admin/store-orders/${line.sale_id}`);
      replaceLine(reloaded);
      setNotice(`Remboursement de ${money(result.amount_minor, line.currency)} enregistré${result.restocked ? ", stock remis" : ""}.`);
    } catch (caught) {
      setError(messageOf(caught, "Le remboursement n’a pas été enregistré."));
    } finally { setBusy(""); }
  };

  const summary = initial.summary;
  const currency = lines[0]?.currency ?? "EUR";

  return <div className="role-admin store-order-admin">
    <header className="role-admin__hero bg-white rounded-24 p-24">
      <span><Icon name="receipt-item" size={28}/></span>
      <div>
        <small>{inHouse ? "COMMANDES MAISON" : "COMMANDES DE LA BOUTIQUE"}</small>
        <h1>{inHouse ? "Commandes maison" : "Commandes"}</h1>
        <p>{summary.lines} ligne{summary.lines === 1 ? "" : "s"} : {summary.active} active{summary.active === 1 ? "" : "s"}, {summary.refunded} remboursée{summary.refunded === 1 ? "" : "s"}, {summary.pending_delivery} à expédier. Un remboursement est une écriture, jamais un lien.</p>
      </div>
      <a className="btn btn-outline-secondary" href={exportURL(filters, inHouse)}><Icon name="document-download" size={18}/><span>Exporter</span></a>
    </header>

    <section className="role-admin__filters bg-white rounded-16 p-12 mt-12" aria-label="Synthèse des commandes">
      <SummaryTile icon="card" label="Encaissé" value={money(summary.gross_minor, currency)}/>
      <SummaryTile icon="repeat" label="Remboursé" value={money(summary.refunded_minor, currency)}/>
      <SummaryTile icon="medal" label="Net vendeurs" value={money(summary.seller_net_minor, currency)}/>
      <SummaryTile icon="status-up" label="Commission" value={money(summary.commission_minor, currency)}/>
      <SummaryTile icon="document-upload" label="À expédier" value={String(summary.pending_delivery)}/>
    </section>

    <form action={basePath} className="role-admin__filters bg-white rounded-16 p-12 mt-12" method="get">
      <label><Icon name="search-normal" size={18}/><span className="sr-only">Rechercher une commande</span><input defaultValue={filters.search} maxLength={160} name="search" placeholder="Référence, produit, acheteur, code de suivi"/></label>
      <label><span className="sr-only">Statut</span><select defaultValue={filters.status} name="status"><option value="">Tous les statuts</option><option value="active">Actives</option><option value="refunded">Remboursées</option></select></label>
      <label><span className="sr-only">Livraison</span><select defaultValue={filters.delivery} name="delivery">
        <option value="">Toutes les livraisons</option>
        <option value="pending">À préparer</option>
        <option value="processing">En préparation</option>
        <option value="shipped">Expédiées</option>
        <option value="delivered">Livrées</option>
        <option value="available">Disponibles</option>
        <option value="refunded">Remboursées</option>
        <option value="cancelled">Annulées</option>
      </select></label>
      <label><span className="sr-only">Tri</span><select defaultValue={filters.sort} name="sort">
        <option value="">Plus récentes</option>
        <option value="sold_at_asc">Plus anciennes</option>
        <option value="amount_desc">Montant décroissant</option>
        <option value="amount_asc">Montant croissant</option>
      </select></label>
      <label><span className="sr-only">Depuis</span><input defaultValue={filters.from} name="from" type="date"/></label>
      <label><span className="sr-only">Jusqu’au</span><input defaultValue={filters.to} name="to" type="date"/></label>
      <button className="btn btn-primary" type="submit"><Icon name="search-status" size={18}/><span>Filtrer</span></button>
      {filters.search || filters.status || filters.delivery || filters.sort || filters.from || filters.to || filters.seller
        ? <Link className="btn btn-outline-secondary" href={basePath as Route}><Icon name="refresh-2" size={18}/><span>Réinitialiser</span></Link>
        : null}
    </form>

    {error ? <p className="role-admin__alert is-error mt-12" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}
    {notice ? <p className="role-admin__alert is-success mt-12" role="status"><Icon name="tick-circle" size={18}/>{notice}</p> : null}

    <section className="role-admin__list bg-white rounded-20 mt-16" aria-label="Lignes de commande">
      {lines.map((line) => <article className="store-order-admin__item" key={line.sale_id}>
        <header>
          <span className={`store-order-admin__status is-${line.sale_status}`}><Icon name={line.sale_status === "active" ? "tick-circle" : "repeat"} size={17}/>{line.sale_status === "active" ? "Active" : "Remboursée"}</span>
          {line.fulfillment_status ? <em className="store-order-admin__flag">{deliveryLabel(line.fulfillment_status)}</em> : null}
          <strong>{line.order_reference}</strong>
          <small>{line.product_title || line.product_slug} × {line.quantity} · {line.buyer_name || "Acheteur"} ← {line.seller_name || "Vendeur"}{line.seller_is_staff ? " (personnel)" : ""}</small>
        </header>
        <dl className="store-order-admin__details">
          <div><dt>Total</dt><dd>{money(line.total_minor, line.currency)}</dd></div>
          <div><dt>Taxe</dt><dd>{money(line.tax_minor, line.currency)}</dd></div>
          <div><dt>Commission</dt><dd>{money(line.commission_minor, line.currency)}</dd></div>
          <div><dt>Net vendeur</dt><dd>{money(line.seller_net_minor, line.currency)}</dd></div>
          <div><dt>Vendu le</dt><dd>{day(line.sold_at)}</dd></div>
          <div><dt>Remboursé sur la commande</dt><dd>{money(line.order_refunded_minor, line.currency)} / {money(line.order_total_minor, line.currency)}</dd></div>
          {line.tracking_code ? <div><dt>Code de suivi</dt><dd>{line.tracking_code}</dd></div> : null}
          {line.restocked ? <div><dt>Stock</dt><dd>Remis</dd></div> : null}
        </dl>
        {line.buyer_message ? <p className="store-order-admin__message"><Icon name="message-text" size={16}/>{line.buyer_message}</p> : null}
        <footer>
          {line.fulfillment_kind === "physical" && line.sale_status === "active" && line.fulfillment_status !== "refunded"
            ? <div className="store-order-admin__tracking">
                <input onChange={(event) => setTracking((current) => ({ ...current, [line.sale_id]: event.target.value }))}
                  placeholder={line.tracking_code ? "Nouveau code de suivi" : "Code de suivi"} value={tracking[line.sale_id] ?? ""}/>
                <button className="btn btn-outline-secondary" disabled={Boolean(busy)} onClick={() => void ship(line)} type="button"><Icon name="document-upload" size={17}/><span>Expédier</span></button>
              </div>
            : <span><Icon name="document" size={17}/>{line.fulfillment_kind === "virtual" ? "Produit virtuel, rien à expédier" : "Livraison close"}</span>}
          <div>
            <a className="btn btn-outline-secondary" href={`/api/v3/admin/store-orders/${line.sale_id}/invoice`}><Icon name="receipt-item" size={17}/><span>Facture</span></a>
            {line.sale_status === "active"
              ? <button className="btn btn-outline-danger" disabled={Boolean(busy)} onClick={() => void refund(line)} type="button"><Icon name="repeat" size={17}/><span>Rembourser</span></button>
              : null}
          </div>
        </footer>
      </article>)}
      {lines.length === 0 ? <p className="role-admin__permission-empty">Aucune commande ne correspond à ces filtres.</p> : null}
      <OrderPagination basePath={basePath} current={initial.pagination.current_page} filters={filters} last={initial.pagination.last_page}/>
    </section>
  </div>;
}

function SummaryTile({ icon, label, value }: { icon: "card" | "repeat" | "medal" | "status-up" | "document-upload"; label: string; value: string }) {
  return <span className="store-order-admin__tile"><Icon name={icon} size={20}/><strong>{value}</strong><small>{label}</small></span>;
}

function deliveryLabel(status: string) {
  switch (status) {
    case "pending": return "À préparer";
    case "processing": return "En préparation";
    case "shipped": return "Expédiée";
    case "delivered": return "Livrée";
    case "available": return "Disponible";
    case "refunded": return "Remboursée";
    case "cancelled": return "Annulée";
    default: return status;
  }
}

function money(minor: number, currency: string) {
  try {
    return new Intl.NumberFormat("fr-FR", { style: "currency", currency }).format(minor / 100);
  } catch {
    return `${(minor / 100).toFixed(2)} ${currency}`;
  }
}

function day(value: string) {
  return new Date(value).toLocaleDateString("fr-FR");
}

function exportURL(filters: StoreOrderFilters, inHouse: boolean) {
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(filters)) {
    if (value) query.set(key, value);
  }
  if (inHouse) query.set("in_house", "1");
  const suffix = query.toString();
  return `/api/v3/admin/store-orders/export${suffix ? `?${suffix}` : ""}`;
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

function OrderPagination({ basePath, current, filters, last }: { basePath: string; current: number; filters: StoreOrderFilters; last: number }) {
  if (last <= 1) return null;
  const href = (page: number) => {
    const query = new URLSearchParams({ page: String(page) });
    for (const [key, value] of Object.entries(filters)) {
      if (value) query.set(key, value);
    }
    return `${basePath}?${query}` as Route;
  };
  return <nav aria-label="Pagination des commandes" className="role-admin__pagination">{current > 1 ? <Link href={href(current - 1)}><Icon name="arrow-left" size={17}/>Précédent</Link> : <span/>}<strong>{current}/{last}</strong>{current < last ? <Link href={href(current + 1)}>Suivant<Icon name="arrow-right" size={17}/></Link> : <span/>}</nav>;
}
