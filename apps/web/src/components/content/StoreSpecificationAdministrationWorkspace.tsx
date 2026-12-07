"use client";

import type { Route } from "next";
import Link from "next/link";
import { useEffect, useRef, useState, type FormEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import type { AdminStoreSpecification, SpecificationInputType, StoreSpecificationAdministrationPage } from "@/lib/store-specification-administration-api";

interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string } }
interface ValueDraft { publicID: string; title: string; usageCount: number }
interface Draft {
  inputType: SpecificationInputType;
  title: string;
  categories: string[];
  values: ValueDraft[];
}

export function StoreSpecificationAdministrationWorkspace({ initial, initialMode, initialSpecification, search, category, inputType }: { initial: StoreSpecificationAdministrationPage; initialMode: "create" | "edit"; initialSpecification: string; search: string; category: string; inputType: string }) {
  const first = initial.specifications.find((item) => item.public_id === initialSpecification || String(item.legacy_id) === initialSpecification) ?? initial.specifications[0];
  const requestedID = initialMode === "create" ? "" : initialSpecification || first?.public_id || "";
  const [specifications, setSpecifications] = useState(initial.specifications);
  const [selectedID, setSelectedID] = useState(requestedID);
  const [detail, setDetail] = useState<AdminStoreSpecification | null>(first && (requestedID === first.public_id || requestedID === String(first.legacy_id)) ? first : initialSpecification ? null : first ?? null);
  const [creating, setCreating] = useState(initialMode === "create");
  const [draft, setDraft] = useState<Draft>(() => (initialMode === "create" ? emptyDraft() : fromSpecification(first)));
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const keys = useRef<Record<string, string>>({});

  useEffect(() => {
    if (!selectedID || creating || detail?.public_id === selectedID || String(detail?.legacy_id ?? "") === selectedID) return;
    const controller = new AbortController();
    void request<AdminStoreSpecification>(`/api/v3/admin/store-specifications/${selectedID}`, { signal: controller.signal })
      .then((item) => { setDetail(item); setSelectedID(item.public_id); setDraft(fromSpecification(item)); })
      .catch((caught) => { if ((caught as Error).name !== "AbortError") setError(messageOf(caught, "La spécification n’a pas pu être chargée.")); });
    return () => controller.abort();
  }, [selectedID, creating, detail]);

  const clear = () => { setError(""); setNotice(""); };
  const choose = (item: AdminStoreSpecification) => { setSelectedID(item.public_id); setDetail(item); setCreating(false); setDraft(fromSpecification(item)); clear(); };
  const beginCreate = () => { setSelectedID(""); setDetail(null); setCreating(true); setDraft(emptyDraft()); clear(); };
  const replaceSpecification = (item: AdminStoreSpecification) => setSpecifications((items) => (items.some((value) => value.public_id === item.public_id) ? items.map((value) => (value.public_id === item.public_id ? item : value)) : [item, ...items]));

  const toggleCategory = (id: string) => setDraft((current) => ({ ...current, categories: current.categories.includes(id) ? current.categories.filter((value) => value !== id) : [...current.categories, id] }));
  const addValue = () => setDraft((current) => ({ ...current, values: [...current.values, { publicID: "", title: "", usageCount: 0 }] }));
  const changeValue = (index: number, title: string) => setDraft((current) => ({ ...current, values: current.values.map((value, position) => (position === index ? { ...value, title } : value)) }));
  const removeValue = (index: number) => setDraft((current) => ({ ...current, values: current.values.filter((_, position) => position !== index) }));
  const moveValue = (index: number, direction: -1 | 1) => setDraft((current) => {
    const target = index + direction;
    if (target < 0 || target >= current.values.length) return current;
    const values = [...current.values];
    [values[index], values[target]] = [values[target], values[index]];
    return { ...current, values };
  });

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || (!creating && !detail)) return;
    if (draft.title.trim().length < 2) { setError("Un titre de deux caractères au moins est exigé."); return; }
    if (draft.categories.length === 0) { setError("Sélectionnez au moins une catégorie boutique."); return; }
    const values = draft.values.filter((value) => value.title.trim() !== "");
    if (draft.inputType === "multi_value" && values.length === 0) { setError("Une spécification à valeurs multiples exige au moins une valeur."); return; }
    const operation = creating ? "create" : `update:${detail?.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      const body = {
        ...(creating ? {} : { version: detail?.version }),
        input_type: draft.inputType,
        locale: "fr",
        title: draft.title.trim(),
        categories: draft.categories,
        multi_values: draft.inputType === "multi_value" ? values.map((value) => ({ ...(value.publicID ? { public_id: value.publicID } : {}), title: value.title.trim() })) : [],
      };
      const result = await request<{ specification: AdminStoreSpecification; reused?: boolean }>(creating ? "/api/v3/admin/store-specifications" : `/api/v3/admin/store-specifications/${detail?.public_id}`, { method: creating ? "POST" : "PATCH", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify(body) });
      delete keys.current[operation];
      replaceSpecification(result.specification);
      setSelectedID(result.specification.public_id); setDetail(result.specification); setDraft(fromSpecification(result.specification)); setCreating(false);
      setNotice(`La spécification a été ${creating ? "créée" : "mise à jour"}, versionnée et journalisée.`);
    } catch (caught) {
      setError(messageOf(caught, "La spécification n’a pas été enregistrée."));
    } finally { setBusy(""); }
  };

  const remove = async () => {
    if (!detail || busy || !window.confirm(`Supprimer « ${detail.title} » ?`)) return;
    const operation = `delete:${detail.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      await request<{ specification_id: string }>(`/api/v3/admin/store-specifications/${detail.public_id}`, { method: "DELETE", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify({ version: detail.version }) });
      delete keys.current[operation];
      const remaining = specifications.filter((item) => item.public_id !== detail.public_id);
      const next = remaining[0] ?? null;
      setSpecifications(remaining); setSelectedID(next?.public_id ?? ""); setDetail(next); setDraft(fromSpecification(next));
      setNotice("La spécification a été supprimée.");
    } catch (caught) {
      setError(messageOf(caught, "La spécification n’a pas été supprimée."));
    } finally { setBusy(""); }
  };

  return <div className="role-admin course-filter-admin store-specification-admin">
    <header className="role-admin__hero bg-white rounded-24 p-24"><span><Icon name="task-square" size={28}/></span><div><small>FICHES TECHNIQUES BOUTIQUE</small><h1>Spécifications boutique</h1><p>{initial.pagination.total} spécification{initial.pagination.total === 1 ? "" : "s"}. Une valeur renseignée par un produit ne peut plus être retirée.</p></div><button className="btn btn-primary" disabled={!initial.categories.length} onClick={beginCreate} type="button"><Icon name="add" size={19}/><span>Nouvelle spécification</span></button></header>

    <form action="/panel/admin/store-specifications" className="role-admin__filters bg-white rounded-16 p-12 mt-12" method="get">
      <label><Icon name="search-normal" size={18}/><span className="sr-only">Rechercher une spécification</span><input defaultValue={search} maxLength={160} name="search" placeholder="Rechercher une spécification"/></label>
      <label><span className="sr-only">Catégorie</span><select defaultValue={category} name="category"><option value="">Toutes les catégories</option>{initial.categories.map((item) => <option key={item.public_id} value={item.public_id}>{item.parent_id ? "— " : ""}{item.title || item.slug}</option>)}</select></label>
      <label><span className="sr-only">Type d’entrée</span><select defaultValue={inputType} name="input_type"><option value="">Tous les types</option><option value="textarea">Texte libre</option><option value="multi_value">Valeurs multiples</option></select></label>
      <button className="btn btn-primary" type="submit"><Icon name="search-status" size={18}/><span>Filtrer</span></button>
      {search || category || inputType ? <Link className="btn btn-outline-secondary" href="/panel/admin/store-specifications"><Icon name="refresh-2" size={18}/><span>Réinitialiser</span></Link> : null}
    </form>

    {error ? <p className="role-admin__alert is-error mt-12" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}
    {notice ? <p className="role-admin__alert is-success mt-12" role="status"><Icon name="tick-circle" size={18}/>{notice}</p> : null}

    <section className="role-admin__workspace mt-16">
      <aside aria-label="Liste des spécifications" className="role-admin__list bg-white rounded-20">
        {specifications.map((item) => <button className={`role-admin__item${selectedID === item.public_id ? " is-active" : ""}`} key={item.public_id} onClick={() => choose(item)} type="button"><span><Icon name={item.input_type === "multi_value" ? "menu-1" : "document"} size={20}/></span><span><strong>{item.title}</strong><small>{item.input_type === "multi_value" ? `${item.multi_value_count} valeur(s)` : "Texte libre"} · {item.category_count} catégorie(s) · {item.usage_count} produit(s)</small></span><em>V{item.version}</em></button>)}
        {specifications.length === 0 ? <p className="role-admin__permission-empty">Aucune spécification ne correspond à cette recherche.</p> : null}
        <SpecificationPagination category={category} current={initial.pagination.current_page} inputType={inputType} last={initial.pagination.last_page} search={search}/>
      </aside>

      <div className="role-admin__editor bg-white rounded-20">
        <header><span><Icon name={creating ? "add" : "task-square"} size={25}/></span><div><small>{creating ? "NOUVELLE SPÉCIFICATION" : "SPÉCIFICATION VERSIONNÉE"}</small><h2>{creating ? "Créer une spécification" : detail?.title ?? "Sélectionnez une spécification"}</h2><p>Le type d’entrée et les valeurs sont validés côté serveur, et ne peuvent plus changer si un produit les a renseignés.</p></div></header>
        {creating || detail ? <form onSubmit={(event) => void save(event)}><fieldset disabled={Boolean(busy)}>
          <div className="role-admin__fields category-admin__fields">
            <label><span>Titre</span><input maxLength={255} minLength={2} onChange={(event) => setDraft((current) => ({ ...current, title: event.target.value }))} required value={draft.title}/></label>
            <label><span>Type d’entrée</span><select onChange={(event) => setDraft((current) => ({ ...current, inputType: event.target.value as SpecificationInputType }))} value={draft.inputType}><option value="textarea">Texte libre par produit</option><option value="multi_value">Valeurs multiples déclarées</option></select></label>
          </div>

          <section className="course-filter-admin__options">
            <header><div><strong>Catégories boutique</strong><small>Une spécification s’applique à au moins une catégorie.</small></div></header>
            <div className="store-specification-admin__categories">{initial.categories.map((item) => <label key={item.public_id}><input checked={draft.categories.includes(item.public_id)} onChange={() => toggleCategory(item.public_id)} type="checkbox"/><span>{item.parent_id ? "— " : ""}{item.title || item.slug}{item.enabled ? "" : " (inactive)"}</span></label>)}</div>
          </section>

          {draft.inputType === "multi_value" ? <section className="course-filter-admin__options">
            <header><div><strong>Valeurs déclarées</strong><small>Faites glisser l’ordre avec les flèches. Une valeur renseignée par un produit ne peut pas être retirée.</small></div><button className="btn btn-outline-primary" onClick={addValue} type="button"><Icon name="add" size={17}/>Ajouter</button></header>
            <div>{draft.values.map((item, index) => <article key={item.publicID || `new-${index}`}><span><Icon name="menu-1" size={18}/>{index + 1}</span><label><span className="sr-only">Titre de la valeur {index + 1}</span><input maxLength={255} onChange={(event) => changeValue(index, event.target.value)} placeholder="Ex. S, M, L…" required value={item.title}/></label><div><button aria-label="Monter la valeur" disabled={index === 0} onClick={() => moveValue(index, -1)} type="button"><Icon name="arrow-up" size={17}/></button><button aria-label="Descendre la valeur" disabled={index === draft.values.length - 1} onClick={() => moveValue(index, 1)} type="button"><Icon name="arrow-down" size={17}/></button><button aria-label="Supprimer la valeur" className="is-danger" disabled={item.usageCount > 0} onClick={() => removeValue(index)} title={item.usageCount ? `${item.usageCount} produit(s) utilisent cette valeur` : "Supprimer la valeur"} type="button"><Icon name="trash" size={17}/></button></div></article>)}</div>
            {draft.values.length === 0 ? <button className="course-filter-admin__empty" onClick={addValue} type="button"><Icon name="add-square" size={30}/><span>Ajouter la première valeur</span></button> : null}
          </section> : null}

          <footer>
            <span><Icon name="shield-security" size={18}/>{creating ? "Version initiale" : `Version ${detail?.version} · ${detail?.usage_count ?? 0} produit(s)`}</span>
            <div>
              {!creating && detail ? <button className="btn btn-outline-danger" disabled={Boolean(busy) || detail.usage_count > 0} onClick={() => void remove()} title={detail.usage_count ? "Des produits renseignent encore cette spécification" : "Supprimer cette spécification"} type="button"><Icon name="trash" size={18}/><span>Supprimer</span></button> : null}
              <button className="btn btn-primary" disabled={Boolean(busy)} type="submit"><Icon name={busy ? "refresh-2" : "tick-circle"} size={18}/><span>{creating ? "Créer" : "Enregistrer"}</span></button>
            </div>
          </footer>
        </fieldset></form> : <div className="role-admin__empty"><Icon name="task-square" size={44}/><strong>Sélectionnez ou créez une spécification</strong></div>}
      </div>
    </section>
  </div>;
}

function emptyDraft(): Draft {
  return { inputType: "textarea", title: "", categories: [], values: [] };
}

function fromSpecification(item: AdminStoreSpecification | null | undefined): Draft {
  if (!item) return emptyDraft();
  return {
    inputType: item.input_type,
    title: item.title,
    categories: item.categories.map((category) => category.public_id),
    values: item.multi_values.map((value) => ({ publicID: value.public_id, title: value.title, usageCount: value.usage_count })),
  };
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

function SpecificationPagination({ category, current, inputType, last, search }: { category: string; current: number; inputType: string; last: number; search: string }) {
  if (last <= 1) return null;
  const href = (page: number) => `/panel/admin/store-specifications?${new URLSearchParams({ ...(search ? { search } : {}), ...(category ? { category } : {}), ...(inputType ? { input_type: inputType } : {}), page: String(page) })}` as Route;
  return <nav aria-label="Pagination des spécifications" className="role-admin__pagination">{current > 1 ? <Link href={href(current - 1)}><Icon name="arrow-left" size={17}/>Précédent</Link> : <span/>}<strong>{current}/{last}</strong>{current < last ? <Link href={href(current + 1)}>Suivant<Icon name="arrow-right" size={17}/></Link> : <span/>}</nav>;
}
