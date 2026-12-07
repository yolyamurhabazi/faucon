"use client";

import type { Route } from "next";
import Link from "next/link";
import { useEffect, useRef, useState, type FormEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import type { AdminStoreHighlight, StoreHighlightAdministrationPage } from "@/lib/store-highlight-administration-api";
import { placementLabels, type StorePlacement } from "@/lib/store-highlight-placements";

interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string } }
interface Draft { categoryID: string; image: string; displayOrder: number }

export function StoreHighlightAdministrationWorkspace({ initial, initialMode, initialHighlight, search }: { initial: StoreHighlightAdministrationPage; initialMode: "create" | "edit"; initialHighlight: string; search: string }) {
  const placement = initial.placement;
  const basePath = `/panel/admin/store-highlights/${placement}`;
  const apiPath = `/api/v3/admin/store-highlights/${placement}`;
  const labels = placementLabels[placement];
  const first = initial.highlights.find((item) => item.public_id === initialHighlight || String(item.legacy_id) === initialHighlight) ?? initial.highlights[0];
  const requestedID = initialMode === "create" ? "" : initialHighlight || first?.public_id || "";
  const [highlights, setHighlights] = useState(initial.highlights);
  const [selectedID, setSelectedID] = useState(requestedID);
  const [detail, setDetail] = useState<AdminStoreHighlight | null>(first && (requestedID === first.public_id || requestedID === String(first.legacy_id)) ? first : initialHighlight ? null : first ?? null);
  const [creating, setCreating] = useState(initialMode === "create");
  const [draft, setDraft] = useState<Draft>(() => (initialMode === "create" ? emptyDraft() : fromHighlight(first)));
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const keys = useRef<Record<string, string>>({});

  useEffect(() => {
    if (!selectedID || creating || detail?.public_id === selectedID || String(detail?.legacy_id ?? "") === selectedID) return;
    const controller = new AbortController();
    void request<AdminStoreHighlight>(`${apiPath}/${selectedID}`, { signal: controller.signal })
      .then((item) => { setDetail(item); setSelectedID(item.public_id); setDraft(fromHighlight(item)); })
      .catch((caught) => { if ((caught as Error).name !== "AbortError") setError(messageOf(caught, "La mise en avant n’a pas pu être chargée.")); });
    return () => controller.abort();
  }, [selectedID, creating, detail, apiPath]);

  const clear = () => { setError(""); setNotice(""); };
  const choose = (item: AdminStoreHighlight) => { setSelectedID(item.public_id); setDetail(item); setCreating(false); setDraft(fromHighlight(item)); clear(); };
  const beginCreate = () => { setSelectedID(""); setDetail(null); setCreating(true); setDraft(emptyDraft()); clear(); };
  const replaceHighlight = (item: AdminStoreHighlight) => setHighlights((items) => (items.some((value) => value.public_id === item.public_id) ? items.map((value) => (value.public_id === item.public_id ? item : value)) : [...items, item]));

  // Une catégorie déjà mise en avant n'est proposée que si c'est celle en cours d'édition.
  const choices = initial.categories.filter((item) => !item.highlighted || item.public_id === detail?.category_id);

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || (!creating && !detail)) return;
    if (!draft.categoryID || draft.image.trim() === "") {
      setError("Sélectionnez une catégorie et renseignez une image.");
      return;
    }
    const operation = creating ? "create" : `update:${detail?.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      const body = { ...(creating ? {} : { version: detail?.version }), category_id: draft.categoryID, image: draft.image.trim(), display_order: draft.displayOrder };
      const result = await request<{ highlight: AdminStoreHighlight; reused?: boolean }>(creating ? apiPath : `${apiPath}/${detail?.public_id}`, { method: creating ? "POST" : "PATCH", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify(body) });
      delete keys.current[operation];
      replaceHighlight(result.highlight);
      setSelectedID(result.highlight.public_id); setDetail(result.highlight); setDraft(fromHighlight(result.highlight)); setCreating(false);
      setNotice(`La mise en avant a été ${creating ? "créée" : "mise à jour"}, versionnée et journalisée.`);
    } catch (caught) {
      setError(messageOf(caught, "La mise en avant n’a pas été enregistrée."));
    } finally { setBusy(""); }
  };

  const remove = async () => {
    if (!detail || busy || !window.confirm(`Retirer « ${detail.category_title || detail.category_slug} » de cet emplacement ?`)) return;
    const operation = `delete:${detail.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      await request<{ highlight_id: string }>(`${apiPath}/${detail.public_id}`, { method: "DELETE", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify({ version: detail.version }) });
      delete keys.current[operation];
      const remaining = highlights.filter((item) => item.public_id !== detail.public_id);
      const next = remaining[0] ?? null;
      setHighlights(remaining); setSelectedID(next?.public_id ?? ""); setDetail(next); setDraft(fromHighlight(next));
      setNotice("La catégorie a été retirée de cet emplacement.");
    } catch (caught) {
      setError(messageOf(caught, "La mise en avant n’a pas été retirée."));
    } finally { setBusy(""); }
  };

  const otherPlacement: StorePlacement = placement === "featured" ? "top" : "featured";

  return <div className="role-admin store-highlight-admin">
    <header className="role-admin__hero bg-white rounded-24 p-24"><span><Icon name={placement === "featured" ? "magic-star" : "status-up"} size={28}/></span><div><small>{labels.eyebrow}</small><h1>{labels.title}</h1><p>{initial.pagination.total} mise{initial.pagination.total === 1 ? "" : "s"} en avant. {labels.lead}</p></div><button className="btn btn-primary" disabled={!choices.length} onClick={beginCreate} type="button"><Icon name="add" size={19}/><span>Nouvelle mise en avant</span></button></header>

    <nav aria-label="Emplacements boutique" className="role-admin__filters bg-white rounded-16 p-12 mt-12">
      <Link className="btn btn-outline-secondary" href={`/panel/admin/store-highlights/${otherPlacement}` as Route}><Icon name={otherPlacement === "featured" ? "magic-star" : "status-up"} size={18}/><span>Voir {placementLabels[otherPlacement].title.toLowerCase()}</span></Link>
      <form action={basePath} method="get"><label><Icon name="search-normal" size={18}/><span className="sr-only">Rechercher une catégorie mise en avant</span><input defaultValue={search} maxLength={160} name="search" placeholder="Rechercher une catégorie"/></label><button className="btn btn-primary" type="submit"><Icon name="search-status" size={18}/><span>Filtrer</span></button></form>
      {search ? <Link className="btn btn-outline-secondary" href={basePath as Route}><Icon name="refresh-2" size={18}/><span>Réinitialiser</span></Link> : null}
    </nav>

    {error ? <p className="role-admin__alert is-error mt-12" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}
    {notice ? <p className="role-admin__alert is-success mt-12" role="status"><Icon name="tick-circle" size={18}/>{notice}</p> : null}

    <section className="role-admin__workspace mt-16">
      <aside aria-label="Liste des mises en avant" className="role-admin__list bg-white rounded-20">
        {highlights.map((item) => <button className={`role-admin__item${selectedID === item.public_id ? " is-active" : ""}`} key={item.public_id} onClick={() => choose(item)} type="button"><span><Icon name={placement === "featured" ? "magic-star" : "status-up"} size={20}/></span><span><strong>{item.category_title || item.category_slug}</strong><small>Ordre {item.display_order} · {item.image}</small></span><em>V{item.version}</em></button>)}
        {highlights.length === 0 ? <p className="role-admin__permission-empty">Aucune mise en avant ne correspond à cette recherche.</p> : null}
        <HighlightPagination basePath={basePath} current={initial.pagination.current_page} last={initial.pagination.last_page} search={search}/>
      </aside>

      <div className="role-admin__editor bg-white rounded-20">
        <header><span><Icon name={creating ? "add" : placement === "featured" ? "magic-star" : "status-up"} size={25}/></span><div><small>{creating ? "NOUVELLE MISE EN AVANT" : "MISE EN AVANT VERSIONNÉE"}</small><h2>{creating ? "Mettre une catégorie en avant" : detail?.category_title || detail?.category_slug || "Sélectionnez une mise en avant"}</h2><p>Les deux emplacements sont indépendants, et la base refuse deux fois la même catégorie ici.</p></div></header>
        {creating || detail ? <form onSubmit={(event) => void save(event)}><fieldset disabled={Boolean(busy)}>
          <div className="role-admin__fields category-admin__fields">
            <label><span>Catégorie boutique</span><select onChange={(event) => setDraft((current) => ({ ...current, categoryID: event.target.value }))} required value={draft.categoryID}><option value="">Sélectionner une catégorie</option>{choices.map((item) => <option key={item.public_id} value={item.public_id}>{item.parent_id ? "— " : ""}{item.title || item.slug}{item.enabled ? "" : " (inactive)"}</option>)}</select></label>
            <label><span>Image</span><input maxLength={500} onChange={(event) => setDraft((current) => ({ ...current, image: event.target.value }))} placeholder="store/highlights/rayon.webp" required value={draft.image}/></label>
            <label><span>Ordre d’affichage</span><input max={1000000} min={0} onChange={(event) => setDraft((current) => ({ ...current, displayOrder: Number(event.target.value) || 0 }))} type="number" value={draft.displayOrder}/></label>
          </div>
          <footer>
            <span><Icon name="shield-security" size={18}/>{creating ? "Version initiale" : `Version ${detail?.version}`}</span>
            <div>
              {!creating && detail ? <button className="btn btn-outline-danger" disabled={Boolean(busy)} onClick={() => void remove()} type="button"><Icon name="trash" size={18}/><span>Retirer</span></button> : null}
              <button className="btn btn-primary" disabled={Boolean(busy)} type="submit"><Icon name={busy ? "refresh-2" : "tick-circle"} size={18}/><span>{creating ? "Créer" : "Enregistrer"}</span></button>
            </div>
          </footer>
        </fieldset></form> : <div className="role-admin__empty"><Icon name={placement === "featured" ? "magic-star" : "status-up"} size={44}/><strong>Sélectionnez ou créez une mise en avant</strong></div>}
      </div>
    </section>
  </div>;
}

function emptyDraft(): Draft { return { categoryID: "", image: "", displayOrder: 0 }; }

function fromHighlight(item: AdminStoreHighlight | null | undefined): Draft {
  if (!item) return emptyDraft();
  return { categoryID: item.category_id, image: item.image, displayOrder: item.display_order };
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

function HighlightPagination({ basePath, current, last, search }: { basePath: string; current: number; last: number; search: string }) {
  if (last <= 1) return null;
  const href = (page: number) => `${basePath}?${new URLSearchParams({ ...(search ? { search } : {}), page: String(page) })}` as Route;
  return <nav aria-label="Pagination des mises en avant" className="role-admin__pagination">{current > 1 ? <Link href={href(current - 1)}><Icon name="arrow-left" size={17}/>Précédent</Link> : <span/>}<strong>{current}/{last}</strong>{current < last ? <Link href={href(current + 1)}>Suivant<Icon name="arrow-right" size={17}/></Link> : <span/>}</nav>;
}
