"use client";

import type { Route } from "next";
import Link from "next/link";
import { useRef, useState, type FormEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import type {
  AdminJobCategory,
  JobCategoryAdministrationPage,
  JobCategorySummary,
} from "@/lib/job-category-administration-api";

interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string } }

interface ChildDraft {
  publicID: string;
  title: string;
  subtitle: string;
  iconPath: string;
  bottomSEOTitle: string;
  bottomSEODescription: string;
  active: boolean;
}

interface Draft {
  publicID: string;
  version: number;
  title: string;
  subtitle: string;
  iconPath: string;
  bottomSEOTitle: string;
  bottomSEODescription: string;
  active: boolean;
  children: ChildDraft[];
}

const emptyChild = (): ChildDraft => ({ publicID: "", title: "", subtitle: "", iconPath: "", bottomSEOTitle: "", bottomSEODescription: "", active: true });

// L’écran édite une branche entière : la catégorie et ses sous-catégories
// partent dans le même envoi, comme la source le faisait, et une
// sous-catégorie retirée du formulaire est retirée de la branche.
export function JobCategoryAdministrationWorkspace({ initial }: { initial: JobCategoryAdministrationPage }) {
  const [categories, setCategories] = useState(initial.categories);
  const [summary, setSummary] = useState(initial.summary);
  // Un ancien lien `/admin/jobs/categories/{id}/edit` arrive ici redirigé en
  // 308 : la fiche est déjà chargée, l'éditeur s'ouvre dessus.
  const [draft, setDraft] = useState<Draft | null>(() => (initial.detail ? fromCategory(initial.detail) : initial.mode === "create" ? newDraft() : null));
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const keys = useRef<Record<string, string>>({});

  const clear = () => { setError(""); setNotice(""); };

  const edit = async (category: AdminJobCategory) => {
    if (busy) return;
    setBusy(`load:${category.public_id}`); clear();
    try {
      const detail = await request<AdminJobCategory>(`/api/v3/admin/job-categories/${category.public_id}?locale=fr`);
      setDraft(fromCategory(detail));
    } catch (caught) {
      setError(messageOf(caught, "La catégorie n’a pas pu être ouverte."));
    } finally { setBusy(""); }
  };

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || !draft) return;
    const body = toBody(draft);
    if (!body) {
      setError("Chaque niveau exige un titre de 3 à 255 caractères, un sous-titre de 3 caractères au moins et une icône.");
      return;
    }
    const creating = draft.publicID === "";
    const operation = creating ? "create" : `update:${draft.publicID}:${draft.version}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      const receipt = await request<{ category: AdminJobCategory; reused?: boolean }>(
        creating ? "/api/v3/admin/job-categories" : `/api/v3/admin/job-categories/${draft.publicID}`,
        { method: creating ? "POST" : "PATCH", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify(body) },
      );
      delete keys.current[operation];
      setDraft(fromCategory(receipt.category));
      setNotice(creating ? "La catégorie est créée." : "La catégorie est enregistrée.");
      await refresh();
    } catch (caught) {
      setError(messageOf(caught, "La catégorie n’a pas été enregistrée."));
    } finally { setBusy(""); }
  };

  // La source supprimait sans rien demander : les offres rattachées perdaient
  // leur catégorie. Ici, une catégorie utilisée est refusée par la cible.
  const remove = async (category: AdminJobCategory) => {
    if (busy) return;
    const operation = `delete:${category.public_id}:${category.version}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      await request<{ category_id: string }>(`/api/v3/admin/job-categories/${category.public_id}`, {
        method: "DELETE", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify({ version: category.version }),
      });
      delete keys.current[operation];
      if (draft?.publicID === category.public_id) setDraft(null);
      setNotice("La catégorie est supprimée.");
      await refresh();
    } catch (caught) {
      setError(messageOf(caught, "La catégorie n’a pas été supprimée."));
    } finally { setBusy(""); }
  };

  const refresh = async () => {
    const query = new URLSearchParams({ search: initial.search, page: String(initial.pagination.current_page), per_page: "10", locale: "fr" });
    try {
      const response = await fetch(`/api/v3/admin/job-categories?${query}`, { credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json" } });
      const payload = await response.json() as Envelope<AdminJobCategory[]> & { meta?: { summary?: JobCategorySummary } };
      if (response.ok && payload.success && payload.data) {
        setCategories(payload.data);
        if (payload.meta?.summary) setSummary(payload.meta.summary);
      }
    } catch { /* la liste affichée reste celle du rendu serveur */ }
  };

  const setChild = (index: number, patch: Partial<ChildDraft>) => {
    if (!draft) return;
    setDraft({ ...draft, children: draft.children.map((child, position) => (position === index ? { ...child, ...patch } : child)) });
  };
  const moveChild = (index: number, direction: -1 | 1) => {
    if (!draft) return;
    const next = index + direction;
    if (next < 0 || next >= draft.children.length) return;
    const children = [...draft.children];
    [children[index], children[next]] = [children[next], children[index]];
    setDraft({ ...draft, children });
  };

  return <div className="role-admin job-categories-admin">
    <header className="role-admin__hero bg-white rounded-24 p-24">
      <span><Icon name="hierarchy" size={28}/></span>
      <div>
        <small>CATÉGORIES D’OFFRES</small>
        <h1>Catégories d’offres d’emploi</h1>
        <p>{summary.roots} catégories et {summary.sub_categories} sous-catégories · {summary.active} actives, {summary.inactive} inactives · {summary.unused} sans aucune offre.</p>
      </div>
      <button className="btn btn-primary" disabled={Boolean(busy)} onClick={() => { clear(); setDraft(newDraft()); }} type="button">
        <Icon name="add-circle" size={18}/><span>Nouvelle catégorie</span>
      </button>
    </header>

    {error ? <p className="role-admin__alert is-error mt-12" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}
    {notice ? <p className="role-admin__alert is-success mt-12" role="status"><Icon name="tick-circle" size={18}/>{notice}</p> : null}

    <form action="/panel/admin/job-categories" className="role-admin__filters bg-white rounded-16 p-12 mt-12" method="get">
      <label>
        <span>Rechercher</span>
        <input defaultValue={initial.search} maxLength={160} name="search" placeholder="Titre de la catégorie" type="search"/>
      </label>
      <div className="role-admin__filters-actions">
        <button className="btn btn-primary" type="submit"><Icon name="search-normal" size={18}/><span>Filtrer</span></button>
        {initial.search ? <Link className="btn btn-outline-secondary" href={"/panel/admin/job-categories" as Route}><Icon name="refresh-2" size={18}/><span>Réinitialiser</span></Link> : null}
      </div>
    </form>

    <section aria-label="Catégories d’offres" className="job-categories-admin__list bg-white rounded-20 p-20 mt-16">
      {categories.length === 0 ? <p className="role-admin__permission-empty">Aucune catégorie ne correspond.</p> : null}
      {categories.map((category) => <article className={category.active ? "" : "is-inactive"} key={category.public_id}>
        <span className="job-categories-admin__order">{category.display_order}</span>
        <div className="job-categories-admin__identity">
          <strong>{category.title || "Sans titre"}</strong>
          <small>{category.subtitle || "Aucun sous-titre"}</small>
          <small className="job-categories-admin__counts">
            {category.sub_category_count} sous-catégories · {category.job_count} offres directes · {category.job_count_with_sub_categories} offres au total
            {category.active ? null : <> · <em>inactive</em></>}
          </small>
        </div>
        <div className="job-categories-admin__actions">
          <button className="btn btn-outline-secondary" disabled={Boolean(busy)} onClick={() => void edit(category)} type="button"><Icon name="edit-2" size={16}/><span>Modifier</span></button>
          <button className="btn btn-outline-danger" disabled={Boolean(busy)} onClick={() => void remove(category)} type="button"><Icon name="trash" size={16}/><span>Supprimer</span></button>
        </div>
      </article>)}
      <JobCategoryPagination current={initial.pagination.current_page} last={initial.pagination.last_page} search={initial.search}/>
    </section>

    {draft ? <form className="job-categories-admin__editor bg-white rounded-20 p-20 mt-16" onSubmit={save}>
      <header>
        <div>
          <strong>{draft.publicID ? "Modifier la catégorie" : "Nouvelle catégorie"}</strong>
          <small>{draft.publicID ? `Version ${draft.version} · l’enregistrement refuse une version dépassée` : "La position d’affichage est attribuée par la base, sans collision"}</small>
        </div>
        <button className="btn btn-outline-secondary" disabled={Boolean(busy)} onClick={() => { clear(); setDraft(null); }} type="button"><Icon name="close-circle" size={16}/><span>Fermer</span></button>
      </header>

      <div className="job-categories-admin__fields">
        <label><span>Titre</span><input maxLength={255} minLength={3} onChange={(event) => setDraft({ ...draft, title: event.target.value })} required type="text" value={draft.title}/></label>
        <label><span>Sous-titre</span><input maxLength={255} minLength={3} onChange={(event) => setDraft({ ...draft, subtitle: event.target.value })} required type="text" value={draft.subtitle}/></label>
        <label><span>Icône</span><input maxLength={255} onChange={(event) => setDraft({ ...draft, iconPath: event.target.value })} placeholder="/storage/job-categories/technologie.svg" required type="text" value={draft.iconPath}/></label>
        <label className="job-categories-admin__switch"><input checked={draft.active} onChange={(event) => setDraft({ ...draft, active: event.target.checked })} type="checkbox"/><span>Catégorie active</span></label>
        <label className="is-wide"><span>Titre SEO de bas de page</span><input maxLength={255} onChange={(event) => setDraft({ ...draft, bottomSEOTitle: event.target.value })} type="text" value={draft.bottomSEOTitle}/></label>
        <label className="is-wide"><span>Description SEO de bas de page</span><textarea maxLength={5000} onChange={(event) => setDraft({ ...draft, bottomSEODescription: event.target.value })} rows={3} value={draft.bottomSEODescription}/></label>
      </div>

      <section aria-label="Sous-catégories" className="job-categories-admin__children">
        <header>
          <strong>Sous-catégories</strong>
          <small>{draft.children.length} sur 100 au maximum · l’ordre de la liste fait l’ordre d’affichage</small>
          <button className="btn btn-outline-secondary" disabled={Boolean(busy) || draft.children.length >= 100} onClick={() => setDraft({ ...draft, children: [...draft.children, emptyChild()] })} type="button"><Icon name="add-circle" size={16}/><span>Ajouter</span></button>
        </header>
        {draft.children.length === 0 ? <p className="role-admin__permission-empty">Aucune sous-catégorie.</p> : null}
        {draft.children.map((child, index) => <fieldset key={child.publicID || `nouvelle-${index}`}>
          <legend>{index + 1}. {child.title || "Nouvelle sous-catégorie"}</legend>
          <label><span>Titre</span><input maxLength={255} minLength={3} onChange={(event) => setChild(index, { title: event.target.value })} required type="text" value={child.title}/></label>
          <label><span>Sous-titre</span><input maxLength={255} minLength={3} onChange={(event) => setChild(index, { subtitle: event.target.value })} required type="text" value={child.subtitle}/></label>
          <label><span>Icône</span><input maxLength={255} onChange={(event) => setChild(index, { iconPath: event.target.value })} required type="text" value={child.iconPath}/></label>
          <label className="job-categories-admin__switch"><input checked={child.active} onChange={(event) => setChild(index, { active: event.target.checked })} type="checkbox"/><span>Active</span></label>
          <div className="job-categories-admin__child-actions">
            <button aria-label="Monter" className="btn btn-outline-secondary" disabled={Boolean(busy) || index === 0} onClick={() => moveChild(index, -1)} type="button"><Icon name="arrow-up" size={15}/></button>
            <button aria-label="Descendre" className="btn btn-outline-secondary" disabled={Boolean(busy) || index === draft.children.length - 1} onClick={() => moveChild(index, 1)} type="button"><Icon name="arrow-down" size={15}/></button>
            <button className="btn btn-outline-danger" disabled={Boolean(busy)} onClick={() => setDraft({ ...draft, children: draft.children.filter((_, position) => position !== index) })} type="button"><Icon name="trash" size={15}/><span>Retirer</span></button>
          </div>
        </fieldset>)}
      </section>

      <footer>
        <small><Icon name="shield-tick" size={16}/>Une catégorie qui porte des offres, directement ou par ses sous-catégories, ne peut pas être supprimée.</small>
        <button className="btn btn-primary" disabled={Boolean(busy)} type="submit"><Icon name="tick-circle" size={17}/><span>{busy ? "Enregistrement…" : draft.publicID ? "Enregistrer" : "Créer la catégorie"}</span></button>
      </footer>
    </form> : null}
  </div>;
}

function JobCategoryPagination({ current, last, search }: { current: number; last: number; search: string }) {
  if (last <= 1) return null;
  const href = (page: number) => {
    const query = new URLSearchParams({ page: String(page) });
    if (search) query.set("search", search);
    return `/panel/admin/job-categories?${query}` as Route;
  };
  return <nav aria-label="Pagination des catégories" className="role-admin__pagination">
    {current > 1 ? <Link href={href(current - 1)}><Icon name="arrow-left" size={17}/>Précédent</Link> : <span/>}
    <strong>{current}/{last}</strong>
    {current < last ? <Link href={href(current + 1)}>Suivant<Icon name="arrow-right" size={17}/></Link> : <span/>}
  </nav>;
}

function newDraft(): Draft {
  return { publicID: "", version: 0, title: "", subtitle: "", iconPath: "", bottomSEOTitle: "", bottomSEODescription: "", active: true, children: [] };
}

function fromCategory(category: AdminJobCategory): Draft {
  return {
    publicID: category.public_id,
    version: category.version,
    title: category.title ?? "",
    subtitle: category.subtitle ?? "",
    iconPath: category.icon_path ?? "",
    bottomSEOTitle: category.bottom_seo_title ?? "",
    bottomSEODescription: category.bottom_seo_description ?? "",
    active: category.active,
    children: (category.sub_categories ?? []).map((child) => ({
      publicID: child.public_id,
      title: child.title ?? "",
      subtitle: child.subtitle ?? "",
      iconPath: child.icon_path ?? "",
      bottomSEOTitle: child.translations?.find((value) => value.locale === "fr")?.bottom_seo_title ?? "",
      bottomSEODescription: child.translations?.find((value) => value.locale === "fr")?.bottom_seo_description ?? "",
      active: child.active,
    })),
  };
}

// toBody refuse avant l’envoi ce que la cible refuserait : la source lisait le
// sous-titre d’une sous-catégorie sans jamais le valider.
function toBody(draft: Draft) {
  const bounded = (value: string, minimum: number) => {
    const trimmed = value.trim();
    return trimmed.length >= minimum && trimmed.length <= 255 ? trimmed : null;
  };
  const title = bounded(draft.title, 3);
  const subtitle = bounded(draft.subtitle, 3);
  const iconPath = bounded(draft.iconPath, 1);
  if (!title || !subtitle || !iconPath) return null;
  const children: Record<string, unknown>[] = [];
  for (const child of draft.children) {
    const childTitle = bounded(child.title, 3);
    const childSubtitle = bounded(child.subtitle, 3);
    const childIcon = bounded(child.iconPath, 1);
    if (!childTitle || !childSubtitle || !childIcon) return null;
    children.push({
      ...(child.publicID ? { public_id: child.publicID } : {}),
      title: childTitle,
      subtitle: childSubtitle,
      icon_path: childIcon,
      active: child.active,
      bottom_seo_title: child.bottomSEOTitle.trim(),
      bottom_seo_description: child.bottomSEODescription.trim(),
    });
  }
  return {
    ...(draft.publicID ? { version: draft.version } : {}),
    locale: "fr",
    title,
    subtitle,
    icon_path: iconPath,
    active: draft.active,
    bottom_seo_title: draft.bottomSEOTitle.trim(),
    bottom_seo_description: draft.bottomSEODescription.trim(),
    sub_categories: children,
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
