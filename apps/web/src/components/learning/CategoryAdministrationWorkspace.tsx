"use client";

import type { Route } from "next";
import Link from "next/link";
import { useCallback, useEffect, useRef, useState, type Dispatch, type FormEvent, type SetStateAction } from "react";

import { Icon } from "@/components/theme/Icon";
import type { AdminLearningCategory, CategoryAdministrationPage } from "@/lib/category-administration-api";

interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string } }
interface Draft {
  parentID: string; slug: string; enabled: boolean; displayOrder: string; locale: string; title: string; subtitle: string;
  icon: string; secondaryIcon: string; coverImage: string; overlayImage: string; seoTitle: string; seoContent: string;
}

export function CategoryAdministrationWorkspace({ initial, initialMode, initialCategory, search, enabled }: {
  initial: CategoryAdministrationPage;
  initialMode: "create" | "edit";
  initialCategory: string;
  search: string;
  enabled: "" | "true" | "false";
}) {
  const first = initial.categories.find((item) => item.public_id === initialCategory || String(item.legacy_id) === initialCategory) ?? initial.categories[0];
  const requestedID = initialMode === "create" ? "" : initialCategory || first?.public_id || "";
  const [categories, setCategories] = useState(initial.categories);
  const [selectedID, setSelectedID] = useState(requestedID);
  const [detail, setDetail] = useState<AdminLearningCategory | null>(first && (requestedID === first.public_id || requestedID === String(first.legacy_id)) ? first : initialCategory ? null : first ?? null);
  const [creating, setCreating] = useState(initialMode === "create");
  const [draft, setDraft] = useState<Draft>(() => initialMode === "create" ? emptyDraft() : fromCategory(first));
  const [parents, setParents] = useState<AdminLearningCategory[]>([]);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const keys = useRef<Record<string, string>>({});

  const loadParents = useCallback(async () => {
    const values = await request<AdminLearningCategory[]>("/api/v3/admin/categories/parent-options");
    setParents(values);
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    void request<AdminLearningCategory[]>("/api/v3/admin/categories/parent-options", { signal: controller.signal }).then(setParents).catch((caught) => {
      if ((caught as Error).name !== "AbortError") setError(messageOf(caught, "Les catégories parentes n’ont pas pu être chargées."));
    });
    return () => controller.abort();
  }, []);

  useEffect(() => {
    if (!selectedID || creating || detail?.public_id === selectedID || String(detail?.legacy_id ?? "") === selectedID) return;
    const controller = new AbortController();
    void request<AdminLearningCategory>(`/api/v3/admin/categories/${selectedID}`, { signal: controller.signal })
      .then((item) => { setDetail(item); setSelectedID(item.public_id); setDraft(fromCategory(item)); })
      .catch((caught) => { if ((caught as Error).name !== "AbortError") setError(messageOf(caught, "La catégorie n’a pas pu être chargée.")); });
    return () => controller.abort();
  }, [selectedID, creating, detail]);

  const clear = () => { setError(""); setNotice(""); };
  const choose = (item: AdminLearningCategory) => { setSelectedID(item.public_id); setDetail(item); setCreating(false); setDraft(fromCategory(item)); clear(); };
  const beginCreate = () => { setSelectedID(""); setDetail(null); setCreating(true); setDraft(emptyDraft()); clear(); };
  const replaceCategory = (item: AdminLearningCategory) => setCategories((items) => items.some((value) => value.public_id === item.public_id) ? items.map((value) => value.public_id === item.public_id ? item : value) : [item, ...items]);

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || (!creating && !detail)) return;
    const operation = creating ? "create" : `update:${detail?.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      const payload = {
        ...(!creating ? { version: detail?.version } : {}), parent_id: draft.parentID, slug: draft.slug.trim(), enabled: draft.enabled,
        display_order: Number(draft.displayOrder || 0), locale: draft.locale.trim().toLowerCase(), title: draft.title.trim(), subtitle: draft.subtitle.trim(),
        icon: draft.icon.trim(), secondary_icon: draft.secondaryIcon.trim(), cover_image: draft.coverImage.trim(), overlay_image: draft.overlayImage.trim(),
        seo_title: draft.seoTitle.trim(), seo_content: draft.seoContent.trim(),
      };
      const result = await request<{ category: AdminLearningCategory; reused?: boolean }>(creating ? "/api/v3/admin/categories" : `/api/v3/admin/categories/${detail?.public_id}`, {
        method: creating ? "POST" : "PATCH", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify(payload),
      });
      delete keys.current[operation];
      replaceCategory(result.category); setSelectedID(result.category.public_id); setDetail(result.category); setDraft(fromCategory(result.category)); setCreating(false);
      await loadParents();
      setNotice(`La catégorie a été ${creating ? "créée" : "mise à jour"}, versionnée et journalisée.`);
    } catch (caught) { setError(messageOf(caught, "La catégorie n’a pas été enregistrée.")); }
    finally { setBusy(""); }
  };

  const remove = async () => {
    if (!detail || detail.child_count + detail.usage_count > 0 || busy || !window.confirm(`Supprimer définitivement « ${detail.title} » ?`)) return;
    const operation = `delete:${detail.public_id}`; keys.current[operation] ??= crypto.randomUUID(); setBusy(operation); clear();
    try {
      await request<{ category_id: string }>(`/api/v3/admin/categories/${detail.public_id}`, { method: "DELETE", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify({ version: detail.version }) });
      delete keys.current[operation];
      const remaining = categories.filter((item) => item.public_id !== detail.public_id), next = remaining[0] ?? null;
      setCategories(remaining); setSelectedID(next?.public_id ?? ""); setDetail(next); setDraft(fromCategory(next)); await loadParents(); setNotice("La catégorie a été supprimée.");
    } catch (caught) { setError(messageOf(caught, "La catégorie n’a pas été supprimée.")); }
    finally { setBusy(""); }
  };

  const dependencyCount = detail ? detail.child_count + detail.usage_count : 0;
  const availableParents = parents.filter((item) => item.public_id !== detail?.public_id);
  return <div className="role-admin category-admin">
    <header className="role-admin__hero bg-white rounded-24 p-24"><span><Icon name="category-2" size={28}/></span><div><small>ARCHITECTURE PÉDAGOGIQUE</small><h1>Catégories et sous-catégories</h1><p>{initial.pagination.total} catégorie{initial.pagination.total === 1 ? "" : "s"}. Les cours existants, la hiérarchie et les traductions importées sont conservés.</p></div><button className="btn btn-primary" onClick={beginCreate} type="button"><Icon name="add" size={19}/><span>Nouvelle catégorie</span></button></header>
    <form action="/panel/admin/categories" className="role-admin__filters bg-white rounded-16 p-12 mt-12" method="get"><label><Icon name="search-normal" size={18}/><span className="sr-only">Rechercher une catégorie</span><input defaultValue={search} maxLength={160} name="search" placeholder="Rechercher un titre ou un slug"/></label><select aria-label="Filtrer par état" defaultValue={enabled} name="enabled"><option value="">Tous les états</option><option value="true">Actives</option><option value="false">Inactives</option></select><button className="btn btn-primary" type="submit"><Icon name="search-status" size={18}/><span>Filtrer</span></button>{search || enabled ? <Link className="btn btn-outline-secondary" href="/panel/admin/categories"><Icon name="refresh-2" size={18}/><span>Réinitialiser</span></Link> : null}</form>
    {error ? <p className="role-admin__alert is-error mt-12" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}{notice ? <p className="role-admin__alert is-success mt-12" role="status"><Icon name="tick-circle" size={18}/>{notice}</p> : null}
    <section className="role-admin__workspace mt-16">
      <aside aria-label="Liste des catégories" className="role-admin__list bg-white rounded-20">{categories.map((item) => <button className={`role-admin__item${selectedID === item.public_id ? " is-active" : ""}`} key={item.public_id} onClick={() => choose(item)} type="button"><span><Icon name={item.parent_id ? "book-1" : "category-2"} size={20}/></span><span><strong>{item.title}</strong><small>{item.parent_title ? `${item.parent_title} › ` : ""}{item.slug} · {item.child_count + item.usage_count} dépendance(s)</small></span><em>{item.enabled ? "ON" : "OFF"}</em></button>)}{categories.length === 0 ? <p className="role-admin__permission-empty">Aucune catégorie ne correspond aux filtres.</p> : null}<CategoryPagination current={initial.pagination.current_page} enabled={enabled} last={initial.pagination.last_page} search={search}/></aside>
      <div className="role-admin__editor bg-white rounded-20">
        <header><span><Icon name={creating ? "add" : detail?.parent_id ? "book-1" : "category-2"} size={25}/></span><div><small>{creating ? "NOUVELLE CATÉGORIE" : "STRUCTURE VERSIONNÉE"}</small><h2>{creating ? "Créer une catégorie" : detail?.title ?? "Sélectionnez une catégorie"}</h2><p>Deux niveaux maximum. Le service Go protège les contenus liés et journalise chaque changement.</p></div></header>
        {creating || detail ? <form onSubmit={(event) => void save(event)}><fieldset disabled={Boolean(busy)}><div className="role-admin__fields category-admin__fields">
          <label><span>Titre</span><input maxLength={255} minLength={3} onChange={(event) => updateDraft(setDraft, "title", event.target.value)} required value={draft.title}/></label>
          <label><span>Slug <small>facultatif</small></span><input maxLength={255} onChange={(event) => updateDraft(setDraft, "slug", event.target.value)} placeholder="généré depuis le titre" value={draft.slug}/></label>
          <label><span>Catégorie parente</span><select disabled={Boolean(detail?.child_count)} onChange={(event) => updateDraft(setDraft, "parentID", event.target.value)} value={draft.parentID}><option value="">Catégorie racine</option>{availableParents.map((item) => <option key={item.public_id} value={item.public_id}>{item.title}</option>)}</select></label>
          <label><span>Langue</span><input maxLength={12} onChange={(event) => updateDraft(setDraft, "locale", event.target.value)} pattern="[a-zA-Z]{2,3}(?:-[a-zA-Z0-9]{2,8})*" required value={draft.locale}/></label>
          <label><span>Ordre d’affichage</span><input max="1000000" min="0" onChange={(event) => updateDraft(setDraft, "displayOrder", event.target.value)} type="number" value={draft.displayOrder}/></label>
          <label className="category-admin__switch"><input checked={draft.enabled} onChange={(event) => setDraft((value) => ({ ...value, enabled: event.target.checked }))} type="checkbox"/><span>Catégorie active</span></label>
          <label className="is-wide"><span>Sous-titre</span><textarea maxLength={1000} onChange={(event) => updateDraft(setDraft, "subtitle", event.target.value)} rows={2} value={draft.subtitle}/></label>
          <label><span>Icône principale</span><input maxLength={500} onChange={(event) => updateDraft(setDraft, "icon", event.target.value)} placeholder="category-2 ou chemin sécurisé" value={draft.icon}/></label>
          <label><span>Icône secondaire</span><input maxLength={500} onChange={(event) => updateDraft(setDraft, "secondaryIcon", event.target.value)} value={draft.secondaryIcon}/></label>
          <label><span>Image de couverture</span><input maxLength={500} onChange={(event) => updateDraft(setDraft, "coverImage", event.target.value)} value={draft.coverImage}/></label>
          <label><span>Image superposée</span><input maxLength={500} onChange={(event) => updateDraft(setDraft, "overlayImage", event.target.value)} value={draft.overlayImage}/></label>
          <label className="is-wide"><span>Titre SEO</span><input maxLength={255} onChange={(event) => updateDraft(setDraft, "seoTitle", event.target.value)} value={draft.seoTitle}/></label>
          <label className="is-wide"><span>Description SEO</span><textarea maxLength={50000} onChange={(event) => updateDraft(setDraft, "seoContent", event.target.value)} rows={4} value={draft.seoContent}/></label>
        </div><footer><span><Icon name="shield-security" size={18}/>{creating ? "Version initiale" : `Version ${detail?.version} · ${detail?.child_count ?? 0} enfant(s) · ${detail?.usage_count ?? 0} contenu(s)`}</span><div>{!creating && detail ? <button className="btn btn-outline-danger" disabled={Boolean(busy) || dependencyCount > 0} onClick={() => void remove()} title={dependencyCount > 0 ? "Retirez d’abord les sous-catégories et contenus associés" : "Supprimer cette catégorie"} type="button"><Icon name="trash" size={18}/><span>Supprimer</span></button> : null}<button className="btn btn-primary" disabled={Boolean(busy)} type="submit"><Icon name={busy ? "refresh-2" : "tick-circle"} size={18}/><span>{creating ? "Créer" : "Enregistrer"}</span></button></div></footer></fieldset></form> : <div className="role-admin__empty"><Icon name="category-2" size={44}/><strong>Sélectionnez ou créez une catégorie</strong></div>}
      </div>
    </section>
  </div>;
}

function emptyDraft(): Draft { return { parentID: "", slug: "", enabled: true, displayOrder: "0", locale: "fr", title: "", subtitle: "", icon: "", secondaryIcon: "", coverImage: "", overlayImage: "", seoTitle: "", seoContent: "" }; }
function fromCategory(item: AdminLearningCategory | null | undefined): Draft { return item ? { parentID: item.parent_id ?? "", slug: item.slug, enabled: item.enabled, displayOrder: String(item.display_order), locale: item.locale || "fr", title: item.title, subtitle: item.subtitle ?? "", icon: item.icon ?? "", secondaryIcon: item.secondary_icon ?? "", coverImage: item.cover_image ?? "", overlayImage: item.overlay_image ?? "", seoTitle: item.seo_title ?? "", seoContent: item.seo_content ?? "" } : emptyDraft(); }
function updateDraft(setDraft: Dispatch<SetStateAction<Draft>>, key: keyof Draft, value: string) { setDraft((current) => ({ ...current, [key]: value })); }
function mutationHeaders(key: string) { return { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": key }; }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function messageOf(value: unknown, fallback: string) { return value instanceof Error && value.message ? value.message : fallback; }
async function request<T>(url: string, init: RequestInit = {}): Promise<T> { const response = await fetch(url, { ...init, credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json", ...Object.fromEntries(new Headers(init.headers).entries()) } }); const payload = await response.json() as Envelope<T>; if (!response.ok || !payload.success || payload.data === undefined) throw new Error(payload.error?.message ?? "La requête a échoué."); return payload.data; }
function CategoryPagination({ current, enabled, last, search }: { current: number; enabled: string; last: number; search: string }) { if (last <= 1) return null; const href = (page: number) => `/panel/admin/categories?${new URLSearchParams({ ...(search ? { search } : {}), ...(enabled ? { enabled } : {}), page: String(page) })}` as Route; return <nav aria-label="Pagination des catégories" className="role-admin__pagination">{current > 1 ? <Link href={href(current - 1)}><Icon name="arrow-left" size={17}/>Précédent</Link> : <span/>}<strong>{current}/{last}</strong>{current < last ? <Link href={href(current + 1)}>Suivant<Icon name="arrow-right" size={17}/></Link> : <span/>}</nav>; }
