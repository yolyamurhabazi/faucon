"use client";

import type { Route } from "next";
import Link from "next/link";
import { useEffect, useRef, useState, type FormEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import type { AdminContentTag, TagAdministrationPage } from "@/lib/tag-administration-api";

interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string } }

export function TagAdministrationWorkspace({ initial, initialMode, initialTag, search }: {
  initial: TagAdministrationPage;
  initialMode: "create" | "edit";
  initialTag: string;
  search: string;
}) {
  const first = initial.tags.find((item) => item.public_id === initialTag || String(item.legacy_id) === initialTag) ?? initial.tags[0];
  const requestedID = initialMode === "create" ? "" : initialTag || first?.public_id || "";
  const [tags, setTags] = useState(initial.tags);
  const [selectedID, setSelectedID] = useState(requestedID);
  const [detail, setDetail] = useState<AdminContentTag | null>(first && (requestedID === first.public_id || requestedID === String(first.legacy_id)) ? first : initialTag ? null : first ?? null);
  const [creating, setCreating] = useState(initialMode === "create");
  const [title, setTitle] = useState(initialMode === "create" ? "" : first?.title ?? "");
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const keys = useRef<Record<string, string>>({});

  useEffect(() => {
    if (!selectedID || creating || detail?.public_id === selectedID || String(detail?.legacy_id ?? "") === selectedID) return;
    const controller = new AbortController();
    void request<AdminContentTag>(`/api/v3/admin/tags/${selectedID}`, { signal: controller.signal })
      .then((item) => { setDetail(item); setSelectedID(item.public_id); setTitle(item.title); })
      .catch((caught) => { if ((caught as Error).name !== "AbortError") setError(messageOf(caught, "Le tag n’a pas pu être chargé.")); });
    return () => controller.abort();
  }, [selectedID, creating, detail]);

  const clear = () => { setError(""); setNotice(""); };
  const choose = (item: AdminContentTag) => { setSelectedID(item.public_id); setDetail(item); setCreating(false); setTitle(item.title); clear(); };
  const beginCreate = () => { setSelectedID(""); setDetail(null); setCreating(true); setTitle(""); clear(); };
  const replaceTag = (item: AdminContentTag) => setTags((items) => items.some((value) => value.public_id === item.public_id) ? items.map((value) => value.public_id === item.public_id ? item : value) : [item, ...items]);

  const save = async (event: FormEvent) => {
    event.preventDefault();
    const normalized = title.trim();
    if (busy || (!creating && !detail)) return;
    if (normalized.length < 3 || normalized.length > 128) { setError("Le titre doit contenir entre 3 et 128 caractères."); return; }
    const operation = creating ? "create" : `update:${detail?.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      const result = await request<{ tag: AdminContentTag; reused?: boolean }>(creating ? "/api/v3/admin/tags" : `/api/v3/admin/tags/${detail?.public_id}`, {
        method: creating ? "POST" : "PATCH",
        headers: mutationHeaders(keys.current[operation]),
        body: JSON.stringify({ ...(!creating ? { version: detail?.version } : {}), title: normalized }),
      });
      delete keys.current[operation];
      replaceTag(result.tag); setSelectedID(result.tag.public_id); setDetail(result.tag); setTitle(result.tag.title); setCreating(false);
      setNotice(`Le tag a été ${creating ? "créé" : "mis à jour"}, versionné et journalisé.`);
    } catch (caught) { setError(messageOf(caught, "Le tag n’a pas été enregistré.")); }
    finally { setBusy(""); }
  };

  const remove = async () => {
    if (!detail || detail.usage_count > 0 || busy || !window.confirm(`Supprimer définitivement « ${detail.title} » ?`)) return;
    const operation = `delete:${detail.public_id}`;
    keys.current[operation] ??= crypto.randomUUID(); setBusy(operation); clear();
    try {
      await request<{ tag_id: string }>(`/api/v3/admin/tags/${detail.public_id}`, { method: "DELETE", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify({ version: detail.version }) });
      delete keys.current[operation];
      const remaining = tags.filter((item) => item.public_id !== detail.public_id), next = remaining[0] ?? null;
      setTags(remaining); setSelectedID(next?.public_id ?? ""); setDetail(next); setTitle(next?.title ?? ""); setNotice("Le tag a été supprimé.");
    } catch (caught) { setError(messageOf(caught, "Le tag n’a pas été supprimé.")); }
    finally { setBusy(""); }
  };

  return <div className="role-admin tag-admin">
    <header className="role-admin__hero bg-white rounded-24 p-24"><span><Icon name="ticket" size={28}/></span><div><small>INDEXATION DES CONTENUS</small><h1>Tags de contenu</h1><p>{initial.pagination.total} tag{initial.pagination.total === 1 ? "" : "s"}. Les associations avec les cours, packs, événements, emplois et contenus à venir sont protégées.</p></div><button className="btn btn-primary" onClick={beginCreate} type="button"><Icon name="add" size={19}/><span>Nouveau tag</span></button></header>
    <form action="/panel/admin/tags" className="role-admin__filters bg-white rounded-16 p-12 mt-12" method="get"><label><Icon name="search-normal" size={18}/><span className="sr-only">Rechercher un tag</span><input defaultValue={search} maxLength={160} name="search" placeholder="Rechercher un tag"/></label><button className="btn btn-primary" type="submit"><Icon name="search-status" size={18}/><span>Filtrer</span></button>{search ? <Link className="btn btn-outline-secondary" href="/panel/admin/tags"><Icon name="refresh-2" size={18}/><span>Réinitialiser</span></Link> : null}</form>
    {error ? <p className="role-admin__alert is-error mt-12" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}{notice ? <p className="role-admin__alert is-success mt-12" role="status"><Icon name="tick-circle" size={18}/>{notice}</p> : null}
    <section className="role-admin__workspace mt-16">
      <aside aria-label="Liste des tags" className="role-admin__list bg-white rounded-20">{tags.map((item) => <button className={`role-admin__item${selectedID === item.public_id ? " is-active" : ""}`} key={item.public_id} onClick={() => choose(item)} type="button"><span><Icon name="ticket" size={20}/></span><span><strong>{item.title}</strong><small>{item.usage_count} contenu{item.usage_count === 1 ? "" : "s"} associé{item.usage_count === 1 ? "" : "s"}</small></span><em>V{item.version}</em></button>)}{tags.length === 0 ? <p className="role-admin__permission-empty">Aucun tag ne correspond à cette recherche.</p> : null}<TagPagination current={initial.pagination.current_page} last={initial.pagination.last_page} search={search}/></aside>
      <div className="role-admin__editor bg-white rounded-20">
        <header><span><Icon name={creating ? "add" : "ticket"} size={25}/></span><div><small>{creating ? "NOUVEAU TAG" : "TAG VERSIONNÉ"}</small><h2>{creating ? "Créer un tag" : detail?.title ?? "Sélectionnez un tag"}</h2><p>Le service Go empêche la suppression d’un tag encore rattaché à un contenu et journalise chaque changement.</p></div></header>
        {creating || detail ? <form onSubmit={(event) => void save(event)}><fieldset disabled={Boolean(busy)}><div className="role-admin__fields"><label className="is-wide"><span>Titre du tag</span><input autoFocus={creating} maxLength={128} minLength={3} onChange={(event) => setTitle(event.target.value)} placeholder="Ex. Intelligence artificielle" required value={title}/></label></div><footer><span><Icon name="shield-security" size={18}/>{creating ? "Version initiale" : `Version ${detail?.version} · ${detail?.usage_count ?? 0} usage(s)`}</span><div>{!creating && detail ? <button className="btn btn-outline-danger" disabled={Boolean(busy) || detail.usage_count > 0} onClick={() => void remove()} title={detail.usage_count ? "Retirez d’abord les contenus associés" : "Supprimer ce tag"} type="button"><Icon name="trash" size={18}/><span>Supprimer</span></button> : null}<button className="btn btn-primary" disabled={Boolean(busy)} type="submit"><Icon name={busy ? "refresh-2" : "tick-circle"} size={18}/><span>{creating ? "Créer" : "Enregistrer"}</span></button></div></footer></fieldset></form> : <div className="role-admin__empty"><Icon name="ticket" size={44}/><strong>Sélectionnez ou créez un tag</strong></div>}
      </div>
    </section>
  </div>;
}

function mutationHeaders(key: string) { return { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": key }; }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function messageOf(value: unknown, fallback: string) { return value instanceof Error && value.message ? value.message : fallback; }
async function request<T>(url: string, init: RequestInit = {}): Promise<T> { const response = await fetch(url, { ...init, credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json", ...Object.fromEntries(new Headers(init.headers).entries()) } }); const payload = await response.json() as Envelope<T>; if (!response.ok || !payload.success || payload.data === undefined) throw new Error(payload.error?.message ?? "La requête a échoué."); return payload.data; }
function TagPagination({ current, last, search }: { current: number; last: number; search: string }) { if (last <= 1) return null; const href = (page: number) => `/panel/admin/tags?${new URLSearchParams({ ...(search ? { search } : {}), page: String(page) })}` as Route; return <nav aria-label="Pagination des tags" className="role-admin__pagination">{current > 1 ? <Link href={href(current - 1)}><Icon name="arrow-left" size={17}/>Précédent</Link> : <span/>}<strong>{current}/{last}</strong>{current < last ? <Link href={href(current + 1)}>Suivant<Icon name="arrow-right" size={17}/></Link> : <span/>}</nav>; }
