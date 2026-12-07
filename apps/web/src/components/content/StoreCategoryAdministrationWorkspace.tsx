"use client";

import type { Route } from "next";
import Link from "next/link";
import { useEffect, useRef, useState, type FormEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import type { AdminStoreCategory, StoreCategoryAdministrationPage } from "@/lib/store-category-administration-api";

interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string } }
interface Draft {
  parentID: string;
  slug: string;
  enabled: boolean;
  displayOrder: number;
  icon: string;
  title: string;
  subtitle: string;
  seoTitle: string;
  seoDescription: string;
}

export function StoreCategoryAdministrationWorkspace({ initial, initialMode, initialCategory, search }: { initial: StoreCategoryAdministrationPage; initialMode: "create" | "edit"; initialCategory: string; search: string }) {
  const first = initial.categories.find((item) => item.public_id === initialCategory || String(item.legacy_id) === initialCategory) ?? initial.categories[0];
  const requestedID = initialMode === "create" ? "" : initialCategory || first?.public_id || "";
  const [categories, setCategories] = useState(initial.categories);
  const [selectedID, setSelectedID] = useState(requestedID);
  const [detail, setDetail] = useState<AdminStoreCategory | null>(first && (requestedID === first.public_id || requestedID === String(first.legacy_id)) ? first : initialCategory ? null : first ?? null);
  const [creating, setCreating] = useState(initialMode === "create");
  const [draft, setDraft] = useState<Draft>(() => (initialMode === "create" ? emptyDraft() : fromCategory(first)));
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const keys = useRef<Record<string, string>>({});

  useEffect(() => {
    if (!selectedID || creating || detail?.public_id === selectedID || String(detail?.legacy_id ?? "") === selectedID) return;
    const controller = new AbortController();
    void request<AdminStoreCategory>(`/api/v3/admin/store-categories/${selectedID}`, { signal: controller.signal })
      .then((item) => { setDetail(item); setSelectedID(item.public_id); setDraft(fromCategory(item)); })
      .catch((caught) => { if ((caught as Error).name !== "AbortError") setError(messageOf(caught, "La catégorie boutique n’a pas pu être chargée.")); });
    return () => controller.abort();
  }, [selectedID, creating, detail]);

  const clear = () => { setError(""); setNotice(""); };
  const choose = (item: AdminStoreCategory) => { setSelectedID(item.public_id); setDetail(item); setCreating(false); setDraft(fromCategory(item)); clear(); };
  const beginCreate = () => { setSelectedID(""); setDetail(null); setCreating(true); setDraft(emptyDraft()); clear(); };
  const replaceCategory = (item: AdminStoreCategory) => setCategories((items) => (items.some((value) => value.public_id === item.public_id) ? items.map((value) => (value.public_id === item.public_id ? item : value)) : [item, ...items]));

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || (!creating && !detail)) return;
    if (draft.title.trim().length < 3 || draft.subtitle.trim().length < 3 || draft.icon.trim() === "") {
      setError("Un titre et un sous-titre de trois caractères au moins, ainsi qu’une icône, sont exigés.");
      return;
    }
    const operation = creating ? "create" : `update:${detail?.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      const body = {
        ...(creating ? {} : { version: detail?.version }),
        parent_id: draft.parentID,
        slug: draft.slug.trim(),
        enabled: draft.enabled,
        display_order: draft.displayOrder,
        icon: draft.icon.trim(),
        locale: "fr",
        title: draft.title.trim(),
        subtitle: draft.subtitle.trim(),
        seo_title: draft.seoTitle.trim(),
        seo_description: draft.seoDescription.trim(),
      };
      const result = await request<{ category: AdminStoreCategory; reused?: boolean }>(creating ? "/api/v3/admin/store-categories" : `/api/v3/admin/store-categories/${detail?.public_id}`, { method: creating ? "POST" : "PATCH", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify(body) });
      delete keys.current[operation];
      replaceCategory(result.category);
      setSelectedID(result.category.public_id); setDetail(result.category); setDraft(fromCategory(result.category)); setCreating(false);
      setNotice(`La catégorie boutique a été ${creating ? "créée" : "mise à jour"}, versionnée et journalisée.`);
    } catch (caught) {
      setError(messageOf(caught, "La catégorie boutique n’a pas été enregistrée."));
    } finally { setBusy(""); }
  };

  const remove = async () => {
    if (!detail || busy || !window.confirm(`Supprimer « ${detail.title} » de la boutique ?`)) return;
    const operation = `delete:${detail.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      await request<{ category_id: string }>(`/api/v3/admin/store-categories/${detail.public_id}`, { method: "DELETE", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify({ version: detail.version }) });
      delete keys.current[operation];
      const remaining = categories.filter((item) => item.public_id !== detail.public_id);
      const next = remaining[0] ?? null;
      setCategories(remaining); setSelectedID(next?.public_id ?? ""); setDetail(next); setDraft(fromCategory(next));
      setNotice("La catégorie boutique a été supprimée.");
    } catch (caught) {
      setError(messageOf(caught, "La catégorie boutique n’a pas été supprimée."));
    } finally { setBusy(""); }
  };

  const parentChoices = initial.parents.filter((item) => item.public_id !== detail?.public_id);
  const blockedByUse = Boolean(detail && (detail.child_count > 0 || detail.product_count > 0));

  return <div className="role-admin store-category-admin">
    <header className="role-admin__hero bg-white rounded-24 p-24"><span><Icon name="shopping-bag" size={28}/></span><div><small>TAXONOMIE BOUTIQUE</small><h1>Catégories boutique</h1><p>{initial.pagination.total} catégorie{initial.pagination.total === 1 ? "" : "s"}. Une catégorie qui porte encore une sous-catégorie ou un produit ne peut pas être supprimée.</p></div><button className="btn btn-primary" onClick={beginCreate} type="button"><Icon name="add" size={19}/><span>Nouvelle catégorie</span></button></header>

    <form action="/panel/admin/store-categories" className="role-admin__filters bg-white rounded-16 p-12 mt-12" method="get"><label><Icon name="search-normal" size={18}/><span className="sr-only">Rechercher une catégorie boutique</span><input defaultValue={search} maxLength={160} name="search" placeholder="Rechercher une catégorie"/></label><button className="btn btn-primary" type="submit"><Icon name="search-status" size={18}/><span>Filtrer</span></button>{search ? <Link className="btn btn-outline-secondary" href="/panel/admin/store-categories"><Icon name="refresh-2" size={18}/><span>Réinitialiser</span></Link> : null}</form>

    {error ? <p className="role-admin__alert is-error mt-12" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}
    {notice ? <p className="role-admin__alert is-success mt-12" role="status"><Icon name="tick-circle" size={18}/>{notice}</p> : null}

    <section className="role-admin__workspace mt-16">
      <aside aria-label="Liste des catégories boutique" className="role-admin__list bg-white rounded-20">
        {categories.map((item) => <button className={`role-admin__item${selectedID === item.public_id ? " is-active" : ""}`} key={item.public_id} onClick={() => choose(item)} type="button"><span><Icon name={item.parent_id ? "book-1" : "shopping-bag"} size={20}/></span><span><strong>{item.title || item.slug}</strong><small>{item.parent_title ? `${item.parent_title} · ` : ""}{item.slug} · {item.child_count} sous-catégorie{item.child_count === 1 ? "" : "s"} · {item.product_count} produit{item.product_count === 1 ? "" : "s"}</small></span><em>V{item.version}</em></button>)}
        {categories.length === 0 ? <p className="role-admin__permission-empty">Aucune catégorie boutique ne correspond à cette recherche.</p> : null}
        <StoreCategoryPagination current={initial.pagination.current_page} last={initial.pagination.last_page} search={search}/>
      </aside>

      <div className="role-admin__editor bg-white rounded-20">
        <header><span><Icon name={creating ? "add" : "shopping-bag"} size={25}/></span><div><small>{creating ? "NOUVELLE CATÉGORIE" : "CATÉGORIE VERSIONNÉE"}</small><h2>{creating ? "Créer une catégorie boutique" : detail?.title ?? "Sélectionnez une catégorie"}</h2><p>La taxonomie reste à deux niveaux et le slug est unique. Les deux sont validés côté serveur.</p></div></header>
        {creating || detail ? <form onSubmit={(event) => void save(event)}><fieldset disabled={Boolean(busy)}>
          <div className="role-admin__fields category-admin__fields">
            <label><span>Titre</span><input maxLength={255} minLength={3} onChange={(event) => setDraft((current) => ({ ...current, title: event.target.value }))} required value={draft.title}/></label>
            <label><span>Sous-titre</span><input maxLength={1000} minLength={3} onChange={(event) => setDraft((current) => ({ ...current, subtitle: event.target.value }))} required value={draft.subtitle}/></label>
            <label><span>Icône Iconsax ou chemin relatif</span><input maxLength={500} onChange={(event) => setDraft((current) => ({ ...current, icon: event.target.value }))} placeholder="shopping-bag" required value={draft.icon}/></label>
            <label><span>Slug (dérivé du titre si vide)</span><input maxLength={255} onChange={(event) => setDraft((current) => ({ ...current, slug: event.target.value }))} placeholder="livres-et-guides" value={draft.slug}/></label>
            <label><span>Catégorie parente</span><select disabled={Boolean(detail && detail.child_count > 0)} onChange={(event) => setDraft((current) => ({ ...current, parentID: event.target.value }))} value={draft.parentID}><option value="">Aucune, catégorie racine</option>{parentChoices.map((item) => <option key={item.public_id} value={item.public_id}>{item.title || item.slug}</option>)}</select></label>
            <label><span>Ordre d’affichage</span><input max={1000000} min={0} onChange={(event) => setDraft((current) => ({ ...current, displayOrder: Number(event.target.value) || 0 }))} type="number" value={draft.displayOrder}/></label>
            <label><span>Titre SEO bas de page</span><input maxLength={255} onChange={(event) => setDraft((current) => ({ ...current, seoTitle: event.target.value }))} value={draft.seoTitle}/></label>
            <label><span>Description SEO bas de page</span><textarea maxLength={50000} onChange={(event) => setDraft((current) => ({ ...current, seoDescription: event.target.value }))} rows={3} value={draft.seoDescription}/></label>
            <label className="role-admin__switch"><input checked={draft.enabled} onChange={(event) => setDraft((current) => ({ ...current, enabled: event.target.checked }))} type="checkbox"/><span>Catégorie visible dans la boutique</span></label>
          </div>
          <footer>
            <span><Icon name="shield-security" size={18}/>{creating ? "Version initiale" : `Version ${detail?.version}`}</span>
            <div>
              {!creating && detail ? <button className="btn btn-outline-danger" disabled={Boolean(busy) || blockedByUse} onClick={() => void remove()} title={blockedByUse ? "Cette catégorie porte encore des sous-catégories ou des produits." : undefined} type="button"><Icon name="trash" size={18}/><span>Supprimer</span></button> : null}
              <button className="btn btn-primary" disabled={Boolean(busy)} type="submit"><Icon name={busy ? "refresh-2" : "tick-circle"} size={18}/><span>{creating ? "Créer" : "Enregistrer"}</span></button>
            </div>
          </footer>
        </fieldset></form> : <div className="role-admin__empty"><Icon name="shopping-bag" size={44}/><strong>Sélectionnez ou créez une catégorie</strong></div>}
      </div>
    </section>
  </div>;
}

function emptyDraft(): Draft {
  return { parentID: "", slug: "", enabled: true, displayOrder: 0, icon: "shopping-bag", title: "", subtitle: "", seoTitle: "", seoDescription: "" };
}

function fromCategory(item: AdminStoreCategory | null | undefined): Draft {
  if (!item) return emptyDraft();
  return { parentID: item.parent_id ?? "", slug: item.slug, enabled: item.enabled, displayOrder: item.display_order, icon: item.icon ?? "", title: item.title, subtitle: item.subtitle ?? "", seoTitle: item.seo_title ?? "", seoDescription: item.seo_description ?? "" };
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

function StoreCategoryPagination({ current, last, search }: { current: number; last: number; search: string }) {
  if (last <= 1) return null;
  const href = (page: number) => `/panel/admin/store-categories?${new URLSearchParams({ ...(search ? { search } : {}), page: String(page) })}` as Route;
  return <nav aria-label="Pagination des catégories boutique" className="role-admin__pagination">{current > 1 ? <Link href={href(current - 1)}><Icon name="arrow-left" size={17}/>Précédent</Link> : <span/>}<strong>{current}/{last}</strong>{current < last ? <Link href={href(current + 1)}>Suivant<Icon name="arrow-right" size={17}/></Link> : <span/>}</nav>;
}
