"use client";

import type { Route } from "next";
import Link from "next/link";
import { useRef, useState, type FormEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import type {
  AdminStoreProduct,
  ProductFaq,
  StoreProductAdministrationPage,
  StoreProductFilters,
} from "@/lib/store-product-administration-api";

interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string } }

interface Draft {
  creatorID: string;
  categoryID: string;
  productType: "virtual" | "physical";
  slug: string;
  status: "active" | "pending" | "draft" | "inactive";
  title: string;
  summary: string;
  description: string;
  seoDescription: string;
  price: string;
  rewardPoints: string;
  taxBasisPoints: string;
  commissionKind: "percent" | "fixed_amount";
  commissionValue: string;
  deliveryFee: string;
  deliveryDays: string;
  orderingEnabled: boolean;
  unlimitedInventory: boolean;
  inventory: string;
  inventoryWarning: string;
  messageForReviewer: string;
  thumbnail: string;
  images: string;
  videoDemo: string;
}

export function StoreProductAdministrationWorkspace({ initial, filters, inHouse }: {
  initial: StoreProductAdministrationPage;
  filters: StoreProductFilters;
  inHouse: boolean;
}) {
  const basePath = inHouse ? "/panel/admin/store-products/in-house" : "/panel/admin/store-products";
  const [products, setProducts] = useState(initial.products);
  const [detail, setDetail] = useState(initial.detail);
  const [draft, setDraft] = useState<Draft | null>(initial.detail ? fromProduct(initial.detail) : null);
  const [faqs, setFaqs] = useState<ProductFaq[]>(initial.detail?.faqs ?? []);
  const [faqDraft, setFaqDraft] = useState({ title: "", answer: "" });
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const keys = useRef<Record<string, string>>({});

  const clear = () => { setError(""); setNotice(""); };

  const openDetail = async (item: AdminStoreProduct) => {
    if (busy) return;
    setBusy("open:" + item.public_id); clear();
    try {
      const loaded = await request<AdminStoreProduct>(`/api/v3/admin/store-products/${item.public_id}?locale=fr`);
      setDetail(loaded);
      setDraft(fromProduct(loaded));
      setFaqs(loaded.faqs ?? []);
    } catch (caught) {
      setError(messageOf(caught, "La fiche n’a pas pu être chargée."));
    } finally { setBusy(""); }
  };

  const closeDetail = () => { setDetail(null); setDraft(null); setFaqs([]); clear(); };

  const replaceProduct = (item: AdminStoreProduct) =>
    setProducts((items) => items.some((value) => value.public_id === item.public_id)
      ? items.map((value) => value.public_id === item.public_id ? { ...value, ...item } : value)
      : [item, ...items]);

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || !detail || !draft) return;
    const body = toBody(draft, detail.version);
    if (!body) {
      setError("Vérifiez la catégorie, la vignette, au moins une image et un inventaire déclaré.");
      return;
    }
    const operation = `update:${detail.public_id}:${detail.version}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      const result = await request<{ product: AdminStoreProduct }>(`/api/v3/admin/store-products/${detail.public_id}`, {
        method: "PATCH", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify(body),
      });
      delete keys.current[operation];
      const reloaded = await request<AdminStoreProduct>(`/api/v3/admin/store-products/${detail.public_id}?locale=fr`);
      setDetail(reloaded); setDraft(fromProduct(reloaded)); setFaqs(reloaded.faqs ?? []);
      replaceProduct(result.product);
      setNotice("La fiche est enregistrée.");
    } catch (caught) {
      setError(messageOf(caught, "La fiche n’a pas été enregistrée."));
    } finally { setBusy(""); }
  };

  const moderate = async (item: AdminStoreProduct, status: "active" | "inactive" | "pending") => {
    if (busy) return;
    const note = status === "inactive" ? (window.prompt("Motif du rejet (optionnel)") ?? "") : "";
    const operation = `status:${item.public_id}:${status}:${item.version}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      const result = await request<{ product: AdminStoreProduct }>(`/api/v3/admin/store-products/${item.public_id}/status`, {
        method: "PATCH", headers: mutationHeaders(keys.current[operation]),
        body: JSON.stringify({ version: item.version, status, ...(note ? { note } : {}) }),
      });
      delete keys.current[operation];
      replaceProduct(result.product);
      if (detail?.public_id === item.public_id) { setDetail(result.product); setDraft(fromProduct(result.product)); }
      setNotice(status === "active" ? "Le produit est publié." : status === "inactive" ? "Le produit est rejeté." : "Le produit est repassé en attente.");
    } catch (caught) {
      setError(messageOf(caught, "La modération a échoué."));
    } finally { setBusy(""); }
  };

  const remove = async (item: AdminStoreProduct) => {
    if (busy || !window.confirm(`Supprimer « ${item.title || item.slug} » ? Un produit déjà vendu sera archivé, jamais effacé.`)) return;
    const operation = `delete:${item.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      await request<{ product_id: string }>(`/api/v3/admin/store-products/${item.public_id}`, {
        method: "DELETE", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify({ version: item.version }),
      });
      delete keys.current[operation];
      setProducts((items) => items.filter((value) => value.public_id !== item.public_id));
      if (detail?.public_id === item.public_id) closeDetail();
      setNotice("Le produit a été retiré de la boutique.");
    } catch (caught) {
      setError(messageOf(caught, "Le produit n’a pas été retiré."));
    } finally { setBusy(""); }
  };

  const addFaq = async () => {
    if (busy || !detail || !faqDraft.title.trim() || !faqDraft.answer.trim()) return;
    const operation = `faq:${detail.public_id}:${faqDraft.title}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      const result = await request<{ faq: ProductFaq }>(`/api/v3/admin/store-products/${detail.public_id}/faqs`, {
        method: "POST", headers: mutationHeaders(keys.current[operation]),
        body: JSON.stringify({ locale: "fr", title: faqDraft.title.trim(), answer: faqDraft.answer.trim() }),
      });
      delete keys.current[operation];
      setFaqs((items) => [...items, result.faq]);
      setFaqDraft({ title: "", answer: "" });
      setNotice("La question est ajoutée.");
    } catch (caught) {
      setError(messageOf(caught, "La question n’a pas été ajoutée."));
    } finally { setBusy(""); }
  };

  const removeFaq = async (faq: ProductFaq) => {
    if (busy || !detail) return;
    const operation = `faq-delete:${faq.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      await request<{ child_id: string }>(`/api/v3/admin/store-products/${detail.public_id}/faqs/${faq.public_id}`, {
        method: "DELETE", headers: mutationHeaders(keys.current[operation]),
      });
      delete keys.current[operation];
      setFaqs((items) => items.filter((item) => item.public_id !== faq.public_id));
      setNotice("La question est supprimée.");
    } catch (caught) {
      setError(messageOf(caught, "La question n’a pas été supprimée."));
    } finally { setBusy(""); }
  };

  const summary = initial.summary;
  const exportHref = exportURL(filters, inHouse);

  return <div className="role-admin store-product-admin">
    <header className="role-admin__hero bg-white rounded-24 p-24">
      <span><Icon name="shopping-bag" size={28}/></span>
      <div>
        <small>{inHouse ? "PRODUITS MAISON" : "PRODUITS DE LA BOUTIQUE"}</small>
        <h1>{inHouse ? "Produits maison" : "Produits"}</h1>
        <p>{summary.total} produit{summary.total === 1 ? "" : "s"} : {summary.active} publié{summary.active === 1 ? "" : "s"}, {summary.pending} en attente, {summary.inactive} rejeté{summary.inactive === 1 ? "" : "s"}. Trier n’exclut jamais un produit sans vente.</p>
      </div>
      <a className="btn btn-outline-secondary" href={exportHref}><Icon name="document-download" size={18}/><span>Exporter</span></a>
    </header>

    <section className="role-admin__filters bg-white rounded-16 p-12 mt-12" aria-label="Synthèse des produits">
      <SummaryTile icon="tick-circle" label="Publiés" value={String(summary.active)}/>
      <SummaryTile icon="clock-1" label="En attente" value={String(summary.pending)}/>
      <SummaryTile icon="archive" label="Physiques vendus" value={String(summary.physical_sales)}/>
      <SummaryTile icon="document" label="Virtuels vendus" value={String(summary.virtual_sales)}/>
      <SummaryTile icon="card" label="Revenu net" value={money(summary.net_income_minor, initial.options.currency)}/>
    </section>

    <form action={basePath} className="role-admin__filters bg-white rounded-16 p-12 mt-12" method="get">
      <label><Icon name="search-normal" size={18}/><span className="sr-only">Rechercher un produit</span><input defaultValue={filters.search} maxLength={160} name="search" placeholder="Rechercher un titre ou un slug"/></label>
      <label><span className="sr-only">Catégorie</span><select defaultValue={filters.category} name="category"><option value="">Toutes les catégories</option>{initial.options.categories.map((category) => <option key={category.public_id} value={category.public_id}>{category.title || category.slug}</option>)}</select></label>
      <label><span className="sr-only">Statut</span><select defaultValue={filters.status} name="status"><option value="">Tous les statuts</option><option value="active">Publiés</option><option value="pending">En attente</option><option value="draft">Brouillons</option><option value="inactive">Rejetés</option></select></label>
      <label><span className="sr-only">Tri</span><select defaultValue={filters.sort} name="sort">
        <option value="">Plus récents</option>
        <option value="created_at_asc">Plus anciens</option>
        <option value="updated_at_desc">Modifiés récemment</option>
        <option value="price_desc">Prix décroissant</option>
        <option value="price_asc">Prix croissant</option>
        <option value="sales_desc">Plus vendus</option>
        <option value="sales_asc">Moins vendus</option>
        <option value="income_desc">Revenu décroissant</option>
        <option value="income_asc">Revenu croissant</option>
        <option value="inventory_asc">Stock le plus faible</option>
        <option value="inventory_desc">Stock le plus élevé</option>
      </select></label>
      <label className="store-product-admin__check"><input defaultChecked={filters.discounted === "1"} name="discounted" type="checkbox" value="1"/><span>Remisés seulement</span></label>
      <button className="btn btn-primary" type="submit"><Icon name="search-status" size={18}/><span>Filtrer</span></button>
      {filters.search || filters.category || filters.status || filters.sort || filters.discounted || filters.creator
        ? <Link className="btn btn-outline-secondary" href={basePath as Route}><Icon name="refresh-2" size={18}/><span>Réinitialiser</span></Link>
        : null}
    </form>

    {error ? <p className="role-admin__alert is-error mt-12" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}
    {notice ? <p className="role-admin__alert is-success mt-12" role="status"><Icon name="tick-circle" size={18}/>{notice}</p> : null}

    {detail && draft ? <form className="store-product-admin__editor bg-white rounded-20 p-20 mt-16" onSubmit={save}>
      <header>
        <div>
          <strong>{detail.title || detail.slug}</strong>
          <small>Version {detail.version} · {detail.sales_count} vente{detail.sales_count === 1 ? "" : "s"} · {money(detail.net_income_minor, detail.currency)} net</small>
        </div>
        <button className="btn btn-outline-secondary" onClick={closeDetail} type="button"><Icon name="close-circle" size={17}/><span>Fermer</span></button>
      </header>

      <div className="store-product-admin__fields">
        <label><span>Créateur</span><select onChange={(event) => setDraft({ ...draft, creatorID: event.target.value })} required value={draft.creatorID}>
          <option value="">Choisir</option>
          {initial.options.creators.map((creator) => <option key={creator.public_id} value={creator.public_id}>{creator.name}{creator.is_staff ? " (personnel)" : ""}</option>)}
        </select></label>
        <label><span>Catégorie</span><select onChange={(event) => setDraft({ ...draft, categoryID: event.target.value })} required value={draft.categoryID}>
          <option value="">Choisir</option>
          {initial.options.categories.map((category) => <option key={category.public_id} value={category.public_id}>{category.title || category.slug}</option>)}
        </select></label>
        <label><span>Type</span><select onChange={(event) => setDraft({ ...draft, productType: event.target.value as Draft["productType"] })} value={draft.productType}>
          <option value="virtual">Virtuel</option><option value="physical">Physique</option>
        </select></label>
        <label><span>Statut</span><select onChange={(event) => setDraft({ ...draft, status: event.target.value as Draft["status"] })} value={draft.status}>
          <option value="draft">Brouillon</option><option value="pending">En attente</option><option value="active">Publié</option><option value="inactive">Rejeté</option>
        </select></label>
        <label><span>Slug</span><input onChange={(event) => setDraft({ ...draft, slug: event.target.value })} pattern="[a-z0-9]+(-[a-z0-9]+)*" value={draft.slug}/></label>
        <label><span>Titre</span><input maxLength={255} onChange={(event) => setDraft({ ...draft, title: event.target.value })} required value={draft.title}/></label>
        <label className="is-wide"><span>Description SEO</span><input maxLength={255} onChange={(event) => setDraft({ ...draft, seoDescription: event.target.value })} value={draft.seoDescription}/></label>
        <label className="is-wide"><span>Résumé</span><textarea onChange={(event) => setDraft({ ...draft, summary: event.target.value })} required rows={2} value={draft.summary}/></label>
        <label className="is-wide"><span>Description</span><textarea onChange={(event) => setDraft({ ...draft, description: event.target.value })} required rows={5} value={draft.description}/></label>
        <label><span>Prix ({detail.currency}, en centimes)</span><input min={0} onChange={(event) => setDraft({ ...draft, price: event.target.value })} step={1} type="number" value={draft.price}/></label>
        <label><span>Points de fidélité</span><input min={0} onChange={(event) => setDraft({ ...draft, rewardPoints: event.target.value })} step={1} type="number" value={draft.rewardPoints}/></label>
        <label><span>Taxe (points de base)</span><input max={10000} min={0} onChange={(event) => setDraft({ ...draft, taxBasisPoints: event.target.value })} step={1} type="number" value={draft.taxBasisPoints}/></label>
        <label><span>Type de commission</span><select onChange={(event) => setDraft({ ...draft, commissionKind: event.target.value as Draft["commissionKind"], commissionValue: "" })} value={draft.commissionKind}>
          <option value="percent">Pourcentage</option><option value="fixed_amount">Montant fixe</option>
        </select></label>
        <label><span>{draft.commissionKind === "percent" ? "Commission (points de base)" : `Commission (${detail.currency}, en centimes)`}</span>
          <input max={draft.commissionKind === "percent" ? 10000 : undefined} min={0} onChange={(event) => setDraft({ ...draft, commissionValue: event.target.value })} step={1} type="number" value={draft.commissionValue}/>
        </label>
        <label><span>Frais de livraison (centimes)</span><input min={0} onChange={(event) => setDraft({ ...draft, deliveryFee: event.target.value })} step={1} type="number" value={draft.deliveryFee}/></label>
        <label><span>Délai de livraison (jours)</span><input min={0} onChange={(event) => setDraft({ ...draft, deliveryDays: event.target.value })} step={1} type="number" value={draft.deliveryDays}/></label>
        <label><span>Inventaire</span><input disabled={draft.unlimitedInventory} min={0} onChange={(event) => setDraft({ ...draft, inventory: event.target.value })} step={1} type="number" value={draft.inventory}/></label>
        <label><span>Seuil d’alerte</span><input min={0} onChange={(event) => setDraft({ ...draft, inventoryWarning: event.target.value })} step={1} type="number" value={draft.inventoryWarning}/></label>
        <label className="store-product-admin__switch"><input checked={draft.unlimitedInventory} onChange={(event) => setDraft({ ...draft, unlimitedInventory: event.target.checked })} type="checkbox"/><span>Stock illimité</span></label>
        <label className="store-product-admin__switch"><input checked={draft.orderingEnabled} onChange={(event) => setDraft({ ...draft, orderingEnabled: event.target.checked })} type="checkbox"/><span>Commande activée</span></label>
        <label className="is-wide"><span>Vignette</span><input onChange={(event) => setDraft({ ...draft, thumbnail: event.target.value })} required value={draft.thumbnail}/></label>
        <label className="is-wide"><span>Images (une par ligne, au moins une)</span><textarea onChange={(event) => setDraft({ ...draft, images: event.target.value })} required rows={3} value={draft.images}/></label>
        <label className="is-wide"><span>Vidéo de démonstration</span><input onChange={(event) => setDraft({ ...draft, videoDemo: event.target.value })} value={draft.videoDemo}/></label>
        <label className="is-wide"><span>Message au relecteur</span><textarea maxLength={2000} onChange={(event) => setDraft({ ...draft, messageForReviewer: event.target.value })} rows={2} value={draft.messageForReviewer}/></label>
      </div>

      {detail.selected_specifications && detail.selected_specifications.length > 0
        ? <dl className="store-product-admin__details">
            {detail.selected_specifications.map((specification) => <div key={specification.public_id}>
              <dt>{specification.label || specification.input_type}</dt>
              <dd>{specification.value || `${(specification.multi_values ?? []).length} valeur(s)`}</dd>
            </div>)}
          </dl>
        : null}

      <section className="store-product-admin__faqs" aria-label="Questions fréquentes">
        <header><strong>Questions fréquentes</strong><small>{faqs.length} question{faqs.length === 1 ? "" : "s"}</small></header>
        {faqs.map((faq) => <article key={faq.public_id}>
          <div><strong>{faq.title}</strong><small>{faq.answer}</small></div>
          <button className="btn btn-outline-danger" disabled={Boolean(busy)} onClick={() => void removeFaq(faq)} type="button"><Icon name="trash" size={16}/><span>Retirer</span></button>
        </article>)}
        <div className="store-product-admin__faq-new">
          <input onChange={(event) => setFaqDraft({ ...faqDraft, title: event.target.value })} placeholder="Question" value={faqDraft.title}/>
          <input onChange={(event) => setFaqDraft({ ...faqDraft, answer: event.target.value })} placeholder="Réponse" value={faqDraft.answer}/>
          <button className="btn btn-outline-secondary" disabled={Boolean(busy)} onClick={() => void addFaq()} type="button"><Icon name="add-square" size={16}/><span>Ajouter</span></button>
        </div>
      </section>

      <footer>
        <small><Icon name="shield-tick" size={16}/>Les montants sont en centimes entiers. Publier exige une fiche complète.</small>
        <button className="btn btn-primary" disabled={Boolean(busy)} type="submit"><Icon name="tick-circle" size={17}/><span>{busy ? "Enregistrement…" : "Enregistrer la fiche"}</span></button>
      </footer>
    </form> : null}

    <section className="role-admin__list bg-white rounded-20 mt-16" aria-label="Liste des produits">
      {products.map((item) => <article className="store-product-admin__item" key={item.public_id}>
        <header>
          <span className={`store-product-admin__status is-${item.status}`}><Icon name={badge(item.status)} size={17}/>{label(item.status)}</span>
          <strong>{item.title || item.slug}</strong>
          <small>{item.creator_name || "Créateur inconnu"}{item.creator_is_staff ? " (personnel)" : ""} · {item.category_title || "Sans catégorie"} · V{item.version}</small>
          {item.has_live_discount ? <em className="store-product-admin__flag"><Icon name="discount-shape" size={15}/>Remisé</em> : null}
        </header>
        <dl className="store-product-admin__details">
          <div><dt>Prix</dt><dd>{money(item.price_minor, item.currency)}</dd></div>
          <div><dt>Type</dt><dd>{item.product_type === "virtual" ? "Virtuel" : "Physique"}</dd></div>
          <div><dt>Stock</dt><dd>{item.unlimited_inventory ? "Illimité" : `${item.remaining_inventory ?? 0} / ${item.inventory ?? 0}`}</dd></div>
          <div><dt>Ventes</dt><dd>{item.sales_count}</dd></div>
          <div><dt>Revenu net</dt><dd>{money(item.net_income_minor, item.currency)}</dd></div>
          <div><dt>Note</dt><dd>{item.rating} ({item.review_count})</dd></div>
        </dl>
        <footer>
          <span><Icon name="calendar" size={17}/>{item.published_at ? `Publié le ${day(item.published_at)}` : item.submitted_at ? `Soumis le ${day(item.submitted_at)}` : `Créé le ${day(item.created_at)}`}</span>
          <div>
            <button className="btn btn-outline-secondary" disabled={Boolean(busy)} onClick={() => void openDetail(item)} type="button"><Icon name="edit-2" size={17}/><span>Ouvrir</span></button>
            {item.status !== "active"
              ? <button className="btn btn-primary" disabled={Boolean(busy)} onClick={() => void moderate(item, "active")} type="button"><Icon name="tick-circle" size={17}/><span>Publier</span></button>
              : <button className="btn btn-outline-secondary" disabled={Boolean(busy)} onClick={() => void moderate(item, "pending")} type="button"><Icon name="eye-slash" size={17}/><span>Dépublier</span></button>}
            {item.status !== "inactive"
              ? <button className="btn btn-outline-secondary" disabled={Boolean(busy)} onClick={() => void moderate(item, "inactive")} type="button"><Icon name="close-circle" size={17}/><span>Rejeter</span></button>
              : null}
            <button className="btn btn-outline-danger" disabled={Boolean(busy)} onClick={() => void remove(item)} type="button"><Icon name="trash" size={17}/><span>Retirer</span></button>
          </div>
        </footer>
      </article>)}
      {products.length === 0 ? <p className="role-admin__permission-empty">Aucun produit ne correspond à ces filtres.</p> : null}
      <ProductPagination basePath={basePath} current={initial.pagination.current_page} filters={filters} last={initial.pagination.last_page}/>
    </section>
  </div>;
}

function SummaryTile({ icon, label, value }: { icon: "tick-circle" | "clock-1" | "archive" | "document" | "card"; label: string; value: string }) {
  return <span className="store-product-admin__tile"><Icon name={icon} size={20}/><strong>{value}</strong><small>{label}</small></span>;
}

function label(status: AdminStoreProduct["status"]) {
  switch (status) {
    case "active": return "Publié";
    case "pending": return "En attente";
    case "draft": return "Brouillon";
    default: return "Rejeté";
  }
}

function badge(status: AdminStoreProduct["status"]): "tick-circle" | "clock-1" | "note-2" | "close-circle" {
  switch (status) {
    case "active": return "tick-circle";
    case "pending": return "clock-1";
    case "draft": return "note-2";
    default: return "close-circle";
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

function fromProduct(item: AdminStoreProduct): Draft {
  const translation = (item.translations ?? []).find((value) => value.locale === "fr") ?? (item.translations ?? [])[0];
  const media = item.media ?? [];
  return {
    creatorID: item.creator_id,
    categoryID: item.category_id ?? "",
    productType: item.product_type,
    slug: item.slug,
    status: item.status,
    title: translation?.title ?? item.title ?? "",
    summary: translation?.summary ?? "",
    description: translation?.description ?? "",
    seoDescription: translation?.seo_description ?? "",
    price: String(item.price_minor),
    rewardPoints: item.reward_points === undefined ? "" : String(item.reward_points),
    taxBasisPoints: item.tax_basis_points === undefined ? "" : String(item.tax_basis_points),
    commissionKind: item.commission.kind,
    commissionValue: item.commission.kind === "percent"
      ? (item.commission.basis_points == null ? "" : String(item.commission.basis_points))
      : (item.commission.fixed_minor == null ? "" : String(item.commission.fixed_minor)),
    deliveryFee: item.delivery_fee_minor === undefined ? "" : String(item.delivery_fee_minor),
    deliveryDays: item.delivery_estimated_days === undefined ? "" : String(item.delivery_estimated_days),
    orderingEnabled: item.ordering_enabled,
    unlimitedInventory: item.unlimited_inventory,
    inventory: item.inventory === undefined ? "" : String(item.inventory),
    inventoryWarning: item.inventory_warning === undefined ? "" : String(item.inventory_warning),
    messageForReviewer: item.message_for_reviewer ?? "",
    thumbnail: media.find((value) => value.kind === "thumbnail")?.path ?? "",
    images: media.filter((value) => value.kind === "image").map((value) => value.path).join("\n"),
    videoDemo: media.find((value) => value.kind === "video")?.path ?? "",
  };
}

// toBody refuse une fiche incomplète avant l'envoi : l'API la refuserait de
// toute façon, autant le dire tout de suite.
function toBody(draft: Draft, version: number) {
  const images = draft.images.split("\n").map((value) => value.trim()).filter(Boolean);
  if (!draft.creatorID || !draft.categoryID || !draft.title.trim() || !draft.summary.trim() || !draft.description.trim()) return null;
  if (!draft.thumbnail.trim() || images.length === 0) return null;
  if (!draft.unlimitedInventory && draft.inventory.trim() === "") return null;
  const integer = (value: string) => value.trim() === "" ? null : Number(value);
  const commissionValue = integer(draft.commissionValue);
  return {
    version,
    creator_id: draft.creatorID,
    category_id: draft.categoryID,
    product_type: draft.productType,
    slug: draft.slug.trim() || undefined,
    status: draft.status,
    locale: "fr",
    title: draft.title.trim(),
    summary: draft.summary,
    description: draft.description,
    seo_description: draft.seoDescription.trim() || undefined,
    price_minor: integer(draft.price) ?? 0,
    reward_points: integer(draft.rewardPoints),
    tax_basis_points: integer(draft.taxBasisPoints),
    commission: draft.commissionKind === "percent"
      ? { kind: "percent" as const, basis_points: commissionValue }
      : { kind: "fixed_amount" as const, fixed_minor: commissionValue },
    delivery_fee_minor: integer(draft.deliveryFee),
    delivery_estimated_days: integer(draft.deliveryDays),
    ordering_enabled: draft.orderingEnabled,
    unlimited_inventory: draft.unlimitedInventory,
    inventory: draft.unlimitedInventory ? null : integer(draft.inventory),
    inventory_warning: integer(draft.inventoryWarning),
    message_for_reviewer: draft.messageForReviewer.trim() || undefined,
    thumbnail: draft.thumbnail.trim(),
    images,
    video_demo: draft.videoDemo.trim() || undefined,
  };
}

function exportURL(filters: StoreProductFilters, inHouse: boolean) {
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(filters)) {
    if (value) query.set(key, value);
  }
  if (inHouse) query.set("in_house", "1");
  const suffix = query.toString();
  return `/api/v3/admin/store-products/export${suffix ? `?${suffix}` : ""}`;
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

function ProductPagination({ basePath, current, filters, last }: { basePath: string; current: number; filters: StoreProductFilters; last: number }) {
  if (last <= 1) return null;
  const href = (page: number) => {
    const query = new URLSearchParams({ page: String(page) });
    for (const [key, value] of Object.entries(filters)) {
      if (value) query.set(key, value);
    }
    return `${basePath}?${query}` as Route;
  };
  return <nav aria-label="Pagination des produits" className="role-admin__pagination">{current > 1 ? <Link href={href(current - 1)}><Icon name="arrow-left" size={17}/>Précédent</Link> : <span/>}<strong>{current}/{last}</strong>{current < last ? <Link href={href(current + 1)}>Suivant<Icon name="arrow-right" size={17}/></Link> : <span/>}</nav>;
}
