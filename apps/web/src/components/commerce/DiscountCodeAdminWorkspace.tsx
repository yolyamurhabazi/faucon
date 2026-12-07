"use client";

import type { Route } from "next";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useRef, useState, useTransition, type FormEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import type { CommerceDiscountCodeAdmin } from "@/lib/commerce-api";
import type { EnrollmentOption } from "@/lib/learning-session-api";

export interface DiscountCodeAdminFilters { status: string; search: string; page: number; }
interface InitialData { items: CommerceDiscountCodeAdmin[]; pagination: { current_page: number; last_page: number; per_page: number; total: number }; }
type Dialog = { kind: "create" } | { kind: "edit"; item: CommerceDiscountCodeAdmin };

export function DiscountCodeAdminWorkspace({ initial, filters }: { initial: InitialData; filters: DiscountCodeAdminFilters }) {
  const router = useRouter();
  const [pending, startTransition] = useTransition();
  const [dialog, setDialog] = useState<Dialog | null>(null);
  const submitFilters = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault(); const form = new FormData(event.currentTarget); const query = new URLSearchParams();
    for (const key of ["status", "search"]) { const value = String(form.get(key) ?? "").trim(); if (value) query.set(key, value); }
    startTransition(() => router.push(`/panel/admin/discount-codes${query.size ? `?${query}` : ""}` as Route));
  };
  const active = initial.items.filter((item) => item.status === "active").length;
  const used = initial.items.reduce((total, item) => total + item.used_count, 0);
  const reserved = initial.items.reduce((total, item) => total + item.reserved_count, 0);
  return <section className="discount-admin" aria-busy={pending}>
    <header className="offline-admin__hero bg-white rounded-16 p-24"><div><span className="font-12 text-gray-500 text-uppercase">Administration commerciale</span><h1 className="font-24 font-weight-bold mb-0">Codes promotionnels</h1><p className="font-13 text-gray-500 mt-8 mb-0">Créez des remises traçables, limitées par devise, cours, compte et période.</p></div><button className="btn btn-primary" onClick={() => setDialog({ kind: "create" })} type="button"><Icon name="discount-shape" size={18} /><span className="ml-6">Nouveau code</span></button></header>
    <div className="offline-admin__stats mt-16"><Stat icon="discount-shape" label="Résultats" value={initial.pagination.total} /><Stat icon="tick-circle" label="Actifs sur cette page" tone="success" value={active} /><Stat icon="shopping-cart" label="Utilisations" value={used} /><Stat icon="clock-1" label="Réservations" tone="warning" value={reserved} /></div>
    <form className="financial-journal__filters bg-white rounded-16 p-16 mt-16" method="get" onSubmit={submitFilters}><label><span>Recherche</span><input defaultValue={filters.search} maxLength={160} name="search" placeholder="Titre ou code" type="search" /></label><label><span>Statut</span><select defaultValue={filters.status} name="status"><option value="">Tous</option><option value="active">Actifs</option><option value="inactive">Inactifs</option></select></label><button className="btn btn-primary" disabled={pending} type="submit"><Icon name="search-normal" size={18} /><span className="ml-6">Filtrer</span></button></form>
    <div className="d-flex align-items-center justify-content-between mt-16 mb-12"><p className="font-13 text-gray-500 mb-0">{initial.pagination.total} code{initial.pagination.total === 1 ? "" : "s"}</p>{filters.status || filters.search || filters.page > 1 ? <Link className="font-13 text-primary" href="/panel/admin/discount-codes">Réinitialiser</Link> : null}</div>
    {initial.items.length ? <div className="discount-admin__list">{initial.items.map((item) => <DiscountCard item={item} key={item.public_id} onEdit={() => setDialog({ kind: "edit", item })} />)}</div> : <div className="bg-white rounded-16 p-40 text-center"><Icon name="discount-shape" size={44} /><h2 className="font-18 mt-12">Aucun code trouvé</h2><p className="font-13 text-gray-500 mb-0">Créez une première remise ou modifiez les filtres.</p></div>}
    <Pagination filters={filters} page={initial.pagination.current_page} pages={initial.pagination.last_page} />
    {dialog ? <DiscountDialog dialog={dialog} key={dialog.kind === "edit" ? dialog.item.public_id : "create"} onClose={() => setDialog(null)} onSuccess={() => { setDialog(null); router.refresh(); }} /> : null}
  </section>;
}

function Stat({ icon, label, value, tone = "primary" }: { icon: "discount-shape" | "tick-circle" | "shopping-cart" | "clock-1"; label: string; value: number; tone?: string }) { return <article className="offline-admin__stat bg-white rounded-16 p-16"><span className={`offline-admin__stat-icon is-${tone}`}><Icon name={icon} size={21} /></span><span>{label}</span><strong>{value}</strong></article>; }

function DiscountCard({ item, onEdit }: { item: CommerceDiscountCodeAdmin; onEdit: () => void }) {
  const value = item.discount_type === "percentage" ? `${item.percent ?? 0} %` : formatMoney(item.amount_minor ?? 0, item.currency);
  return <article className="discount-card bg-white rounded-16 p-16"><span className={`discount-card__icon is-${item.status}`}><Icon name="discount-shape" size={23} /></span><div className="discount-card__identity"><h2>{item.title}</h2><p><code>{item.code}</code> · {value} · {item.currency}</p><small>{item.source === "all" ? "Tous les cours" : `${item.course_ids.length} cours`} · {item.user_scope === "all_users" ? "Tous les comptes" : `${item.account_ids.length} compte(s)`}</small></div><div className="discount-card__usage"><strong>{item.used_count} / {item.usage_limit}</strong><span>{item.reserved_count} réservation{item.reserved_count === 1 ? "" : "s"}</span><small>Expire le {formatDate(item.expires_at)}</small></div><span className={`commerce-status is-${item.status}`}>{item.status === "active" ? "Actif" : "Inactif"}</span><button aria-label={`Modifier ${item.title}`} className="public-discovery-icon-btn" onClick={onEdit} title="Modifier" type="button"><Icon name="edit-2" size={18} /></button></article>;
}

function DiscountDialog({ dialog, onClose, onSuccess }: { dialog: Dialog; onClose: () => void; onSuccess: () => void }) {
  const item = dialog.kind === "edit" ? dialog.item : null;
  const [busy, setBusy] = useState(false), [error, setError] = useState("");
  const [discountType, setDiscountType] = useState(item?.discount_type ?? "percentage"), [source, setSource] = useState(item?.source ?? "all"), [scope, setScope] = useState(item?.user_scope ?? "all_users");
  const [courseSearch, setCourseSearch] = useState(""), [accountSearch, setAccountSearch] = useState("");
  const [courseOptions, setCourseOptions] = useState<EnrollmentOption[]>([]), [accountOptions, setAccountOptions] = useState<EnrollmentOption[]>([]);
  const [courses, setCourses] = useState<EnrollmentOption[]>(() => (item?.course_ids ?? []).map((public_id) => ({ public_id, label: shortID(public_id) })));
  const [accounts, setAccounts] = useState<EnrollmentOption[]>(() => (item?.account_ids ?? []).map((public_id) => ({ public_id, label: shortID(public_id) })));
  const requestID = useRef(crypto.randomUUID());
  useEffect(() => { if (source !== "course") return; const timer = window.setTimeout(() => void loadOptions("courses", courseSearch, setCourseOptions), 250); return () => window.clearTimeout(timer); }, [courseSearch, source]);
  useEffect(() => { if (scope !== "special_users") return; const timer = window.setTimeout(() => void loadOptions("accounts", accountSearch, setAccountOptions), 250); return () => window.clearTimeout(timer); }, [accountSearch, scope]);
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault(); setBusy(true); setError(""); const form = new FormData(event.currentTarget);
    const starts = new Date(String(form.get("starts_at") ?? "")), expires = new Date(String(form.get("expires_at") ?? ""));
    if (!Number.isFinite(starts.getTime()) || !Number.isFinite(expires.getTime())) { setError("La période de validité est invalide."); setBusy(false); return; }
    const numberOrNull = (name: string) => { const value = String(form.get(name) ?? "").trim(); return value === "" ? null : Number(value); };
    const body = {
      title: String(form.get("title") ?? "").trim(), code: String(form.get("code") ?? "").trim(), status: String(form.get("status") ?? "active"), discount_type: discountType, source, user_scope: scope,
      currency: String(form.get("currency") ?? "").trim().toUpperCase(), percent: discountType === "percentage" ? numberOrNull("value") : null, amount_minor: discountType === "fixed_amount" ? numberOrNull("value") : null,
      max_amount_minor: numberOrNull("max_amount_minor"), minimum_order_minor: numberOrNull("minimum_order_minor") ?? 0, usage_limit: numberOrNull("usage_limit") ?? 1,
      first_purchase_only: form.get("first_purchase_only") === "on", private: form.get("private") === "on", course_ids: source === "course" ? courses.map((value) => value.public_id) : [], account_ids: scope === "special_users" ? accounts.map((value) => value.public_id) : [],
      starts_at: starts.toISOString(), expires_at: expires.toISOString(),
    };
    const endpoint = item ? `/api/v3/admin/discount-codes/${item.public_id}` : "/api/v3/admin/discount-codes";
    try { const response = await fetch(endpoint, { method: item ? "PATCH" : "POST", credentials: "same-origin", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": requestID.current }, body: JSON.stringify(body) }); const payload = await response.json() as { success?: boolean; error?: { message?: string } }; if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? "Le code n’a pas été enregistré."); onSuccess(); }
    catch (caught) { setError(caught instanceof Error ? caught.message : "Le code n’a pas été enregistré."); } finally { setBusy(false); }
  };
  return <div className="admin-enrollment-dialog" onMouseDown={(event) => { if (event.target === event.currentTarget && !busy) onClose(); }} role="presentation"><div aria-labelledby="discountDialogTitle" aria-modal="true" className="admin-enrollment-dialog__panel discount-dialog bg-white rounded-16" role="dialog"><header><div><span className="font-11 text-gray-500 text-uppercase">Remise sécurisée</span><h2 className="font-20 mb-0" id="discountDialogTitle">{item ? "Modifier le code" : "Créer un code"}</h2></div><button aria-label="Fermer" className="public-discovery-icon-btn" disabled={busy} onClick={onClose} type="button"><Icon name="close-circle" size={21} /></button></header><form onSubmit={submit}>
    <div className="discount-dialog__grid"><label><span>Titre</span><input autoFocus defaultValue={item?.title} maxLength={160} name="title" required /></label><label><span>Code</span><input autoComplete="off" defaultValue={item?.code} maxLength={64} minLength={3} name="code" pattern="[A-Za-z0-9][A-Za-z0-9_-]{2,63}" required /></label><label><span>Statut</span><select defaultValue={item?.status ?? "active"} name="status"><option value="active">Actif</option><option value="inactive">Inactif</option></select></label><label><span>Devise</span><input defaultValue={item?.currency ?? "USD"} maxLength={3} minLength={3} name="currency" pattern="[A-Za-z]{3}" required /></label><label><span>Type</span><select onChange={(event) => setDiscountType(event.target.value as "percentage" | "fixed_amount")} value={discountType}><option value="percentage">Pourcentage</option><option value="fixed_amount">Montant fixe</option></select></label><label><span>{discountType === "percentage" ? "Pourcentage" : "Montant en unités mineures"}</span><input defaultValue={discountType === "percentage" ? item?.percent : item?.amount_minor} max={discountType === "percentage" ? 100 : undefined} min="1" name="value" required type="number" /></label><label><span>Plafond en unités mineures</span><input defaultValue={item?.max_amount_minor} min="1" name="max_amount_minor" type="number" /></label><label><span>Minimum de commande</span><input defaultValue={item?.minimum_order_minor ?? 0} min="0" name="minimum_order_minor" required type="number" /></label><label><span>Nombre maximal d’utilisations</span><input defaultValue={item?.usage_limit ?? 1} max="1000000" min="1" name="usage_limit" required type="number" /></label><label><span>Début</span><input defaultValue={localDate(item?.starts_at, 0)} name="starts_at" required type="datetime-local" /></label><label><span>Expiration</span><input defaultValue={localDate(item?.expires_at, 24)} name="expires_at" required type="datetime-local" /></label></div>
    <div className="discount-dialog__grid"><label><span>Portée</span><select onChange={(event) => setSource(event.target.value as "all" | "course")} value={source}><option value="all">Tous les cours</option><option value="course">Cours sélectionnés</option></select></label><label><span>Utilisateurs</span><select onChange={(event) => setScope(event.target.value as "all_users" | "special_users")} value={scope}><option value="all_users">Tous les comptes</option><option value="special_users">Comptes sélectionnés</option></select></label></div>
    {source === "course" ? <RelationPicker kind="courses" label="Cours autorisés" options={courseOptions} search={courseSearch} selected={courses} setSearch={setCourseSearch} setSelected={setCourses} /> : null}
    {scope === "special_users" ? <RelationPicker kind="accounts" label="Comptes autorisés" options={accountOptions} search={accountSearch} selected={accounts} setSearch={setAccountSearch} setSelected={setAccounts} /> : null}
    <div className="discount-dialog__checks"><label><input defaultChecked={item?.first_purchase_only} name="first_purchase_only" type="checkbox" /><span>Première commande uniquement</span></label><label><input defaultChecked={item?.private} name="private" type="checkbox" /><span>Code privé</span></label></div>
    {error ? <p className="admin-enrollment-dialog__error" role="alert">{error}</p> : null}<footer><button className="btn btn-outline-primary" disabled={busy} onClick={onClose} type="button">Annuler</button><button className="btn btn-primary" disabled={busy || source === "course" && courses.length === 0 || scope === "special_users" && accounts.length === 0} type="submit"><Icon name={busy ? "refresh-2" : "shield-tick"} size={17} /><span className="ml-6">{busy ? "Enregistrement…" : "Enregistrer"}</span></button></footer>
  </form></div></div>;
}

function RelationPicker({ kind, label, options, search, selected, setSearch, setSelected }: { kind: "courses" | "accounts"; label: string; options: EnrollmentOption[]; search: string; selected: EnrollmentOption[]; setSearch: (value: string) => void; setSelected: (value: EnrollmentOption[]) => void }) {
  const add = (id: string) => { const option = options.find((value) => value.public_id === id); if (option && !selected.some((value) => value.public_id === id)) setSelected([...selected, option]); };
  return <fieldset className="discount-dialog__relations"><legend>{label}</legend><div className="discount-dialog__relation-search"><input aria-label={`Rechercher ${label.toLowerCase()}`} onChange={(event) => setSearch(event.target.value)} placeholder={kind === "courses" ? "Titre du cours" : "Nom du compte"} value={search} /><select aria-label={`Ajouter ${label.toLowerCase()}`} defaultValue="" onChange={(event) => { add(event.target.value); event.target.value = ""; }}><option value="">Sélectionner puis ajouter</option>{options.filter((option) => !selected.some((value) => value.public_id === option.public_id)).map((option) => <option key={option.public_id} value={option.public_id}>{option.label}{option.meta ? ` · ${option.meta}` : ""}</option>)}</select></div><div className="discount-dialog__chips">{selected.map((option) => <span key={option.public_id}>{option.label}<button aria-label={`Retirer ${option.label}`} onClick={() => setSelected(selected.filter((value) => value.public_id !== option.public_id))} type="button"><Icon name="close-circle" size={14} /></button></span>)}</div></fieldset>;
}

async function loadOptions(kind: "accounts" | "courses", search: string, update: (items: EnrollmentOption[]) => void) { try { const response = await fetch(`/api/v3/admin/enrollments/options?${new URLSearchParams({ kind, search })}`, { credentials: "same-origin", cache: "no-store" }); const payload = await response.json() as { success?: boolean; data?: EnrollmentOption[] }; update(response.ok && payload.success && payload.data ? payload.data : []); } catch { update([]); } }
function Pagination({ filters, page, pages }: { filters: DiscountCodeAdminFilters; page: number; pages: number }) { if (pages <= 1) return null; const href = (target: number) => { const query = new URLSearchParams(); if (filters.status) query.set("status", filters.status); if (filters.search) query.set("search", filters.search); query.set("page", String(target)); return `/panel/admin/discount-codes?${query}` as Route; }; return <nav aria-label="Pagination des codes promotionnels" className="d-flex align-items-center justify-content-center gap-8 mt-20">{page > 1 ? <Link className="btn btn-outline-primary btn-sm" href={href(page - 1)}>Précédent</Link> : null}<span className="font-13 text-gray-500">Page {page} sur {pages}</span>{page < pages ? <Link className="btn btn-outline-primary btn-sm" href={href(page + 1)}>Suivant</Link> : null}</nav>; }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function formatMoney(amount: number, currency: string) { return new Intl.NumberFormat("fr-FR", { style: "currency", currency }).format(amount / 100); }
function formatDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short", timeZone: "Africa/Johannesburg" }).format(new Date(value)); }
function localDate(value: string | undefined, hours: number) { const date = value ? new Date(value) : new Date(Date.now() + hours * 3_600_000); return new Date(date.getTime() - date.getTimezoneOffset() * 60_000).toISOString().slice(0, 16); }
function shortID(value: string) { return value.length > 12 ? `${value.slice(0, 8)}…${value.slice(-4)}` : value; }
