"use client";

import type { Route } from "next";
import Link from "next/link";
import { useEffect, useRef, useState, type FormEvent } from "react";

import { Icon, type IconName } from "@/components/theme/Icon";
import type {
  AdminProductBadge,
  ProductBadgeAdministrationPage,
  ProductBadgeContent,
  ProductBadgeOption,
} from "@/lib/product-badge-administration-api";

interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string } }
interface Draft { title: string; icon: string; color: string; background: string; enabled: boolean; startsAt: string; endsAt: string }

const availableIcons: IconName[] = ["ticket", "award", "medal", "star-1", "discount-shape", "shopping-bag", "book-1", "calendar"];
const productBadgeContentTypeLabels: Record<string, string> = { course: "Cours", bundle: "Pack de cours", product: "Produit", blog_article: "Article de blog", upcoming_course: "Cours à venir", event: "Événement" };

export function ProductBadgeAdministrationWorkspace({ initial, initialBadge, initialMode, search, enabled }: {
  initial: ProductBadgeAdministrationPage;
  initialBadge: string;
  initialMode: "create" | "edit";
  search: string;
  enabled: string;
}) {
  const first = initial.badges.find((item) => item.public_id === initialBadge) ?? initial.badges[0];
  const [badges, setBadges] = useState(initial.badges);
  const [selectedID, setSelectedID] = useState(initialMode === "create" ? "" : first?.public_id ?? "");
  const [detail, setDetail] = useState<AdminProductBadge | null>(first ?? null);
  const [creating, setCreating] = useState(initialMode === "create");
  const [draft, setDraft] = useState<Draft>(() => initialMode === "create" ? emptyDraft() : fromBadge(first));
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [contentType, setContentType] = useState(initial.contentTypes[0] ?? "course");
  const [contentSearch, setContentSearch] = useState("");
  const [options, setOptions] = useState<ProductBadgeOption[]>([]);
  const [targetID, setTargetID] = useState("");
  const keys = useRef<Record<string, string>>({});
  const detailID = detail?.public_id ?? "";

  useEffect(() => {
    if (!selectedID || creating) return;
    const controller = new AbortController();
    void request<AdminProductBadge>(`/api/v3/admin/product-badges/${selectedID}`, { signal: controller.signal })
      .then((item) => { setDetail(item); setDraft(fromBadge(item)); })
      .catch((caught) => { if ((caught as Error).name !== "AbortError") setError(messageOf(caught, "Le badge n’a pas pu être chargé.")); });
    return () => controller.abort();
  }, [selectedID, creating]);

  useEffect(() => {
    if (!detailID || creating) return;
    const controller = new AbortController();
    const timer = window.setTimeout(() => {
      const query = new URLSearchParams({ type: contentType, search: contentSearch.trim() });
      void request<ProductBadgeOption[]>(`/api/v3/admin/product-badges/content-options?${query}`, { signal: controller.signal })
        .then((items) => { setOptions(items); setTargetID((current) => items.some((item) => item.public_id === current) ? current : items[0]?.public_id ?? ""); })
        .catch((caught) => { if ((caught as Error).name !== "AbortError") setError(messageOf(caught, "Les contenus disponibles n’ont pas pu être chargés.")); });
    }, 250);
    return () => { window.clearTimeout(timer); controller.abort(); };
  }, [contentType, contentSearch, creating, detailID]);

  const clear = () => { setError(""); setNotice(""); };
  const choose = (badge: AdminProductBadge) => { setSelectedID(badge.public_id); setDetail(badge); setCreating(false); setDraft(fromBadge(badge)); clear(); };
  const beginCreate = () => { setSelectedID(""); setDetail(null); setCreating(true); setDraft(emptyDraft()); clear(); };
  const replaceBadge = (badge: AdminProductBadge) => setBadges((items) => items.some((item) => item.public_id === badge.public_id) ? items.map((item) => item.public_id === badge.public_id ? badge : item) : [badge, ...items]);

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || (!creating && !detail)) return;
    const operation = creating ? "create" : `update:${detail?.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      const payload = {
        ...(!creating ? { version: detail?.version } : {}),
        title: draft.title.trim(), icon: draft.icon, color: draft.color, background: draft.background,
        enabled: draft.enabled, locale: "fr", starts_at: toISO(draft.startsAt), ends_at: toISO(draft.endsAt),
      };
      const result = await request<{ badge: AdminProductBadge }>(creating ? "/api/v3/admin/product-badges" : `/api/v3/admin/product-badges/${detail?.public_id}`, {
        method: creating ? "POST" : "PATCH", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify(payload),
      });
      delete keys.current[operation];
      const badge = { ...result.badge, contents: creating ? [] : detail?.contents ?? [] };
      replaceBadge(badge); setSelectedID(badge.public_id); setDetail(badge); setDraft(fromBadge(badge)); setCreating(false);
      setNotice("Le badge produit a été enregistré, versionné et journalisé.");
    } catch (caught) { setError(messageOf(caught, "Le badge n’a pas été enregistré.")); }
    finally { setBusy(""); }
  };

  const remove = async () => {
    if (!detail || detail.content_count > 0 || busy || !window.confirm(`Supprimer définitivement le badge « ${detail.title} » ?`)) return;
    const operation = `delete:${detail.public_id}`; keys.current[operation] ??= crypto.randomUUID(); setBusy(operation); clear();
    try {
      await request<{ badge_id: string }>(`/api/v3/admin/product-badges/${detail.public_id}`, { method: "DELETE", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify({ version: detail.version }) });
      delete keys.current[operation];
      const remaining = badges.filter((item) => item.public_id !== detail.public_id), next = remaining[0] ?? null;
      setBadges(remaining); setSelectedID(next?.public_id ?? ""); setDetail(next); setDraft(fromBadge(next)); setNotice("Le badge produit a été supprimé.");
    } catch (caught) { setError(messageOf(caught, "Le badge n’a pas été supprimé.")); }
    finally { setBusy(""); }
  };

  const attachContent = async (event: FormEvent) => {
    event.preventDefault();
    if (!detail || !targetID || busy) return;
    const operation = `attach:${detail.public_id}:${contentType}:${targetID}`; keys.current[operation] ??= crypto.randomUUID(); setBusy(operation); clear();
    try {
      const result = await request<{ content: ProductBadgeContent }>(`/api/v3/admin/product-badges/${detail.public_id}/contents`, { method: "POST", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify({ type: contentType, target_public_id: targetID }) });
      delete keys.current[operation];
      const contents = [result.content, ...(detail.contents ?? [])], updated = { ...detail, contents, content_count: contents.length };
      setDetail(updated); replaceBadge(updated); setNotice("Le badge est maintenant associé au contenu sélectionné.");
    } catch (caught) { setError(messageOf(caught, "L’association n’a pas été créée.")); }
    finally { setBusy(""); }
  };

  const detachContent = async (content: ProductBadgeContent) => {
    if (!detail || busy || !window.confirm(`Retirer « ${content.title} » de ce badge ?`)) return;
    const operation = `detach:${content.public_id}`; keys.current[operation] ??= crypto.randomUUID(); setBusy(operation); clear();
    try {
      await request<{ content_id: string }>(`/api/v3/admin/product-badges/${detail.public_id}/contents/${content.public_id}`, { method: "DELETE", headers: mutationHeaders(keys.current[operation]) });
      delete keys.current[operation];
      const contents = (detail.contents ?? []).filter((item) => item.public_id !== content.public_id), updated = { ...detail, contents, content_count: contents.length };
      setDetail(updated); replaceBadge(updated); setNotice("L’association a été retirée.");
    } catch (caught) { setError(messageOf(caught, "L’association n’a pas été retirée.")); }
    finally { setBusy(""); }
  };

  return <div className="role-admin product-badge-admin">
    <header className="role-admin__hero bg-white rounded-24 p-24"><span><Icon name="ticket" size={28}/></span><div><small>MISE EN AVANT DU CATALOGUE</small><h1>Badges produits</h1><p>{initial.pagination.total} badge{initial.pagination.total === 1 ? "" : "s"}. Les libellés visuels sont planifiés, traduits et associés aux contenus sans rechargement.</p></div><button className="btn btn-primary" onClick={beginCreate} type="button"><Icon name="add" size={19}/><span>Nouveau badge</span></button></header>
    <form action="/panel/admin/product-badges" className="role-admin__filters bg-white rounded-16 p-12 mt-16" method="get"><label><Icon name="search-normal" size={18}/><span className="sr-only">Rechercher un badge produit</span><input defaultValue={search} maxLength={160} name="search" placeholder="Titre du badge"/></label><select defaultValue={enabled} name="enabled"><option value="">Tous les états</option><option value="true">Activés</option><option value="false">Désactivés</option></select><button className="btn btn-primary" type="submit"><Icon name="search-status" size={18}/><span>Filtrer</span></button>{search || enabled ? <Link className="btn btn-outline-secondary" href="/panel/admin/product-badges"><Icon name="refresh-2" size={18}/><span>Réinitialiser</span></Link> : null}</form>
    {error ? <p className="role-admin__alert is-error mt-12" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}{notice ? <p className="role-admin__alert is-success mt-12" role="status"><Icon name="tick-circle" size={18}/>{notice}</p> : null}
    <section className="role-admin__workspace mt-16">
      <aside aria-label="Liste des badges produits" className="role-admin__list bg-white rounded-20">{badges.map((badge) => <button className={`role-admin__item${selectedID === badge.public_id ? " is-active" : ""}`} key={badge.public_id} onClick={() => choose(badge)} type="button"><span style={{ background: badge.background, color: badge.color }}><Icon name={safeIcon(badge.icon)} size={20}/></span><span><strong>{badge.title}</strong><small>{badge.enabled ? (badge.active ? "Actif maintenant" : "Planifié") : "Désactivé"} · {badge.content_count} contenu(s)</small></span><em>{badge.version}</em></button>)}{badges.length === 0 ? <p className="role-admin__permission-empty">Aucun badge produit ne correspond aux filtres.</p> : null}<ProductBadgePagination current={initial.pagination.current_page} enabled={enabled} last={initial.pagination.last_page} search={search}/></aside>
      <div className="role-admin__editor bg-white rounded-20">
        <header><span><Icon name={creating ? "add" : "ticket"} size={25}/></span><div><small>{creating ? "NOUVEAU BADGE PRODUIT" : "DÉFINITION VERSIONNÉE"}</small><h2>{creating ? "Créer un libellé visuel" : detail?.title ?? "Sélectionnez un badge"}</h2><p>Les couleurs, la période et chaque association sont contrôlées côté serveur.</p></div></header>
        {creating || detail ? <>
          <form onSubmit={(event) => void save(event)}><fieldset disabled={Boolean(busy)}>
            <div className="product-badge-admin__preview" style={{ background: draft.background, color: draft.color }}><Icon name={safeIcon(draft.icon)} size={24}/><strong>{draft.title || "Aperçu du badge"}</strong></div>
            <div className="role-admin__fields product-badge-admin__fields"><label><span>Titre français</span><input maxLength={160} minLength={2} onChange={(event) => setDraft((value) => ({ ...value, title: event.target.value }))} required value={draft.title}/></label><label><span>Icône Iconsax</span><select onChange={(event) => setDraft((value) => ({ ...value, icon: event.target.value }))} value={draft.icon}>{availableIcons.map((icon) => <option key={icon} value={icon}>{icon}</option>)}</select></label><label><span>Couleur du texte</span><input onChange={(event) => setDraft((value) => ({ ...value, color: event.target.value.toUpperCase() }))} pattern="#[0-9A-Fa-f]{6}" required value={draft.color}/></label><label><span>Couleur de fond</span><input onChange={(event) => setDraft((value) => ({ ...value, background: event.target.value.toUpperCase() }))} pattern="#[0-9A-Fa-f]{6}" required value={draft.background}/></label><label><span>Début d’affichage</span><input onChange={(event) => setDraft((value) => ({ ...value, startsAt: event.target.value }))} type="datetime-local" value={draft.startsAt}/></label><label><span>Fin d’affichage</span><input min={draft.startsAt || undefined} onChange={(event) => setDraft((value) => ({ ...value, endsAt: event.target.value }))} type="datetime-local" value={draft.endsAt}/></label><label className="role-admin__administrator"><span><strong>Badge activé</strong><small>La période reste également prise en compte.</small></span><input checked={draft.enabled} onChange={(event) => setDraft((value) => ({ ...value, enabled: event.target.checked }))} type="checkbox"/></label></div>
            <footer><span><Icon name="shield-security" size={18}/>{creating ? "Version initiale" : `Version ${detail?.version} · ${detail?.content_count ?? 0} association(s)`}</span><div>{!creating && detail ? <button className="btn btn-outline-danger" disabled={Boolean(busy) || detail.content_count > 0} onClick={() => void remove()} title={detail.content_count > 0 ? "Retirez d’abord toutes les associations" : "Supprimer ce badge"} type="button"><Icon name="trash" size={18}/><span>Supprimer</span></button> : null}<button className="btn btn-primary" disabled={Boolean(busy)} type="submit"><Icon name={busy ? "refresh-2" : "tick-circle"} size={18}/><span>{creating ? "Créer le badge" : "Enregistrer"}</span></button></div></footer>
          </fieldset></form>
          {!creating && detail ? <section className="product-badge-admin__contents"><header><div><h3>Contenus associés</h3><p>Appliquez ce badge à un cours, produit, article, événement ou pack.</p></div><strong>{detail.content_count}</strong></header><form className="product-badge-admin__attach" onSubmit={(event) => void attachContent(event)}><label><span>Type</span><select onChange={(event) => setContentType(event.target.value)} value={contentType}>{initial.contentTypes.map((type) => <option key={type} value={type}>{productBadgeContentTypeLabels[type] ?? type}</option>)}</select></label><label><span>Rechercher</span><input maxLength={160} onChange={(event) => setContentSearch(event.target.value)} placeholder="Titre du contenu" value={contentSearch}/></label><label><span>Contenu</span><select disabled={options.length === 0} onChange={(event) => setTargetID(event.target.value)} required value={targetID}>{options.length ? options.map((option) => <option key={option.public_id} value={option.public_id}>{option.title} · {option.status}</option>) : <option value="">Aucun résultat</option>}</select></label><button className="btn btn-primary" disabled={Boolean(busy) || !targetID} type="submit"><Icon name="add" size={18}/><span>Associer</span></button></form><div className="product-badge-admin__content-list">{(detail.contents ?? []).map((content) => <article key={content.public_id}><span><Icon name={contentTypeIcon(content.type)} size={20}/></span><div><strong>{content.title}</strong><small>{productBadgeContentTypeLabels[content.type] ?? content.type}</small></div><button aria-label={`Retirer ${content.title}`} disabled={Boolean(busy)} onClick={() => void detachContent(content)} title="Retirer cette association" type="button"><Icon name="trash" size={18}/></button></article>)}{(detail.contents ?? []).length === 0 ? <p>Aucun contenu n’utilise encore ce badge.</p> : null}</div></section> : null}
        </> : <div className="role-admin__empty"><Icon name="ticket" size={44}/><strong>Sélectionnez ou créez un badge produit</strong></div>}
      </div>
    </section>
  </div>;
}

function emptyDraft(): Draft { return { title: "", icon: "ticket", color: "#FFFFFF", background: "#1F6BFF", enabled: true, startsAt: "", endsAt: "" }; }
function fromBadge(badge?: AdminProductBadge | null): Draft { return badge ? { title: badge.title, icon: safeIcon(badge.icon), color: badge.color, background: badge.background, enabled: badge.enabled, startsAt: toLocal(badge.starts_at), endsAt: toLocal(badge.ends_at) } : emptyDraft(); }
function safeIcon(value?: string): IconName { return availableIcons.includes(value as IconName) ? value as IconName : "ticket"; }
function contentTypeIcon(type: string): IconName { return type === "course" || type === "upcoming_course" ? "book-1" : type === "bundle" ? "category-2" : type === "product" ? "shopping-bag" : type === "blog_article" ? "note-2" : "calendar"; }
function toLocal(value?: string) { if (!value) return ""; const date = new Date(value); if (Number.isNaN(date.getTime())) return ""; const offset = date.getTimezoneOffset() * 60_000; return new Date(date.getTime() - offset).toISOString().slice(0, 16); }
function toISO(value: string) { return value ? new Date(value).toISOString() : null; }
function mutationHeaders(key: string) { return { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": key }; }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function messageOf(value: unknown, fallback: string) { return value instanceof Error && value.message ? value.message : fallback; }
async function request<T>(url: string, init: RequestInit = {}): Promise<T> { const response = await fetch(url, { ...init, credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json", ...Object.fromEntries(new Headers(init.headers).entries()) } }); const payload = await response.json() as Envelope<T>; if (!response.ok || !payload.success || payload.data === undefined) throw new Error(payload.error?.message ?? "La requête a échoué."); return payload.data; }
function ProductBadgePagination({ current, last, search, enabled }: { current: number; last: number; search: string; enabled: string }) { if (last <= 1) return null; const href = (page: number) => `/panel/admin/product-badges?${new URLSearchParams({ ...(search ? { search } : {}), ...(enabled ? { enabled } : {}), page: String(page) })}` as Route; return <nav aria-label="Pagination des badges produits" className="role-admin__pagination">{current > 1 ? <Link href={href(current - 1)}><Icon name="arrow-left" size={17}/>Précédent</Link> : <span/>}<strong>{current}/{last}</strong>{current < last ? <Link href={href(current + 1)}>Suivant<Icon name="arrow-right" size={17}/></Link> : <span/>}</nav>; }
