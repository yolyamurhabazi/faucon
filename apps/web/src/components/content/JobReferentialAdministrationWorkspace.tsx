"use client";

import type { Route } from "next";
import Link from "next/link";
import { useRef, useState, type FormEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import type {
  AdminJobReferentialEntry,
  JobReferentialAdministrationPage,
  JobReferentialSummary,
} from "@/lib/job-referential-administration-api";

interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string } }

interface Draft {
  publicID: string;
  version: number;
  locale: string;
  title: string;
  iconPath: string;
  active: boolean;
}

const wording = {
  "employment-types": {
    eyebrow: "TYPES DE CONTRAT",
    heading: "Types de contrat",
    singular: "type de contrat",
    basePath: "/panel/admin/job-employment-types",
    icon: "briefcase" as const,
  },
  "experience-levels": {
    eyebrow: "NIVEAUX D’EXPÉRIENCE",
    heading: "Niveaux d’expérience",
    singular: "niveau d’expérience",
    basePath: "/panel/admin/job-experience-levels",
    icon: "medal" as const,
  },
};

// Un seul écran sert les deux référentiels : la source en avait deux, à
// l'identique, et c'est leur permission qui diffère, pas leur comportement.
export function JobReferentialAdministrationWorkspace({ initial }: { initial: JobReferentialAdministrationPage }) {
  const words = wording[initial.slug];
  const [entries, setEntries] = useState(initial.entries);
  const [summary, setSummary] = useState(initial.summary);
  const [draft, setDraft] = useState<Draft | null>(() => (initial.detail ? fromEntry(initial.detail, "fr") : initial.mode === "create" ? newDraft() : null));
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const keys = useRef<Record<string, string>>({});

  const endpoint = `/api/v3/admin/job-${initial.slug}`;
  const clear = () => { setError(""); setNotice(""); };

  const edit = async (entry: AdminJobReferentialEntry) => {
    if (busy) return;
    setBusy(`load:${entry.public_id}`); clear();
    try {
      const detail = await request<AdminJobReferentialEntry>(`${endpoint}/${entry.public_id}?locale=fr`);
      setDraft(fromEntry(detail, "fr"));
    } catch (caught) {
      setError(messageOf(caught, "L’entrée n’a pas pu être ouverte."));
    } finally { setBusy(""); }
  };

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || !draft) return;
    const body = toBody(draft);
    if (!body) {
      setError("Un titre de 3 à 255 caractères et une icône sont exigés.");
      return;
    }
    const creating = draft.publicID === "";
    const operation = creating ? `create:${draft.locale}:${draft.title}` : `update:${draft.publicID}:${draft.version}:${draft.locale}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      const receipt = await request<{ entry: AdminJobReferentialEntry; reused?: boolean }>(
        creating ? endpoint : `${endpoint}/${draft.publicID}`,
        { method: creating ? "POST" : "PATCH", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify(body) },
      );
      delete keys.current[operation];
      setDraft(fromEntry(receipt.entry, draft.locale));
      setNotice(creating ? "L’entrée est créée." : "L’entrée est enregistrée.");
      await refresh();
    } catch (caught) {
      setError(messageOf(caught, "L’entrée n’a pas été enregistrée."));
    } finally { setBusy(""); }
  };

  // La source supprimait sans rien demander, et la clé étrangère vidait le
  // champ de chaque offre concernée. Ici, la cible refuse.
  const remove = async (entry: AdminJobReferentialEntry) => {
    if (busy) return;
    const operation = `delete:${entry.public_id}:${entry.version}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      await request<{ entry_id: string }>(`${endpoint}/${entry.public_id}`, {
        method: "DELETE", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify({ version: entry.version }),
      });
      delete keys.current[operation];
      if (draft?.publicID === entry.public_id) setDraft(null);
      setNotice("L’entrée est supprimée.");
      await refresh();
    } catch (caught) {
      setError(messageOf(caught, "L’entrée n’a pas été supprimée."));
    } finally { setBusy(""); }
  };

  const refresh = async () => {
    const query = new URLSearchParams({ search: initial.search, page: String(initial.pagination.current_page), per_page: "10", locale: "fr" });
    try {
      const response = await fetch(`${endpoint}?${query}`, { credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json" } });
      const payload = await response.json() as Envelope<AdminJobReferentialEntry[]> & { meta?: { summary?: JobReferentialSummary } };
      if (response.ok && payload.success && payload.data) {
        setEntries(payload.data);
        if (payload.meta?.summary) setSummary(payload.meta.summary);
      }
    } catch { /* la liste affichée reste celle du rendu serveur */ }
  };

  return <div className="role-admin job-referentials-admin">
    <header className="role-admin__hero bg-white rounded-24 p-24">
      <span><Icon name={words.icon} size={28}/></span>
      <div>
        <small>{words.eyebrow}</small>
        <h1>{words.heading}</h1>
        <p>{summary.total} entrées · {summary.active} actives, {summary.inactive} inactives · {summary.unused} que plus aucune offre ne porte.</p>
      </div>
      <button className="btn btn-primary" disabled={Boolean(busy)} onClick={() => { clear(); setDraft(newDraft()); }} type="button">
        <Icon name="add-circle" size={18}/><span>Nouvelle entrée</span>
      </button>
    </header>

    {error ? <p className="role-admin__alert is-error mt-12" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}
    {notice ? <p className="role-admin__alert is-success mt-12" role="status"><Icon name="tick-circle" size={18}/>{notice}</p> : null}

    <form action={words.basePath} className="role-admin__filters bg-white rounded-16 p-12 mt-12" method="get">
      <label>
        <span>Rechercher</span>
        <input defaultValue={initial.search} maxLength={160} name="search" placeholder={`Titre d’un ${words.singular}`} type="search"/>
      </label>
      <div className="role-admin__filters-actions">
        <button className="btn btn-primary" type="submit"><Icon name="search-normal" size={18}/><span>Filtrer</span></button>
        {initial.search ? <Link className="btn btn-outline-secondary" href={words.basePath as Route}><Icon name="refresh-2" size={18}/><span>Réinitialiser</span></Link> : null}
      </div>
    </form>

    <section aria-label={words.heading} className="job-referentials-admin__list bg-white rounded-20 p-20 mt-16">
      {entries.length === 0 ? <p className="role-admin__permission-empty">Aucune entrée ne correspond.</p> : null}
      {entries.map((entry) => <article className={entry.active ? "" : "is-inactive"} key={entry.public_id}>
        <span className="job-referentials-admin__icon" title={entry.icon_path}><Icon name={words.icon} size={18}/></span>
        <div className="job-referentials-admin__identity">
          <strong>{entry.title || "Sans titre"}</strong>
          <small>
            {entry.job_count} offres {entry.active ? null : <>· <em>inactive</em></>}
            {entry.translations && entry.translations.length > 1 ? <> · {entry.translations.length} langues</> : null}
          </small>
        </div>
        <div className="job-referentials-admin__actions">
          <button className="btn btn-outline-secondary" disabled={Boolean(busy)} onClick={() => void edit(entry)} type="button"><Icon name="edit-2" size={16}/><span>Modifier</span></button>
          <button className="btn btn-outline-danger" disabled={Boolean(busy)} onClick={() => void remove(entry)} type="button"><Icon name="trash" size={16}/><span>Supprimer</span></button>
        </div>
      </article>)}
      <JobReferentialPagination basePath={words.basePath} current={initial.pagination.current_page} last={initial.pagination.last_page} search={initial.search}/>
    </section>

    {draft ? <form className="job-referentials-admin__editor bg-white rounded-20 p-20 mt-16" onSubmit={save}>
      <header>
        <div>
          <strong>{draft.publicID ? `Modifier le ${words.singular}` : `Nouveau ${words.singular}`}</strong>
          <small>{draft.publicID ? `Version ${draft.version} · l’enregistrement refuse une version dépassée` : "Le titre doit être libre dans la langue choisie"}</small>
        </div>
        <button className="btn btn-outline-secondary" disabled={Boolean(busy)} onClick={() => { clear(); setDraft(null); }} type="button"><Icon name="close-circle" size={16}/><span>Fermer</span></button>
      </header>

      <div className="job-referentials-admin__fields">
        <label><span>Langue</span><input maxLength={16} onChange={(event) => setDraft({ ...draft, locale: event.target.value.toLowerCase() })} pattern="[a-z]{2,3}(-[a-z0-9]{2,8})*" required type="text" value={draft.locale}/></label>
        <label><span>Titre</span><input maxLength={255} minLength={3} onChange={(event) => setDraft({ ...draft, title: event.target.value })} required type="text" value={draft.title}/></label>
        <label><span>Icône</span><input maxLength={255} onChange={(event) => setDraft({ ...draft, iconPath: event.target.value })} placeholder="/storage/jobs/temps-plein.svg" required type="text" value={draft.iconPath}/></label>
        <label className="job-referentials-admin__switch"><input checked={draft.active} onChange={(event) => setDraft({ ...draft, active: event.target.checked })} type="checkbox"/><span>Entrée active</span></label>
      </div>

      {draft.publicID && initial.detail?.public_id === draft.publicID && initial.detail.translations && initial.detail.translations.length > 0
        ? <ul className="job-referentials-admin__languages">
            {initial.detail.translations.map((translation) => <li key={translation.locale}>
              <button className="btn btn-outline-secondary" disabled={Boolean(busy)} onClick={() => setDraft({ ...draft, locale: translation.locale, title: translation.title })} type="button">
                <Icon name="global" size={14}/><span>{translation.locale.toUpperCase()}</span>
              </button>
            </li>)}
          </ul>
        : null}

      <footer>
        <small><Icon name="shield-tick" size={16}/>Une entrée que des offres portent encore ne peut pas être supprimée, et deux entrées ne partagent pas un titre dans la même langue.</small>
        <button className="btn btn-primary" disabled={Boolean(busy)} type="submit"><Icon name="tick-circle" size={17}/><span>{busy ? "Enregistrement…" : draft.publicID ? "Enregistrer" : "Créer l’entrée"}</span></button>
      </footer>
    </form> : null}
  </div>;
}

function JobReferentialPagination({ basePath, current, last, search }: { basePath: string; current: number; last: number; search: string }) {
  if (last <= 1) return null;
  const href = (page: number) => {
    const query = new URLSearchParams({ page: String(page) });
    if (search) query.set("search", search);
    return `${basePath}?${query}` as Route;
  };
  return <nav aria-label="Pagination du référentiel" className="role-admin__pagination">
    {current > 1 ? <Link href={href(current - 1)}><Icon name="arrow-left" size={17}/>Précédent</Link> : <span/>}
    <strong>{current}/{last}</strong>
    {current < last ? <Link href={href(current + 1)}>Suivant<Icon name="arrow-right" size={17}/></Link> : <span/>}
  </nav>;
}

function newDraft(): Draft {
  return { publicID: "", version: 0, locale: "fr", title: "", iconPath: "", active: true };
}

function fromEntry(entry: AdminJobReferentialEntry, locale: string): Draft {
  const translation = entry.translations?.find((value) => value.locale === locale);
  return {
    publicID: entry.public_id,
    version: entry.version,
    locale,
    title: translation?.title ?? entry.title ?? "",
    iconPath: entry.icon_path ?? "",
    active: entry.active,
  };
}

function toBody(draft: Draft) {
  const title = draft.title.trim();
  const iconPath = draft.iconPath.trim();
  const locale = draft.locale.trim().toLowerCase();
  if (title.length < 3 || title.length > 255 || iconPath === "" || iconPath.length > 255) return null;
  if (!/^[a-z]{2,3}(-[a-z0-9]{2,8})*$/.test(locale)) return null;
  return {
    ...(draft.publicID ? { version: draft.version } : {}),
    locale,
    title,
    icon_path: iconPath,
    active: draft.active,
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
