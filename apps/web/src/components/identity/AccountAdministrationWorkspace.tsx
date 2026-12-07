"use client";

import type { Route } from "next";
import Link from "next/link";
import Image from "next/image";
import { type FormEvent, useCallback, useEffect, useMemo, useRef, useState } from "react";

import { Icon } from "@/components/theme/Icon";
import type { AccountAdministrationFilters, AccountAdministrationPage, AdminAccount, AdminAccountGroupOption, AdminAccountRoleOption } from "@/lib/account-administration-api";
import type { AdminBadge } from "@/lib/badge-administration-api";

interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string } }

export function AccountAdministrationWorkspace({ initial, filters, startCreate = false }: { initial: AccountAdministrationPage; filters: AccountAdministrationFilters; startCreate?: boolean }) {
  const [accounts, setAccounts] = useState(initial.accounts);
  const [total, setTotal] = useState(initial.pagination.total);
  const [selectedID, setSelectedID] = useState(initial.accounts[0]?.public_id ?? "");
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [roleIDs, setRoleIDs] = useState<string[]>(initial.accounts[0]?.role_ids ?? []);
  const [primaryRoleID, setPrimaryRoleID] = useState(initial.accounts[0]?.primary_role_id ?? "");
  const defaultCreateRole = initial.roleOptions.find((role) => role.code === "user")?.public_id ?? initial.roleOptions[0]?.public_id ?? "";
  const [creating, setCreating] = useState(startCreate && initial.canCreate);
  const [createRoleIDs, setCreateRoleIDs] = useState<string[]>(defaultCreateRole ? [defaultCreateRole] : []);
  const [createPrimaryRoleID, setCreatePrimaryRoleID] = useState(defaultCreateRole);
  const [editingIdentity, setEditingIdentity] = useState(false);
  const [editingSuspension, setEditingSuspension] = useState(false);
  const keys = useRef<Record<string, string>>({});
  const selected = useMemo(() => accounts.find((account) => account.public_id === selectedID) ?? accounts[0], [accounts, selectedID]);

  const select = (account: AdminAccount) => {
    setSelectedID(account.public_id);
    setRoleIDs(account.role_ids);
    setPrimaryRoleID(account.primary_role_id);
    setError("");
    setNotice("");
    setEditingIdentity(false);
    setEditingSuspension(false);
  };

  const toggleRole = (identifier: string, checked: boolean) => {
    const next = checked ? [...new Set([...roleIDs, identifier])] : roleIDs.filter((roleID) => roleID !== identifier);
    if (!next.length) return;
    setRoleIDs(next);
    if (!next.includes(primaryRoleID)) setPrimaryRoleID(next[0]);
  };

  const saveRoles = async () => {
    if (!selected || busy || !roleIDs.length || !primaryRoleID) return;
    const operation = `roles:${selected.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); setError(""); setNotice("");
    try {
      const response = await fetch(`/api/v3/admin/accounts/${encodeURIComponent(selected.public_id)}`, {
        method: "PATCH", credentials: "same-origin",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": keys.current[operation] },
        body: JSON.stringify({ version: selected.version, status: selected.status, contact_verified: selected.contact_verified, access_content: selected.access_content, role_ids: roleIDs, primary_role_id: primaryRoleID }),
      });
      const payload = await response.json() as Envelope<{ account: AdminAccount }>;
      if (!response.ok || !payload.success || !payload.data?.account) throw new Error(payload.error?.message ?? "Les rôles n’ont pas été enregistrés.");
      delete keys.current[operation];
      const account = payload.data.account;
      setAccounts((current) => current.map((item) => item.public_id === account.public_id ? account : item));
      setRoleIDs(account.role_ids); setPrimaryRoleID(account.primary_role_id);
      setNotice("Les rôles ont été enregistrés. Les anciennes sessions du compte ont été invalidées si nécessaire.");
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "Les rôles n’ont pas été enregistrés.");
    } finally { setBusy(""); }
  };

  const updateAccount = async (changes: Partial<Pick<AdminAccount, "status" | "contact_verified" | "access_content">>) => {
    if (!selected || busy) return;
    const operation = `update:${selected.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); setError(""); setNotice("");
    try {
      const response = await fetch(`/api/v3/admin/accounts/${encodeURIComponent(selected.public_id)}`, {
        method: "PATCH", credentials: "same-origin",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": keys.current[operation] },
        body: JSON.stringify({ version: selected.version, status: changes.status ?? selected.status, contact_verified: changes.contact_verified ?? selected.contact_verified, access_content: changes.access_content ?? selected.access_content }),
      });
      const payload = await response.json() as Envelope<{ account: AdminAccount }>;
      if (!response.ok || !payload.success || !payload.data?.account) throw new Error(payload.error?.message ?? "Le compte n’a pas été modifié.");
      delete keys.current[operation];
      const account = payload.data.account;
      setAccounts((current) => current.map((item) => item.public_id === account.public_id ? account : item));
      setNotice("Le compte a été mis à jour et la modification a été journalisée.");
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "Le compte n’a pas été modifié.");
    } finally { setBusy(""); }
  };

  const revokeSessions = async () => {
    if (!selected || busy || !window.confirm(`Déconnecter ${selected.display_name} de tous ses appareils ?`)) return;
    const operation = `sessions:${selected.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); setError(""); setNotice("");
    try {
      const response = await fetch(`/api/v3/admin/accounts/${encodeURIComponent(selected.public_id)}/revoke-sessions`, {
        method: "POST", credentials: "same-origin",
        headers: { "X-CSRF-Token": csrfToken(), "Idempotency-Key": keys.current[operation] },
      });
      const payload = await response.json() as Envelope<{ revoked_sessions: number }>;
      if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Les sessions n’ont pas été révoquées.");
      delete keys.current[operation];
      setAccounts((current) => current.map((item) => item.public_id === selected.public_id ? { ...item, active_sessions: 0 } : item));
      setNotice(`${payload.data.revoked_sessions} session${payload.data.revoked_sessions === 1 ? "" : "s"} révoquée${payload.data.revoked_sessions === 1 ? "" : "s"}.`);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "Les sessions n’ont pas été révoquées.");
    } finally { setBusy(""); }
  };

  const createAccount = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (busy || !createRoleIDs.length || !createPrimaryRoleID) return;
    const form = event.currentTarget;
    const values = new FormData(form);
    const operation = "create";
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); setError(""); setNotice("");
    try {
      const response = await fetch("/api/v3/admin/accounts", {
        method: "POST", credentials: "same-origin",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": keys.current[operation] },
        body: JSON.stringify({
          display_name: String(values.get("display_name") ?? ""), username: String(values.get("username") ?? ""), email: String(values.get("email") ?? ""), mobile: String(values.get("mobile") ?? ""), password: String(values.get("password") ?? ""), status: String(values.get("status") ?? "active"), contact_verified: values.has("contact_verified"), access_content: values.has("access_content"), role_ids: createRoleIDs, primary_role_id: createPrimaryRoleID, group_id: String(values.get("group_id") ?? ""), locale: String(values.get("locale") ?? "fr"), timezone: String(values.get("timezone") ?? "UTC"),
        }),
      });
      const payload = await response.json() as Envelope<{ account: AdminAccount }>;
      if (!response.ok || !payload.success || !payload.data?.account) throw new Error(payload.error?.message ?? "Le compte n’a pas été créé.");
      delete keys.current[operation];
      const account = payload.data.account;
      setAccounts((current) => [account, ...current.filter((item) => item.public_id !== account.public_id)]);
      setTotal((current) => current + (accounts.some((item) => item.public_id === account.public_id) ? 0 : 1));
      select(account);
      form.reset();
      setCreateRoleIDs(defaultCreateRole ? [defaultCreateRole] : []);
      setCreatePrimaryRoleID(defaultCreateRole);
      setCreating(false);
      setNotice(`Le compte de ${account.display_name} a été créé. Son mot de passe n’est plus affiché.`);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "Le compte n’a pas été créé.");
    } finally { setBusy(""); }
  };

  const updateIdentity = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!selected || busy) return;
    const values = new FormData(event.currentTarget);
    const operation = `profile:${selected.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); setError(""); setNotice("");
    try {
      const response = await fetch(`/api/v3/admin/accounts/${encodeURIComponent(selected.public_id)}/profile`, {
        method: "PATCH", credentials: "same-origin",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": keys.current[operation] },
        body: JSON.stringify({
          version: selected.version,
          display_name: String(values.get("display_name") ?? ""),
          username: String(values.get("username") ?? ""),
          email: String(values.get("email") ?? ""),
          mobile: String(values.get("mobile") ?? ""),
          locale: String(values.get("locale") ?? "fr"),
          timezone: String(values.get("timezone") ?? "UTC"),
          currency: String(values.get("currency") ?? ""),
          group_id: String(values.get("group_id") ?? ""),
        }),
      });
      const payload = await response.json() as Envelope<{ account: AdminAccount }>;
      if (!response.ok || !payload.success || !payload.data?.account) throw new Error(payload.error?.message ?? "L’identité n’a pas été modifiée.");
      delete keys.current[operation];
      const account = payload.data.account;
      setAccounts((current) => current.map((item) => item.public_id === account.public_id ? account : item));
      setRoleIDs(account.role_ids); setPrimaryRoleID(account.primary_role_id);
      setEditingIdentity(false);
      setNotice("L’identité, les préférences et le groupe ont été mis à jour. Les sessions ont été invalidées si une coordonnée a changé.");
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "L’identité n’a pas été modifiée.");
    } finally { setBusy(""); }
  };

  const updateSuspension = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!selected || busy) return;
    const values = new FormData(event.currentTarget);
    const mode = String(values.get("suspension_mode") ?? "none");
    const startsAt = String(values.get("banned_from") ?? "");
    const endsAt = String(values.get("banned_until") ?? "");
    const operation = `suspension:${selected.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); setError(""); setNotice("");
    try {
      const banned = mode !== "none";
      const startISO = banned && startsAt ? new Date(startsAt).toISOString() : "";
      const endISO = mode === "temporary" && endsAt ? new Date(endsAt).toISOString() : "";
      const response = await fetch(`/api/v3/admin/accounts/${encodeURIComponent(selected.public_id)}/suspension`, {
        method: "PATCH", credentials: "same-origin",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": keys.current[operation] },
        body: JSON.stringify({ version: selected.version, banned, banned_from: startISO, banned_until: endISO }),
      });
      const payload = await response.json() as Envelope<{ account: AdminAccount }>;
      if (!response.ok || !payload.success || !payload.data?.account) throw new Error(payload.error?.message ?? "La suspension n’a pas été modifiée.");
      delete keys.current[operation];
      const account = payload.data.account;
      setAccounts((current) => current.map((item) => item.public_id === account.public_id ? account : item));
      setEditingSuspension(false);
      setNotice(account.banned ? "La suspension a été enregistrée et les sessions existantes ont été invalidées." : "La suspension a été levée et les anciennes sessions restent invalidées.");
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "La suspension n’a pas été modifiée.");
    } finally { setBusy(""); }
  };

  return <div className="account-admin">
    <header className="account-admin__hero bg-white rounded-24 p-24">
      <span><Icon name="profile-2user" size={28}/></span>
      <div><small>ADMINISTRATION DES IDENTITÉS</small><h1>Comptes utilisateurs</h1><p>{total} compte{total === 1 ? "" : "s"} correspondant aux filtres. Les secrets d’authentification ne sont jamais exposés.</p></div>
      {initial.canCreate ? <button className="btn btn-primary account-admin__create-trigger" onClick={() => setCreating(true)} type="button"><Icon name="user-add" size={18}/><span>Créer un compte</span></button> : null}
    </header>
    <form action="/panel/admin/accounts" className="account-admin__filters bg-white rounded-16 p-12 mt-16" method="get">
      <label className="account-admin__search"><Icon name="search-normal" size={18}/><span className="sr-only">Rechercher</span><input defaultValue={filters.search} maxLength={160} name="search" placeholder="Nom, e-mail, identifiant ou mobile"/></label>
      <select aria-label="Statut" defaultValue={filters.status} name="status"><option value="">Tous les statuts</option><option value="active">Actif</option><option value="pending">En attente</option><option value="inactive">Inactif</option></select>
      <select aria-label="Rôle" defaultValue={filters.role} name="role"><option value="">Tous les rôles</option>{initial.roleOptions.map((role) => <option key={role.public_id} value={role.code}>{role.caption}</option>)}</select>
      <select aria-label="Vérification" defaultValue={filters.verification} name="verification"><option value="">Toute vérification</option><option value="verified">Vérifié</option><option value="unverified">Non vérifié</option></select>
      <select aria-label="Accès au contenu" defaultValue={filters.access} name="access"><option value="">Tout accès</option><option value="allowed">Accès autorisé</option><option value="blocked">Accès bloqué</option></select>
      <select aria-label="Suspension" defaultValue={filters.suspension} name="suspension"><option value="">Toute suspension</option><option value="none">Jamais suspendu</option><option value="scheduled">Programmée</option><option value="active">En cours</option><option value="expired">Expirée</option></select>
      <button className="btn btn-primary" type="submit"><Icon name="search-normal" size={18}/><span>Filtrer</span></button>
      <a className="btn btn-outline-primary" href={exportHref(filters)}><Icon name="document-download" size={18}/><span>Exporter CSV</span></a>
      {hasFilters(filters) ? <Link className="btn btn-outline-secondary" href="/panel/admin/accounts"><Icon name="refresh-2" size={18}/><span>Réinitialiser</span></Link> : null}
    </form>
    {creating ? <CreateAccountPanel busy={Boolean(busy)} groups={initial.groupOptions} onCancel={() => setCreating(false)} onPrimary={setCreatePrimaryRoleID} onSubmit={createAccount} onToggle={(identifier, checked) => {
      const next = checked ? [...new Set([...createRoleIDs, identifier])] : createRoleIDs.filter((roleID) => roleID !== identifier);
      if (!next.length) return;
      setCreateRoleIDs(next);
      if (!next.includes(createPrimaryRoleID)) setCreatePrimaryRoleID(next[0]);
    }} options={initial.roleOptions} primaryRoleID={createPrimaryRoleID} roleIDs={createRoleIDs}/> : null}
    {editingIdentity && selected ? <EditIdentityPanel account={selected} busy={Boolean(busy)} groups={initial.groupOptions} onCancel={() => setEditingIdentity(false)} onSubmit={updateIdentity}/> : null}
    {editingSuspension && selected ? <SuspensionPanel account={selected} busy={Boolean(busy)} onCancel={() => setEditingSuspension(false)} onSubmit={updateSuspension}/> : null}
    {error ? <p className="account-admin__alert is-error mt-12" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}
    {notice ? <p className="account-admin__alert is-success mt-12" role="status"><Icon name="tick-circle" size={18}/>{notice}</p> : null}
    <section className="account-admin__workspace mt-16">
      <aside aria-label="Liste des comptes" className="account-admin__list bg-white rounded-20">
        {accounts.length ? accounts.map((account) => <button className={`account-admin__item${selected?.public_id === account.public_id ? " is-active" : ""}`} key={account.public_id} onClick={() => select(account)} type="button">
          <Avatar account={account}/><span><strong>{account.display_name}</strong><small>{account.email || account.username || "Identité sans coordonnée publique"}</small><span className="account-admin__badges"><em className={`is-${account.status}`}>{statusLabel(account.status)}</em>{account.banned ? <em className="is-banned">{suspensionLabel(account)}</em> : null}{account.roles.slice(0, 2).map((role) => <em key={role}>{roleLabel(role)}</em>)}</span></span><Icon name="arrow-right-1" size={17}/>
        </button>) : <Empty icon="people" title="Aucun compte" text="Aucun compte ne correspond aux filtres sélectionnés."/>}
        <Pagination filters={filters} current={initial.pagination.current_page} last={initial.pagination.last_page}/>
      </aside>
      <article className="account-admin__detail bg-white rounded-20">
        {selected ? <>
          <header><Avatar account={selected} large/><div><span className={`account-admin__state is-${selected.status}`}>{statusLabel(selected.status)}</span><h2>{selected.display_name}</h2><p>{selected.headline || selected.email || selected.username || "Compte utilisateur"}</p></div>{initial.canEdit ? <button className="btn btn-outline-primary account-admin__edit-trigger" disabled={Boolean(busy)} onClick={() => setEditingIdentity(true)} type="button"><Icon name="edit-2" size={17}/><span>Modifier l’identité</span></button> : null}</header>
          <div className="account-admin__facts">
            <Fact icon="sms" label="E-mail" value={selected.email || "Non renseigné"}/><Fact icon="call" label="Mobile" value={selected.mobile || "Non renseigné"}/><Fact icon="people" label="Groupe" value={selected.group_name || "Aucun groupe"}/><Fact icon="global" label="Préférences" value={[selected.locale, selected.currency, selected.timezone].filter(Boolean).join(" · ") || "Par défaut"}/><Fact icon="shield-security" label="Suspension" value={suspensionDescription(selected)}/><Fact icon="login-1" label="Connexions" value={`${selected.login_count} connexion${selected.login_count === 1 ? "" : "s"} · ${selected.active_sessions} active${selected.active_sessions === 1 ? "" : "s"}`}/><Fact icon="calendar" label="Création" value={formatDate(selected.created_at)}/><Fact icon="clock-1" label="Dernière activité" value={selected.last_seen_at ? formatDate(selected.last_seen_at, true) : "Aucune session observée"}/>
          </div>
          {initial.canEdit ? <><section className="account-admin__controls"><h3>Contrôles du compte</h3><label><span><strong>Statut</strong><small>Un compte inactif ne peut plus se connecter.</small></span><select disabled={Boolean(busy)} onChange={(event) => void updateAccount({ status: event.target.value as AdminAccount["status"] })} value={selected.status}><option value="active">Actif</option><option value="pending">En attente</option><option value="inactive">Inactif</option></select></label><label><span><strong>Coordonnée vérifiée</strong><small>Une vérification confirmée ne peut pas être retirée ici.</small></span><input checked={selected.contact_verified} disabled={Boolean(busy) || selected.contact_verified} onChange={(event) => void updateAccount({ contact_verified: event.target.checked })} type="checkbox"/></label><label><span><strong>Accès au contenu</strong><small>Coupe immédiatement l’accès protégé et invalide les sessions.</small></span><input checked={selected.access_content} disabled={Boolean(busy)} onChange={(event) => void updateAccount({ access_content: event.target.checked })} type="checkbox"/></label></section>
          <RoleAssignment busy={Boolean(busy)} changed={!sameIDs(roleIDs, selected.role_ids) || primaryRoleID !== selected.primary_role_id} onPrimary={setPrimaryRoleID} onSave={() => void saveRoles()} onToggle={toggleRole} options={initial.roleOptions} primaryRoleID={primaryRoleID} roleIDs={roleIDs}/>
          <BadgeAssignment accountID={selected.public_id} accountName={selected.display_name} key={selected.public_id}/></> : null}
          <footer><span><Icon name="shield-security" size={18}/>Version administrative {selected.version}</span>{initial.canEdit ? <div className="account-admin__footer-actions"><button className="btn btn-outline-primary" disabled={Boolean(busy)} onClick={() => setEditingSuspension(true)} type="button"><Icon name="danger" size={18}/><span>Gérer la suspension</span></button><button className="btn btn-outline-danger" disabled={Boolean(busy) || selected.active_sessions < 1} onClick={() => void revokeSessions()} type="button"><Icon name={busy.startsWith("sessions:") ? "refresh-2" : "login-1"} size={18}/><span>Déconnecter tous les appareils</span></button></div> : null}</footer>
        </> : <Empty icon="profile-circle" title="Sélectionnez un compte" text="Les informations et contrôles disponibles apparaîtront ici."/>}
      </article>
    </section>
  </div>;
}

function EditIdentityPanel({ account, groups, busy, onSubmit, onCancel }: { account: AdminAccount; groups: AdminAccountGroupOption[]; busy: boolean; onSubmit: (event: FormEvent<HTMLFormElement>) => void; onCancel: () => void }) {
  return <div className="account-admin__create-overlay" role="presentation">
    <section aria-labelledby="edit-account-identity-title" aria-modal="true" className="account-admin__create-panel bg-white rounded-24" role="dialog">
      <header><span><Icon name="edit-2" size={25}/></span><div><h2 id="edit-account-identity-title">Modifier l’identité</h2><p>Coordonnées, préférences et groupe du compte sélectionné.</p></div><button aria-label="Fermer" disabled={busy} onClick={onCancel} title="Fermer" type="button"><Icon name="close-circle" size={22}/></button></header>
      <form onSubmit={onSubmit}>
        <div className="account-admin__create-grid">
          <label><span>Nom complet *</span><input autoComplete="name" defaultValue={account.display_name} maxLength={120} minLength={3} name="display_name" required/></label>
          <label><span>Identifiant public</span><input autoComplete="username" defaultValue={account.username ?? ""} maxLength={64} name="username" pattern="[A-Za-z0-9][A-Za-z0-9._-]{2,63}"/></label>
          <label><span>Adresse e-mail</span><input autoComplete="email" defaultValue={account.email ?? ""} maxLength={254} name="email" type="email"/></label>
          <label><span>Numéro mobile</span><input autoComplete="tel" defaultValue={account.mobile ?? ""} maxLength={64} name="mobile" type="tel"/></label>
          <label><span>Langue</span><input defaultValue={account.locale || "fr"} maxLength={32} name="locale" pattern="[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*" required/></label>
          <label><span>Fuseau horaire</span><input defaultValue={account.timezone || "UTC"} maxLength={64} name="timezone" required/></label>
          <label><span>Devise</span><input defaultValue={account.currency ?? ""} maxLength={3} name="currency" pattern="[A-Za-z]{3}" placeholder="USD"/></label>
          <label><span>Groupe</span><select defaultValue={account.group_id ?? ""} name="group_id"><option value="">Aucun groupe</option>{groups.map((group) => <option key={group.public_id} value={group.public_id}>{group.name}</option>)}</select></label>
        </div>
        <p className="account-admin__identity-warning"><Icon name="shield-security" size={18}/><span>Modifier l’e-mail ou le mobile retire la vérification actuelle. Toute modification d’un identifiant de connexion invalide les sessions existantes.</span></p>
        <footer><button className="btn btn-outline-secondary" disabled={busy} onClick={onCancel} type="button">Annuler</button><button className="btn btn-primary" disabled={busy} type="submit"><Icon name={busy ? "refresh-2" : "tick-circle"} size={18}/><span>{busy ? "Enregistrement…" : "Enregistrer"}</span></button></footer>
      </form>
    </section>
  </div>;
}

function SuspensionPanel({ account, busy, onSubmit, onCancel }: { account: AdminAccount; busy: boolean; onSubmit: (event: FormEvent<HTMLFormElement>) => void; onCancel: () => void }) {
  const initialMode = account.banned ? account.banned_until ? "temporary" : "indefinite" : "none";
  const [mode, setMode] = useState(initialMode);
  const [defaults] = useState(() => {
    const now = Date.now();
    return {
      start: account.banned_from ? toLocalDateTime(account.banned_from) : toLocalDateTime(new Date(now + 60_000).toISOString()),
      end: account.banned_until ? toLocalDateTime(account.banned_until) : toLocalDateTime(new Date(now + 24 * 60 * 60_000).toISOString()),
    };
  });
  return <div className="account-admin__create-overlay" role="presentation">
    <section aria-labelledby="account-suspension-title" aria-modal="true" className="account-admin__create-panel account-admin__suspension-panel bg-white rounded-24" role="dialog">
      <header><span><Icon name="danger" size={25}/></span><div><h2 id="account-suspension-title">Gérer la suspension</h2><p>Blocage immédiat, programmé ou temporaire avec révocation sécurisée des sessions.</p></div><button aria-label="Fermer" disabled={busy} onClick={onCancel} title="Fermer" type="button"><Icon name="close-circle" size={22}/></button></header>
      <form onSubmit={onSubmit}>
        <div className="account-admin__create-grid">
          <label className="account-admin__create-wide"><span>Décision *</span><select name="suspension_mode" onChange={(event) => setMode(event.target.value)} value={mode}><option value="none">Aucune suspension</option><option value="temporary">Suspension temporaire</option><option value="indefinite">Suspension sans date de fin</option></select></label>
          {mode !== "none" ? <label><span>Début *</span><input defaultValue={defaults.start} name="banned_from" required type="datetime-local"/></label> : null}
          {mode === "temporary" ? <label><span>Fin *</span><input defaultValue={defaults.end} name="banned_until" required type="datetime-local"/></label> : null}
        </div>
        <p className="account-admin__identity-warning"><Icon name="shield-security" size={18}/><span>Toute modification de suspension invalide les sessions existantes. Un administrateur ne peut pas se suspendre lui-même ni suspendre le dernier administrateur actif.</span></p>
        <footer><button className="btn btn-outline-secondary" disabled={busy} onClick={onCancel} type="button">Annuler</button><button className={mode === "none" ? "btn btn-primary" : "btn btn-danger"} disabled={busy} type="submit"><Icon name={busy ? "refresh-2" : mode === "none" ? "tick-circle" : "danger"} size={18}/><span>{busy ? "Enregistrement…" : mode === "none" ? "Lever la suspension" : "Confirmer la suspension"}</span></button></footer>
      </form>
    </section>
  </div>;
}

function CreateAccountPanel({ options, groups, roleIDs, primaryRoleID, busy, onToggle, onPrimary, onSubmit, onCancel }: { options: AdminAccountRoleOption[]; groups: AdminAccountGroupOption[]; roleIDs: string[]; primaryRoleID: string; busy: boolean; onToggle: (identifier: string, checked: boolean) => void; onPrimary: (identifier: string) => void; onSubmit: (event: FormEvent<HTMLFormElement>) => void; onCancel: () => void }) {
  return <div className="account-admin__create-overlay" role="presentation">
    <section aria-labelledby="create-account-title" aria-modal="true" className="account-admin__create-panel bg-white rounded-24" role="dialog">
      <header><span><Icon name="user-add" size={25}/></span><div><h2 id="create-account-title">Créer un compte</h2><p>Provisionnement sécurisé de l’identité, des accès et des rôles.</p></div><button aria-label="Fermer" disabled={busy} onClick={onCancel} title="Fermer" type="button"><Icon name="close-circle" size={22}/></button></header>
      <form onSubmit={onSubmit}>
        <div className="account-admin__create-grid">
          <label><span>Nom complet *</span><input autoComplete="name" maxLength={120} minLength={3} name="display_name" required/></label>
          <label><span>Identifiant public</span><input autoComplete="username" maxLength={64} minLength={3} name="username" pattern="[A-Za-z0-9][A-Za-z0-9._-]{2,63}" placeholder="optionnel"/></label>
          <label><span>Adresse e-mail</span><input autoComplete="email" maxLength={254} name="email" type="email"/></label>
          <label><span>Numéro mobile</span><input autoComplete="tel" maxLength={64} name="mobile" type="tel"/></label>
          <label><span>Mot de passe initial *</span><input autoComplete="new-password" maxLength={72} minLength={8} name="password" required type="password"/><small>8 à 72 caractères. Le secret ne sera jamais réaffiché.</small></label>
          <label><span>Statut *</span><select defaultValue="active" name="status" required><option value="active">Actif</option><option value="pending">En attente</option><option value="inactive">Inactif</option></select></label>
          <label><span>Langue</span><input defaultValue="fr" maxLength={32} name="locale" pattern="[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*"/></label>
          <label><span>Fuseau horaire</span><input defaultValue="UTC" maxLength={64} name="timezone"/></label>
          <label className="account-admin__create-wide"><span>Groupe</span><select defaultValue="" name="group_id"><option value="">Aucun groupe</option>{groups.map((group) => <option key={group.public_id} value={group.public_id}>{group.name}</option>)}</select></label>
        </div>
        <div className="account-admin__create-switches"><label><input defaultChecked name="contact_verified" type="checkbox"/><span><strong>Coordonnée vérifiée</strong><small>Autorise immédiatement les fonctionnalités exigeant une vérification.</small></span></label><label><input defaultChecked name="access_content" type="checkbox"/><span><strong>Accès au contenu</strong><small>Peut être coupé ultérieurement depuis la fiche du compte.</small></span></label></div>
        <section className="account-admin__roles account-admin__create-roles"><header><div><h3>Rôles et permissions</h3><p>Au moins un rôle et un rôle principal sont obligatoires.</p></div></header><div className="account-admin__role-grid">{options.map((option) => {
          const checked = roleIDs.includes(option.public_id);
          return <article className={checked ? "is-selected" : ""} key={option.public_id}><label><input checked={checked} disabled={busy || (checked && roleIDs.length === 1)} onChange={(event) => onToggle(option.public_id, event.target.checked)} type="checkbox"/><span><strong>{option.caption}</strong><small>{option.code}{option.is_administrator ? " · administration" : ""}</small></span></label>{checked ? <label className="account-admin__primary"><input checked={primaryRoleID === option.public_id} disabled={busy} name="new-account-primary-role" onChange={() => onPrimary(option.public_id)} type="radio"/><span>Principal</span></label> : null}</article>;
        })}</div></section>
        <footer><button className="btn btn-outline-secondary" disabled={busy} onClick={onCancel} type="button">Annuler</button><button className="btn btn-primary" disabled={busy || !roleIDs.length || !primaryRoleID} type="submit"><Icon name={busy ? "refresh-2" : "user-add"} size={18}/><span>{busy ? "Création…" : "Créer le compte"}</span></button></footer>
      </form>
    </section>
  </div>;
}

function RoleAssignment({ options, roleIDs, primaryRoleID, busy, changed, onToggle, onPrimary, onSave }: { options: AdminAccountRoleOption[]; roleIDs: string[]; primaryRoleID: string; busy: boolean; changed: boolean; onToggle: (identifier: string, checked: boolean) => void; onPrimary: (identifier: string) => void; onSave: () => void }) {
  if (!options.length) return null;
  return <section className="account-admin__roles">
    <header><div><h3>Rôles et permissions</h3><p>Sélectionnez les responsabilités du compte et son rôle principal.</p></div><button className="btn btn-primary" disabled={busy || !changed || !roleIDs.length} onClick={onSave} type="button"><Icon name={busy ? "refresh-2" : "shield-tick"} size={17}/><span>Enregistrer les rôles</span></button></header>
    <div className="account-admin__role-grid">{options.map((option) => {
      const checked = roleIDs.includes(option.public_id);
      return <article className={checked ? "is-selected" : ""} key={option.public_id}>
        <label><input checked={checked} disabled={busy || (checked && roleIDs.length === 1)} onChange={(event) => onToggle(option.public_id, event.target.checked)} type="checkbox"/><span><strong>{option.caption}</strong><small>{option.code}{option.is_system ? " · système" : ""}{option.is_administrator ? " · administration" : ""}</small></span></label>
        {checked ? <label className="account-admin__primary"><input checked={primaryRoleID === option.public_id} disabled={busy} name="primary-account-role" onChange={() => onPrimary(option.public_id)} type="radio"/><span>Principal</span></label> : null}
      </article>;
    })}</div>
  </section>;
}

interface AccountBadgeAward { public_id: string; account_id: string; badge: AdminBadge; source: string; awarded_at: string }
interface AccountBadgeData { awards: AccountBadgeAward[]; available: AdminBadge[] }

function BadgeAssignment({ accountID, accountName }: { accountID: string; accountName: string }) {
  const [data, setData] = useState<AccountBadgeData>({ awards: [], available: [] });
  const [selectedBadgeID, setSelectedBadgeID] = useState("");
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const keys = useRef<Record<string, string>>({});

  const load = useCallback(async (signal?: AbortSignal) => {
    const response = await fetch(`/api/v3/admin/accounts/${encodeURIComponent(accountID)}/badges`, { credentials: "same-origin", cache: "no-store", signal });
    const payload = await response.json() as Envelope<AccountBadgeData>;
    if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Les badges du compte sont indisponibles.");
    setData(payload.data);
    setSelectedBadgeID((current) => payload.data?.available.some((badge) => badge.public_id === current) ? current : payload.data?.available[0]?.public_id ?? "");
  }, [accountID]);

  useEffect(() => {
    const controller = new AbortController();
    void (async () => {
      try {
        const response = await fetch(`/api/v3/admin/accounts/${encodeURIComponent(accountID)}/badges`, { credentials: "same-origin", cache: "no-store", signal: controller.signal });
        const payload = await response.json() as Envelope<AccountBadgeData>;
        if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Les badges du compte sont indisponibles.");
        setData(payload.data);
        setSelectedBadgeID(payload.data.available[0]?.public_id ?? "");
      } catch (caught) {
        if (!controller.signal.aborted) setError(caught instanceof Error ? caught.message : "Les badges du compte sont indisponibles.");
      } finally { if (!controller.signal.aborted) setLoading(false); }
    })();
    return () => controller.abort();
  }, [accountID]);

  const award = async () => {
    if (!selectedBadgeID || busy) return;
    const operation = `award:${accountID}:${selectedBadgeID}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); setError(""); setNotice("");
    try {
      const response = await fetch(`/api/v3/admin/accounts/${encodeURIComponent(accountID)}/badges`, {
        method: "POST", credentials: "same-origin",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": keys.current[operation] },
        body: JSON.stringify({ badge_id: selectedBadgeID }),
      });
      const payload = await response.json() as Envelope<{ award: AccountBadgeAward }>;
      if (!response.ok || !payload.success || !payload.data?.award) throw new Error(payload.error?.message ?? "Le badge n’a pas été attribué.");
      delete keys.current[operation];
      await load();
      setNotice(`Le badge « ${payload.data.award.badge.title} » a été attribué à ${accountName}.`);
    } catch (caught) { setError(caught instanceof Error ? caught.message : "Le badge n’a pas été attribué."); }
    finally { setBusy(""); }
  };

  const revoke = async (awardItem: AccountBadgeAward) => {
    if (busy || !window.confirm(`Retirer le badge « ${awardItem.badge.title} » de ${accountName} ?`)) return;
    const operation = `revoke:${accountID}:${awardItem.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); setError(""); setNotice("");
    try {
      const response = await fetch(`/api/v3/admin/accounts/${encodeURIComponent(accountID)}/badges/${encodeURIComponent(awardItem.public_id)}`, {
        method: "DELETE", credentials: "same-origin",
        headers: { "X-CSRF-Token": csrfToken(), "Idempotency-Key": keys.current[operation] },
      });
      const payload = await response.json() as Envelope<{ award_id: string }>;
      if (!response.ok || !payload.success || !payload.data?.award_id) throw new Error(payload.error?.message ?? "Le badge n’a pas été retiré.");
      delete keys.current[operation];
      await load();
      setNotice(`Le badge « ${awardItem.badge.title} » a été retiré.`);
    } catch (caught) { setError(caught instanceof Error ? caught.message : "Le badge n’a pas été retiré."); }
    finally { setBusy(""); }
  };

  return <section className="account-admin__badge-awards">
    <header><div><h3>Badges attribués</h3><p>Reconnaissances publiques du profil. Chaque action est auditée et notifiée.</p></div><span><Icon name="award" size={20}/>{data.awards.length}</span></header>
    {error ? <p className="account-admin__inline-message is-error" role="alert"><Icon name="danger" size={16}/>{error}</p> : null}
    {notice ? <p className="account-admin__inline-message is-success" role="status"><Icon name="tick-circle" size={16}/>{notice}</p> : null}
    {loading ? <p className="account-admin__badge-loading"><Icon name="refresh-2" size={18}/>Chargement des badges…</p> : <>
      <div className="account-admin__badge-list">{data.awards.length ? data.awards.map((awardItem) => <article key={awardItem.public_id}><span><Icon name="medal" size={20}/></span><div><strong>{awardItem.badge.title}</strong><small>{awardItem.badge.description}</small><em>Attribué le {formatDate(awardItem.awarded_at)}</em></div><button aria-label={`Retirer ${awardItem.badge.title}`} className="btn btn-outline-danger" disabled={Boolean(busy)} onClick={() => void revoke(awardItem)} title="Retirer ce badge" type="button"><Icon name={busy === `revoke:${accountID}:${awardItem.public_id}` ? "refresh-2" : "trash"} size={17}/></button></article>) : <p className="account-admin__badge-empty">Aucun badge attribué à ce compte.</p>}</div>
      <div className="account-admin__badge-add"><label><span>Ajouter un badge</span><select disabled={Boolean(busy) || !data.available.length} onChange={(event) => setSelectedBadgeID(event.target.value)} value={selectedBadgeID}>{data.available.length ? data.available.map((badge) => <option key={badge.public_id} value={badge.public_id}>{badge.title} · {badge.condition_from}–{badge.condition_to}</option>) : <option value="">Tous les badges sont déjà attribués</option>}</select></label><button className="btn btn-primary" disabled={Boolean(busy) || !selectedBadgeID} onClick={() => void award()} type="button"><Icon name={busy.startsWith("award:") ? "refresh-2" : "award"} size={17}/><span>Attribuer</span></button></div>
    </>}
  </section>;
}

function Avatar({ account, large = false }: { account: AdminAccount; large?: boolean }) { const initials = account.display_name.split(/\s+/).slice(0, 2).map((part) => part[0]?.toUpperCase()).join(""); return <span className={`account-admin__avatar${large ? " is-large" : ""}`}>{account.avatar_path ? <Image alt="" fill sizes={large ? "66px" : "44px"} src={safeAsset(account.avatar_path)}/> : initials}</span>; }
function Fact({ icon, label, value }: { icon: "sms" | "call" | "people" | "global" | "shield-security" | "login-1" | "calendar" | "clock-1"; label: string; value: string }) { return <div><span><Icon name={icon} size={18}/></span><p><small>{label}</small><strong>{value}</strong></p></div>; }
function Empty({ icon, title, text }: { icon: "people" | "profile-circle"; title: string; text: string }) { return <div className="account-admin__empty"><Icon name={icon} size={42}/><strong>{title}</strong><span>{text}</span></div>; }
function Pagination({ filters, current, last }: { filters: AccountAdministrationFilters; current: number; last: number }) { if (last <= 1) return null; const href = (page: number) => { const query = new URLSearchParams({ page: String(page) }); for (const [key, value] of Object.entries(filters)) if (key !== "page" && value) query.set(key, String(value)); return `/panel/admin/accounts?${query}` as Route; }; return <nav aria-label="Pagination des comptes" className="account-admin__pagination">{current > 1 ? <Link href={href(current - 1)}><Icon name="arrow-left" size={18}/>Précédent</Link> : <span/>}<strong>{current}/{last}</strong>{current < last ? <Link href={href(current + 1)}>Suivant<Icon name="arrow-right" size={18}/></Link> : <span/>}</nav>; }
function hasFilters(filters: AccountAdministrationFilters) { return Boolean(filters.search || filters.status || filters.role || filters.verification || filters.access || filters.suspension); }
function exportHref(filters: AccountAdministrationFilters) { const query = new URLSearchParams(); for (const [key, value] of Object.entries(filters)) if (key !== "page" && value) query.set(key, String(value)); return `/api/v3/admin/accounts/export${query.size ? `?${query}` : ""}`; }
function statusLabel(value: AdminAccount["status"]) { return { active: "Actif", pending: "En attente", inactive: "Inactif" }[value]; }
function roleLabel(value: string) { return { admin: "Administrateur", organization: "Organisation", teacher: "Formateur", user: "Apprenant" }[value] ?? value; }
function formatDate(value: string, detailed = false) { return new Intl.DateTimeFormat("fr-FR", detailed ? { dateStyle: "medium", timeStyle: "short" } : { dateStyle: "medium" }).format(new Date(value)); }
function suspensionLabel(account: AdminAccount) { if (!account.banned) return "Autorisé"; const now = Date.now(); if (account.banned_from && new Date(account.banned_from).getTime() > now) return "Suspension programmée"; if (account.banned_until && new Date(account.banned_until).getTime() <= now) return "Suspension expirée"; return "Suspendu"; }
function suspensionDescription(account: AdminAccount) { const label = suspensionLabel(account); if (!account.banned) return label; if (account.banned_until) return `${label} · jusqu’au ${formatDate(account.banned_until, true)}`; if (account.banned_from) return `${label} · depuis le ${formatDate(account.banned_from, true)}`; return label; }
function toLocalDateTime(value: string) { const date = new Date(value); const offset = date.getTimezoneOffset() * 60_000; return new Date(date.getTime() - offset).toISOString().slice(0, 16); }
function safeAsset(value: string) { return value.startsWith("/") && !value.startsWith("//") ? value : "/assets/default/img/avatar-default.svg"; }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function sameIDs(left: string[], right: string[]) { const normalizedRight = [...right].sort(); return left.length === right.length && [...left].sort().every((value, index) => value === normalizedRight[index]); }
