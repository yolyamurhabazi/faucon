"use client";

import type { Route } from "next";
import Link from "next/link";
import { useEffect, useRef, useState, type FormEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import type { AdminStoreFilter, StoreFilterAdministrationPage } from "@/lib/store-filter-administration-api";

interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string } }
interface DraftOption { publicID: string; title: string; usageCount: number }
interface Draft { categoryID: string; locale: string; title: string; options: DraftOption[] }

export function StoreFilterAdministrationWorkspace({ initial, initialMode, initialFilter, search, category }: {
  initial: StoreFilterAdministrationPage;
  initialMode: "create" | "edit";
  initialFilter: string;
  search: string;
  category: string;
}) {
  const first = initial.filters.find((item) => item.public_id === initialFilter || String(item.legacy_id) === initialFilter) ?? initial.filters[0];
  const requestedID = initialMode === "create" ? "" : initialFilter || first?.public_id || "";
  const [filters, setFilters] = useState(initial.filters);
  const [selectedID, setSelectedID] = useState(requestedID);
  const [detail, setDetail] = useState<AdminStoreFilter | null>(first && (requestedID === first.public_id || requestedID === String(first.legacy_id)) ? first : initialFilter ? null : first ?? null);
  const [creating, setCreating] = useState(initialMode === "create");
  const [draft, setDraft] = useState<Draft>(() => initialMode === "create" ? emptyDraft(initial.categories[0]?.public_id) : fromFilter(first, initial.categories[0]?.public_id));
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const keys = useRef<Record<string, string>>({});

  useEffect(() => {
    if (!selectedID || creating || detail?.public_id === selectedID || String(detail?.legacy_id ?? "") === selectedID) return;
    const controller = new AbortController();
    void request<AdminStoreFilter>(`/api/v3/admin/store-filters/${selectedID}`, { signal: controller.signal })
      .then((item) => { setDetail(item); setSelectedID(item.public_id); setDraft(fromFilter(item, initial.categories[0]?.public_id)); })
      .catch((caught) => { if ((caught as Error).name !== "AbortError") setError(messageOf(caught, "Le filtre n’a pas pu être chargé.")); });
    return () => controller.abort();
  }, [selectedID, creating, detail, initial.categories]);

  const clear = () => { setError(""); setNotice(""); };
  const choose = (item: AdminStoreFilter) => { setSelectedID(item.public_id); setDetail(item); setCreating(false); setDraft(fromFilter(item, initial.categories[0]?.public_id)); clear(); };
  const beginCreate = () => { setSelectedID(""); setDetail(null); setCreating(true); setDraft(emptyDraft(initial.categories[0]?.public_id)); clear(); };
  const replaceFilter = (item: AdminStoreFilter) => setFilters((items) => items.some((value) => value.public_id === item.public_id) ? items.map((value) => value.public_id === item.public_id ? item : value) : [item, ...items]);
  const changeOption = (index: number, title: string) => setDraft((current) => ({ ...current, options: current.options.map((item, position) => position === index ? { ...item, title } : item) }));
  const addOption = () => setDraft((current) => ({ ...current, options: [...current.options, { publicID: "", title: "", usageCount: 0 }] }));
  const removeOption = (index: number) => setDraft((current) => current.options[index]?.usageCount ? current : ({ ...current, options: current.options.filter((_, position) => position !== index) }));
  const moveOption = (index: number, direction: -1 | 1) => setDraft((current) => {
    const next = index + direction;
    if (next < 0 || next >= current.options.length) return current;
    const options = [...current.options];
    [options[index], options[next]] = [options[next], options[index]];
    return { ...current, options };
  });

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || (!creating && !detail)) return;
    const options = draft.options.filter((item) => item.title.trim());
    if (!draft.categoryID || draft.title.trim().length < 3 || options.some((item) => item.title.trim().length > 255)) { setError("Complétez la catégorie, le titre et les options avant l’enregistrement."); return; }
    const operation = creating ? "create" : `update:${detail?.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      const payload = { ...(!creating ? { version: detail?.version } : {}), category_id: draft.categoryID, locale: draft.locale.trim().toLowerCase(), title: draft.title.trim(), options: options.map((item) => ({ ...(item.publicID ? { public_id: item.publicID } : {}), title: item.title.trim() })) };
      const result = await request<{ filter: AdminStoreFilter; reused?: boolean }>(creating ? "/api/v3/admin/store-filters" : `/api/v3/admin/store-filters/${detail?.public_id}`, { method: creating ? "POST" : "PATCH", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify(payload) });
      delete keys.current[operation];
      replaceFilter(result.filter); setSelectedID(result.filter.public_id); setDetail(result.filter); setDraft(fromFilter(result.filter, initial.categories[0]?.public_id)); setCreating(false);
      setNotice(`Le filtre a été ${creating ? "créé" : "mis à jour"}, versionné et journalisé.`);
    } catch (caught) { setError(messageOf(caught, "Le filtre n’a pas été enregistré.")); }
    finally { setBusy(""); }
  };

  const remove = async () => {
    if (!detail || detail.usage_count > 0 || busy || !window.confirm(`Supprimer définitivement « ${detail.title} » ?`)) return;
    const operation = `delete:${detail.public_id}`; keys.current[operation] ??= crypto.randomUUID(); setBusy(operation); clear();
    try {
      await request<{ filter_id: string }>(`/api/v3/admin/store-filters/${detail.public_id}`, { method: "DELETE", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify({ version: detail.version }) });
      delete keys.current[operation];
      const remaining = filters.filter((item) => item.public_id !== detail.public_id), next = remaining[0] ?? null;
      setFilters(remaining); setSelectedID(next?.public_id ?? ""); setDetail(next); setDraft(fromFilter(next, initial.categories[0]?.public_id)); setNotice("Le filtre a été supprimé.");
    } catch (caught) { setError(messageOf(caught, "Le filtre n’a pas été supprimé.")); }
    finally { setBusy(""); }
  };

  return <div className="role-admin course-filter-admin">
    <header className="role-admin__hero bg-white rounded-24 p-24"><span><Icon name="menu-1" size={28}/></span><div><small>EXPÉRIENCE DE DÉCOUVERTE</small><h1>Filtres boutique</h1><p>{initial.pagination.total} filtre{initial.pagination.total === 1 ? "" : "s"}. Les options ordonnées affinent les cours sans altérer les données importées.</p></div><button className="btn btn-primary" disabled={!initial.categories.length} onClick={beginCreate} type="button"><Icon name="add" size={19}/><span>Nouveau filtre</span></button></header>
    <form action="/panel/admin/store-filters" className="role-admin__filters bg-white rounded-16 p-12 mt-12" method="get"><label><Icon name="search-normal" size={18}/><span className="sr-only">Rechercher un filtre</span><input defaultValue={search} maxLength={160} name="search" placeholder="Rechercher un titre ou une catégorie"/></label><select aria-label="Filtrer par catégorie" defaultValue={category} name="category"><option value="">Toutes les catégories</option>{initial.categories.map((item) => <option key={item.public_id} value={item.public_id}>{item.title}</option>)}</select><button className="btn btn-primary" type="submit"><Icon name="search-status" size={18}/><span>Filtrer</span></button>{search || category ? <Link className="btn btn-outline-secondary" href="/panel/admin/store-filters"><Icon name="refresh-2" size={18}/><span>Réinitialiser</span></Link> : null}</form>
    {error ? <p className="role-admin__alert is-error mt-12" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}{notice ? <p className="role-admin__alert is-success mt-12" role="status"><Icon name="tick-circle" size={18}/>{notice}</p> : null}
    <section className="role-admin__workspace mt-16">
      <aside aria-label="Liste des filtres" className="role-admin__list bg-white rounded-20">{filters.map((item) => <button className={`role-admin__item${selectedID === item.public_id ? " is-active" : ""}`} key={item.public_id} onClick={() => choose(item)} type="button"><span><Icon name="menu-1" size={20}/></span><span><strong>{item.title}</strong><small>{item.category_title} · {item.option_count} option(s) · {item.usage_count} usage(s)</small></span><em>V{item.version}</em></button>)}{filters.length === 0 ? <p className="role-admin__permission-empty">Aucun filtre ne correspond à cette recherche.</p> : null}<FilterPagination category={category} current={initial.pagination.current_page} last={initial.pagination.last_page} search={search}/></aside>
      <div className="role-admin__editor bg-white rounded-20">
        <header><span><Icon name={creating ? "add" : "menu-1"} size={25}/></span><div><small>{creating ? "NOUVEAU FILTRE" : "OPTIONS VERSIONNÉES"}</small><h2>{creating ? "Créer un filtre" : detail?.title ?? "Sélectionnez un filtre"}</h2><p>Les options restent ordonnées et les valeurs déjà utilisées sont protégées par le service Go.</p></div></header>
        {creating || detail ? <form onSubmit={(event) => void save(event)}><fieldset disabled={Boolean(busy)}><div className="role-admin__fields category-admin__fields">
          <label><span>Titre du filtre</span><input maxLength={255} minLength={3} onChange={(event) => setDraft((current) => ({ ...current, title: event.target.value }))} required value={draft.title}/></label>
          <label><span>Catégorie</span><select onChange={(event) => setDraft((current) => ({ ...current, categoryID: event.target.value }))} required value={draft.categoryID}><option value="">Sélectionner une catégorie</option>{initial.categories.map((item) => <option key={item.public_id} value={item.public_id}>{item.title}{item.enabled ? "" : " (inactive)"}</option>)}</select></label>
          <label><span>Langue</span><input maxLength={12} onChange={(event) => setDraft((current) => ({ ...current, locale: event.target.value }))} pattern="[a-zA-Z]{2,3}(?:-[a-zA-Z0-9]{2,8})*" required value={draft.locale}/></label>
        </div><section className="course-filter-admin__options"><header><div><strong>Options proposées</strong><small>Faites glisser l’ordre avec les flèches. Une option choisie par un produit ne peut pas être retirée.</small></div><button className="btn btn-outline-primary" onClick={addOption} type="button"><Icon name="add" size={17}/>Ajouter</button></header><div>{draft.options.map((item, index) => <article key={item.publicID || `new-${index}`}><span><Icon name="menu-1" size={18}/>{index + 1}</span><label><span className="sr-only">Titre de l’option {index + 1}</span><input maxLength={255} onChange={(event) => changeOption(index, event.target.value)} placeholder="Ex. Coton, Lin, Laine…" required value={item.title}/></label><div><button aria-label="Monter l’option" disabled={index === 0} onClick={() => moveOption(index, -1)} type="button"><Icon name="arrow-up" size={17}/></button><button aria-label="Descendre l’option" disabled={index === draft.options.length - 1} onClick={() => moveOption(index, 1)} type="button"><Icon name="arrow-down" size={17}/></button><button aria-label="Supprimer l’option" className="is-danger" disabled={item.usageCount > 0} onClick={() => removeOption(index)} title={item.usageCount ? `${item.usageCount} produit(s) utilisent cette option` : "Supprimer l’option"} type="button"><Icon name="trash" size={17}/></button></div></article>)}</div>{draft.options.length === 0 ? <button className="course-filter-admin__empty" onClick={addOption} type="button"><Icon name="add-square" size={30}/><span>Ajouter la première option</span></button> : null}</section><footer><span><Icon name="shield-security" size={18}/>{creating ? "Version initiale" : `Version ${detail?.version} · ${detail?.option_count ?? 0} option(s) · ${detail?.usage_count ?? 0} usage(s)`}</span><div>{!creating && detail ? <button className="btn btn-outline-danger" disabled={Boolean(busy) || detail.usage_count > 0} onClick={() => void remove()} title={detail.usage_count ? "Retirez d’abord les produits qui utilisent ses options" : "Supprimer ce filtre"} type="button"><Icon name="trash" size={18}/><span>Supprimer</span></button> : null}<button className="btn btn-primary" disabled={Boolean(busy)} type="submit"><Icon name={busy ? "refresh-2" : "tick-circle"} size={18}/><span>{creating ? "Créer" : "Enregistrer"}</span></button></div></footer></fieldset></form> : <div className="role-admin__empty"><Icon name="menu-1" size={44}/><strong>Sélectionnez ou créez un filtre</strong></div>}
      </div>
    </section>
  </div>;
}

function emptyDraft(categoryID = ""): Draft { return { categoryID, locale: "fr", title: "", options: [] }; }
function fromFilter(item: AdminStoreFilter | null | undefined, fallbackCategory = ""): Draft { return item ? { categoryID: item.category_id, locale: item.locale || "fr", title: item.title, options: item.options.map((option) => ({ publicID: option.public_id, title: option.title, usageCount: option.usage_count })) } : emptyDraft(fallbackCategory); }
function mutationHeaders(key: string) { return { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": key }; }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function messageOf(value: unknown, fallback: string) { return value instanceof Error && value.message ? value.message : fallback; }
async function request<T>(url: string, init: RequestInit = {}): Promise<T> { const response = await fetch(url, { ...init, credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json", ...Object.fromEntries(new Headers(init.headers).entries()) } }); const payload = await response.json() as Envelope<T>; if (!response.ok || !payload.success || payload.data === undefined) throw new Error(payload.error?.message ?? "La requête a échoué."); return payload.data; }
function FilterPagination({ current, last, search, category }: { current: number; last: number; search: string; category: string }) { if (last <= 1) return null; const href = (page: number) => `/panel/admin/store-filters?${new URLSearchParams({ ...(search ? { search } : {}), ...(category ? { category } : {}), page: String(page) })}` as Route; return <nav aria-label="Pagination des filtres" className="role-admin__pagination">{current > 1 ? <Link href={href(current - 1)}><Icon name="arrow-left" size={17}/>Précédent</Link> : <span/>}<strong>{current}/{last}</strong>{current < last ? <Link href={href(current + 1)}>Suivant<Icon name="arrow-right" size={17}/></Link> : <span/>}</nav>; }
