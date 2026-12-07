"use client";

import type { Route } from "next";
import Link from "next/link";
import { useMemo, useRef, useState } from "react";
import type { FormEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import type { AdminPermission, AdminRole, RoleAdministrationPage } from "@/lib/role-administration-api";

interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string } }
interface Draft { code: string; caption: string; isAdministrator: boolean; permissionIDs: Set<string> }

export function RoleAdministrationWorkspace({ initial, initialMode, initialRole, search }: { initial: RoleAdministrationPage; initialMode: "create" | "edit"; initialRole: string; search: string }) {
  const firstRole = initial.roles.find((role) => role.public_id === initialRole) ?? initial.roles[0];
  const [roles, setRoles] = useState(initial.roles);
  const [selectedID, setSelectedID] = useState(initialMode === "create" ? "" : firstRole?.public_id ?? "");
  const [creating, setCreating] = useState(initialMode === "create");
  const [draft, setDraft] = useState<Draft>(() => initialMode === "create" ? emptyDraft() : fromRole(firstRole));
  const [permissionSearch, setPermissionSearch] = useState("");
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const keys = useRef<Record<string, string>>({});
  const selected = roles.find((role) => role.public_id === selectedID);

  const choose = (role: AdminRole) => { setSelectedID(role.public_id); setCreating(false); setDraft(fromRole(role)); setPermissionSearch(""); clearMessages(); };
  const beginCreate = () => { setSelectedID(""); setCreating(true); setDraft(emptyDraft()); setPermissionSearch(""); clearMessages(); };
  const clearMessages = () => { setError(""); setNotice(""); };

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || (!creating && !selected)) return;
    const operation = creating ? "create" : `update:${selected?.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clearMessages();
    const body = creating
      ? { code: draft.code.trim().toLowerCase(), caption: draft.caption.trim(), locale: "fr", is_administrator: draft.isAdministrator, permission_ids: [...draft.permissionIDs] }
      : { version: selected?.version, caption: draft.caption.trim(), locale: "fr", is_administrator: draft.isAdministrator, permission_ids: [...draft.permissionIDs] };
    try {
      const response = await fetch(creating ? "/api/v3/admin/roles" : `/api/v3/admin/roles/${selected?.public_id}`, { method: creating ? "POST" : "PATCH", credentials: "same-origin", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify(body) });
      const payload = await response.json() as Envelope<{ role: AdminRole }>;
      if (!response.ok || !payload.success || !payload.data?.role) throw new Error(payload.error?.message ?? "Le rôle n’a pas été enregistré.");
      delete keys.current[operation];
      const role = payload.data.role;
      setRoles((current) => creating ? [role, ...current] : current.map((item) => item.public_id === role.public_id ? role : item));
      setSelectedID(role.public_id); setCreating(false); setDraft(fromRole(role)); setNotice("Le rôle et ses permissions ont été enregistrés et journalisés.");
    } catch (caught) { setError(caught instanceof Error ? caught.message : "Le rôle n’a pas été enregistré."); }
    finally { setBusy(""); }
  };

  const remove = async () => {
    if (!selected || selected.is_system || selected.account_count > 0 || busy || !window.confirm(`Supprimer définitivement le rôle « ${selected.caption} » ?`)) return;
    const operation = `delete:${selected.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clearMessages();
    try {
      const response = await fetch(`/api/v3/admin/roles/${selected.public_id}`, { method: "DELETE", credentials: "same-origin", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify({ version: selected.version }) });
      const payload = await response.json() as Envelope<{ role_id: string }>;
      if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? "Le rôle n’a pas été supprimé.");
      delete keys.current[operation];
      const remaining = roles.filter((role) => role.public_id !== selected.public_id);
      setRoles(remaining); setSelectedID(remaining[0]?.public_id ?? ""); setDraft(fromRole(remaining[0])); setNotice("Le rôle personnalisé a été supprimé.");
    } catch (caught) { setError(caught instanceof Error ? caught.message : "Le rôle n’a pas été supprimé."); }
    finally { setBusy(""); }
  };

  const protectedRole = Boolean(selected?.is_system);
  return <div className="role-admin">
    <header className="role-admin__hero bg-white rounded-24 p-24"><span><Icon name="shield-tick" size={28}/></span><div><small>GOUVERNANCE DES ACCÈS</small><h1>Rôles et permissions</h1><p>{initial.pagination.total} rôle{initial.pagination.total === 1 ? "" : "s"} · {initial.permissions.length} permissions explicites. Aucun droit implicite n’est accordé par le navigateur.</p></div><button className="btn btn-primary" onClick={beginCreate} type="button"><Icon name="add" size={19}/><span>Nouveau rôle</span></button></header>
    <form action="/panel/admin/roles" className="role-admin__filters bg-white rounded-16 p-12 mt-16" method="get"><label><Icon name="search-normal" size={18}/><span className="sr-only">Rechercher un rôle</span><input defaultValue={search} maxLength={160} name="search" placeholder="Code ou libellé"/></label><button className="btn btn-primary" type="submit"><Icon name="search-normal" size={18}/><span>Filtrer</span></button>{search ? <Link className="btn btn-outline-secondary" href="/panel/admin/roles"><Icon name="refresh-2" size={18}/><span>Réinitialiser</span></Link> : null}</form>
    {error ? <p className="role-admin__alert is-error mt-12" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}{notice ? <p className="role-admin__alert is-success mt-12" role="status"><Icon name="tick-circle" size={18}/>{notice}</p> : null}
    <section className="role-admin__workspace mt-16">
      <aside className="role-admin__list bg-white rounded-20" aria-label="Liste des rôles">{roles.map((role) => <button className={`role-admin__item${selectedID === role.public_id ? " is-active" : ""}`} key={role.public_id} onClick={() => choose(role)} type="button"><span><Icon name={role.is_administrator ? "shield-tick" : "people"} size={21}/></span><span><strong>{role.caption}</strong><small>{role.code} · {role.account_count} compte{role.account_count === 1 ? "" : "s"}</small></span><em>{role.permission_count}</em></button>)}<RolePagination current={initial.pagination.current_page} last={initial.pagination.last_page} search={search}/></aside>
      <form className="role-admin__editor bg-white rounded-20" onSubmit={(event) => void save(event)}>
        <header><span><Icon name={creating ? "add" : "shield-security"} size={25}/></span><div><small>{creating ? "NOUVEAU RÔLE" : selected?.is_system ? "RÔLE SYSTÈME" : "RÔLE PERSONNALISÉ"}</small><h2>{creating ? "Définir un rôle" : selected?.caption ?? "Sélectionnez un rôle"}</h2><p>{protectedRole ? "Les rôles système importés sont en lecture seule pendant la sortie contrôlée de Laravel." : "Les changements sont versionnés, audités et appliqués côté serveur."}</p></div></header>
        {creating || selected ? <fieldset disabled={Boolean(busy) || protectedRole}>
          <div className="role-admin__fields"><label><span>Code stable</span><input disabled={!creating} maxLength={64} onChange={(event) => setDraft((current) => ({ ...current, code: event.target.value }))} pattern="[a-z][a-z0-9_]{2,63}" required value={draft.code}/><small>Minuscules, chiffres et tirets bas. Le code ne change plus après création.</small></label><label><span>Libellé français</span><input maxLength={64} minLength={3} onChange={(event) => setDraft((current) => ({ ...current, caption: event.target.value }))} required value={draft.caption}/></label><label className="role-admin__administrator"><span><strong>Rôle administratif</strong><small>Indicateur de gouvernance ; les permissions restent explicites.</small></span><input checked={draft.isAdministrator} onChange={(event) => setDraft((current) => ({ ...current, isAdministrator: event.target.checked }))} type="checkbox"/></label></div>
          <section className="role-admin__permissions"><header><div><h3>Permissions accordées</h3><p>{draft.permissionIDs.size} sélectionnée{draft.permissionIDs.size === 1 ? "" : "s"} sur {initial.permissions.length}</p></div><label><Icon name="search-normal" size={17}/><input aria-label="Rechercher une permission" onChange={(event) => setPermissionSearch(event.target.value)} placeholder="Filtrer les permissions" value={permissionSearch}/></label></header><PermissionMatrix items={initial.permissions} query={permissionSearch} selected={draft.permissionIDs} setSelected={(permissionIDs) => setDraft((current) => ({ ...current, permissionIDs }))}/></section>
          <footer><span><Icon name="shield-security" size={18}/>{creating ? "Version initiale" : `Version ${selected?.version}`}</span><div>{!creating && selected && !selected.is_system ? <button className="btn btn-outline-danger" disabled={Boolean(busy) || selected.account_count > 0} onClick={() => void remove()} title={selected.account_count > 0 ? "Ce rôle est encore attribué" : "Supprimer ce rôle"} type="button"><Icon name="trash" size={18}/><span>Supprimer</span></button> : null}<button className="btn btn-primary" disabled={Boolean(busy) || protectedRole} type="submit"><Icon name={busy ? "refresh-2" : "tick-circle"} size={18}/><span>{creating ? "Créer le rôle" : "Enregistrer"}</span></button></div></footer>
        </fieldset> : <div className="role-admin__empty"><Icon name="shield-security" size={44}/><strong>Sélectionnez ou créez un rôle</strong></div>}
      </form>
    </section>
  </div>;
}

function PermissionMatrix({ items, query, selected, setSelected }: { items: AdminPermission[]; query: string; selected: Set<string>; setSelected: (value: Set<string>) => void }) {
  const groups = useMemo(() => buildGroups(items, query), [items, query]);
  const toggle = (identifiers: string[], checked: boolean) => { const next = new Set(selected); for (const identifier of identifiers) { if (checked) next.add(identifier); else next.delete(identifier); } setSelected(next); };
  return <div className="role-admin__permission-groups">{groups.map((group) => { const identifiers = group.items.map((item) => item.public_id), all = identifiers.every((identifier) => selected.has(identifier)), some = identifiers.some((identifier) => selected.has(identifier)); return <details key={group.root.public_id} open={query.trim() ? true : undefined}><summary><span><Icon name={group.root.audience === "admin" ? "setting" : "profile-2user"} size={18}/><strong>{group.root.caption}</strong><small>{group.items.length} permission{group.items.length === 1 ? "" : "s"}</small></span><label onClick={(event) => event.stopPropagation()}><input aria-label={`Tout sélectionner pour ${group.root.caption}`} checked={all} data-partial={some && !all} onChange={(event) => toggle(identifiers, event.target.checked)} type="checkbox"/></label></summary><div>{group.items.map((permission) => <label key={permission.public_id}><input checked={selected.has(permission.public_id)} onChange={(event) => toggle([permission.public_id], event.target.checked)} type="checkbox"/><span><strong>{permission.caption}</strong><small>{permission.code}</small></span></label>)}</div></details>; })}{groups.length === 0 ? <p className="role-admin__permission-empty">Aucune permission ne correspond à cette recherche.</p> : null}</div>;
}

function buildGroups(items: AdminPermission[], query: string) {
  const children = new Map<string, AdminPermission[]>(), roots: AdminPermission[] = [];
  for (const item of items) { if (item.parent_id) children.set(item.parent_id, [...(children.get(item.parent_id) ?? []), item]); else roots.push(item); }
  const flatten = (root: AdminPermission): AdminPermission[] => [root, ...(children.get(root.public_id) ?? []).flatMap(flatten)];
  const needle = query.trim().toLocaleLowerCase("fr");
  return roots.map((root) => ({ root, items: flatten(root) })).filter((group) => !needle || group.items.some((item) => `${item.caption} ${item.code}`.toLocaleLowerCase("fr").includes(needle)));
}

function fromRole(role?: AdminRole): Draft { return role ? { code: role.code, caption: role.caption, isAdministrator: role.is_administrator, permissionIDs: new Set(role.permission_ids) } : emptyDraft(); }
function emptyDraft(): Draft { return { code: "", caption: "", isAdministrator: false, permissionIDs: new Set() }; }
function mutationHeaders(key: string) { return { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": key }; }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function RolePagination({ current, last, search }: { current: number; last: number; search: string }) { if (last <= 1) return null; const href = (page: number) => `/panel/admin/roles?${new URLSearchParams({ ...(search ? { search } : {}), page: String(page) })}` as Route; return <nav aria-label="Pagination des rôles" className="role-admin__pagination">{current > 1 ? <Link href={href(current - 1)}><Icon name="arrow-left" size={17}/>Précédent</Link> : <span/>}<strong>{current}/{last}</strong>{current < last ? <Link href={href(current + 1)}>Suivant<Icon name="arrow-right" size={17}/></Link> : <span/>}</nav>; }
