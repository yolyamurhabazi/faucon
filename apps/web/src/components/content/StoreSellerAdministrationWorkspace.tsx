"use client";

import type { Route } from "next";
import Link from "next/link";

import { Icon } from "@/components/theme/Icon";
import type { AdminStoreSeller, StoreSellerAdministrationPage, StoreSellerFilters } from "@/lib/store-seller-administration-api";

export function StoreSellerAdministrationWorkspace({ initial, filters }: { initial: StoreSellerAdministrationPage; filters: StoreSellerFilters }) {
  const summary = initial.summary;
  const reference = initial.sellers.find((seller) => seller.currency)?.currency ?? "EUR";

  return <div className="role-admin store-seller-admin">
    <header className="role-admin__hero bg-white rounded-24 p-24"><span><Icon name="shopping-bag" size={28}/></span><div><small>VENDEURS DE LA BOUTIQUE</small><h1>Vendeurs</h1><p>{summary.sellers} vendeur{summary.sellers === 1 ? "" : "s"} pour {summary.products} produit{summary.products === 1 ? "" : "s"}. Cet écran est en lecture seule : un compte se modifie depuis l’administration des comptes.</p></div></header>

    <section className="role-admin__filters bg-white rounded-16 p-12 mt-12" aria-label="Synthèse des vendeurs">
      <SummaryTile icon="profile-2user" label="Vendeurs actifs" value={String(summary.sellers)}/>
      <SummaryTile icon="shopping-cart" label="Produits en catalogue" value={String(summary.products)}/>
      <SummaryTile icon="document-upload" label="Livraisons à traiter" value={String(summary.pending_deliveries)}/>
      <SummaryTile icon="card" label="Net vendeurs" value={money(summary.net_sales_minor, reference)}/>
      <SummaryTile icon="receipt-item" label="Remboursé" value={money(summary.refunded_sales_minor, reference)}/>
    </section>

    <form action="/panel/admin/store-sellers" className="role-admin__filters bg-white rounded-16 p-12 mt-12" method="get">
      <label><Icon name="search-normal" size={18}/><span className="sr-only">Rechercher un vendeur</span><input defaultValue={filters.search} maxLength={160} name="search" placeholder="Rechercher un nom de vendeur"/></label>
      <label><span className="sr-only">Rôle</span><select defaultValue={filters.role} name="role"><option value="">Tous les rôles</option>{initial.roles.map((option) => <option key={option.code} value={option.code}>{option.label} ({option.sellers})</option>)}</select></label>
      <label><span className="sr-only">Groupe</span><select defaultValue={filters.group} name="group"><option value="">Tous les groupes</option>{initial.groups.map((option) => <option key={option.public_id ?? option.code} value={option.public_id ?? ""}>{option.label} ({option.sellers})</option>)}</select></label>
      <button className="btn btn-primary" type="submit"><Icon name="search-status" size={18}/><span>Filtrer</span></button>
      {filters.search || filters.role || filters.group ? <Link className="btn btn-outline-secondary" href="/panel/admin/store-sellers"><Icon name="refresh-2" size={18}/><span>Réinitialiser</span></Link> : null}
    </form>

    <section className="role-admin__list bg-white rounded-20 mt-16" aria-label="Liste des vendeurs">
      {initial.sellers.map((seller) => <article className="store-seller-admin__item" key={seller.public_id}>
        <header>
          <span className={`store-seller-admin__status is-${seller.banned ? "banned" : seller.status}`}><Icon name={seller.banned ? "close-circle" : "shield-tick"} size={17}/>{seller.banned ? "Banni" : seller.status === "active" ? "Actif" : seller.status}</span>
          <strong>{seller.display_name}</strong>
          <small>{seller.roles.length > 0 ? seller.roles.join(", ") : "Aucun rôle"}{seller.groups.length > 0 ? ` · ${seller.groups.join(", ")}` : ""}</small>
        </header>
        <dl className="store-seller-admin__details">
          <div><dt>Produits</dt><dd>{seller.products_total}</dd></div>
          <div><dt>Publiés</dt><dd>{seller.published_products}</dd></div>
          <div><dt>Virtuels</dt><dd>{seller.virtual_products}</dd></div>
          <div><dt>Physiques</dt><dd>{seller.physical_products}</dd></div>
          <div><dt>Livraisons à traiter</dt><dd>{seller.pending_deliveries}</dd></div>
          <div><dt>Ventes</dt><dd>{seller.sales_count}</dd></div>
          <div><dt>Net encaissé</dt><dd>{money(seller.net_sales_minor, seller.currency ?? reference)}</dd></div>
          <div><dt>Dont virtuel</dt><dd>{money(seller.virtual_sales_minor, seller.currency ?? reference)}</dd></div>
          <div><dt>Dont physique</dt><dd>{money(seller.physical_sales_minor, seller.currency ?? reference)}</dd></div>
          <div><dt>Remboursé</dt><dd>{money(seller.refunded_sales_minor, seller.currency ?? reference)}</dd></div>
        </dl>
        <footer>
          <span><Icon name="calendar" size={17}/>{dates(seller)}</span>
          <Link className="btn btn-outline-secondary" href={`/panel/admin/accounts?search=${encodeURIComponent(seller.display_name)}` as Route}><Icon name="profile-circle" size={17}/><span>Ouvrir le compte</span></Link>
        </footer>
      </article>)}
      {initial.sellers.length === 0 ? <p className="role-admin__permission-empty">Aucun vendeur ne correspond à ces filtres.</p> : null}
      <SellerPagination current={initial.pagination.current_page} filters={filters} last={initial.pagination.last_page}/>
    </section>
  </div>;
}

function SummaryTile({ icon, label, value }: { icon: "profile-2user" | "shopping-cart" | "document-upload" | "card" | "receipt-item"; label: string; value: string }) {
  return <span className="store-seller-admin__tile"><Icon name={icon} size={20}/><strong>{value}</strong><small>{label}</small></span>;
}

// Les montants arrivent en unités mineures entières : la division par cent est
// la seule conversion, faite à l'affichage et jamais dans un calcul.
function money(minor: number, currency: string) {
  try {
    return new Intl.NumberFormat("fr-FR", { style: "currency", currency }).format(minor / 100);
  } catch {
    return `${(minor / 100).toFixed(2)} ${currency}`;
  }
}

function dates(seller: AdminStoreSeller) {
  const day = (value?: string) => (value ? new Date(value).toLocaleDateString("fr-FR") : null);
  const first = day(seller.first_product_at); const last = day(seller.last_sale_at);
  if (first && last) return `Premier produit le ${first} · dernière vente le ${last}`;
  if (first) return `Premier produit le ${first} · aucune vente`;
  return "Aucun produit daté";
}

function SellerPagination({ current, filters, last }: { current: number; filters: StoreSellerFilters; last: number }) {
  if (last <= 1) return null;
  const href = (page: number) => {
    const query = new URLSearchParams({ page: String(page) });
    for (const [key, value] of Object.entries(filters)) {
      if (value) query.set(key, value);
    }
    return `/panel/admin/store-sellers?${query}` as Route;
  };
  return <nav aria-label="Pagination des vendeurs" className="role-admin__pagination">{current > 1 ? <Link href={href(current - 1)}><Icon name="arrow-left" size={17}/>Précédent</Link> : <span/>}<strong>{current}/{last}</strong>{current < last ? <Link href={href(current + 1)}>Suivant<Icon name="arrow-right" size={17}/></Link> : <span/>}</nav>;
}
