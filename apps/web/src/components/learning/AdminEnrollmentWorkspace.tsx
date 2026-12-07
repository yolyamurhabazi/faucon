"use client";

import type { Route } from "next";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useRef, useState, useTransition, type FormEvent } from "react";

import { Icon, type IconName } from "@/components/theme/Icon";
import type { AdminEnrollment, AdminEnrollmentPage, EnrollmentOption } from "@/lib/learning-session-api";

export interface AdminEnrollmentFilters { status: string; source: string; search: string; course: string; page: number; }
type Dialog = { kind: "create" } | { kind: "revoke" | "restore" | "access"; item: AdminEnrollment };
const statusLabels: Record<AdminEnrollment["status"], string> = { active: "Actif", completed: "Terminé", expired: "Expiré", revoked: "Révoqué" };
const sourceLabels: Record<AdminEnrollment["source_kind"], string> = { purchase: "Achat", free: "Gratuit", manual: "Manuel", gift: "Cadeau", bundle: "Pack", subscription: "Abonnement", installment: "Échelonné" };

export function AdminEnrollmentWorkspace({ initial, filters }: { initial: AdminEnrollmentPage; filters: AdminEnrollmentFilters }) {
  const router = useRouter();
  const [pending, startTransition] = useTransition();
  const [dialog, setDialog] = useState<Dialog | null>(null);
  const submitFilters = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault(); const form = new FormData(event.currentTarget); const query = new URLSearchParams();
    for (const key of ["status", "source", "search", "course"]) { const value = String(form.get(key) ?? "").trim(); if (value) query.set(key, value); }
    startTransition(() => router.push(`/panel/admin/enrollments${query.size ? `?${query}` : ""}` as Route));
  };
  const stats = initial.summary;
  return <section className="admin-enrollments" aria-busy={pending}>
    <header className="admin-enrollments__hero bg-white rounded-16 p-24">
      <div><span className="font-12 text-gray-500 text-uppercase">Administration pédagogique</span><h1 className="font-24 font-weight-bold mb-0">Gestion des inscriptions</h1><p className="font-13 text-gray-500 mt-8 mb-0">Accordez, limitez, révoquez ou restaurez les accès sans détourner les ventes et paiements.</p></div>
      <button className="btn btn-primary" onClick={() => setDialog({ kind: "create" })} type="button"><Icon name="user-add" size={18} /><span className="ml-6">Nouvelle inscription</span></button>
    </header>
    <div className="admin-enrollments__stats mt-16">
      <Stat icon="people" label="Total" value={stats.total} /><Stat icon="shield-tick" label="Actives" tone="success" value={stats.active} /><Stat icon="clock-1" label="Expirées" tone="warning" value={stats.expired} /><Stat icon="key" label="Manuelles" value={stats.manual} /><Stat icon="close-circle" label="Révoquées" tone="danger" value={stats.revoked} />
    </div>
    <form className="admin-enrollments__filters bg-white rounded-16 p-16 mt-16" method="get" onSubmit={submitFilters}>
      <label><span>Recherche</span><input defaultValue={filters.search} maxLength={255} name="search" placeholder="Apprenant ou cours" type="search" /></label>
      <label><span>Statut</span><select defaultValue={filters.status} name="status"><option value="">Tous</option><option value="active">Actifs</option><option value="completed">Terminés</option><option value="expired">Expirés</option><option value="revoked">Révoqués</option></select></label>
      <label><span>Source</span><select defaultValue={filters.source} name="source"><option value="">Toutes</option>{Object.entries(sourceLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}</select></label>
      <label><span>Cours</span><input defaultValue={filters.course} maxLength={128} name="course" placeholder="Slug ou UUID" /></label>
      <button className="btn btn-primary" disabled={pending} type="submit"><Icon name="search-normal" size={18} /><span className="ml-6">Filtrer</span></button>
    </form>
    <div className="d-flex align-items-center justify-content-between mt-16 mb-12"><p className="font-13 text-gray-500 mb-0">{initial.pagination.total} inscription{initial.pagination.total === 1 ? "" : "s"}</p>{hasFilters(filters) ? <Link className="font-13 text-primary" href="/panel/admin/enrollments">Réinitialiser</Link> : null}</div>
    {initial.items.length ? <div className="admin-enrollments__list">{initial.items.map((item) => <EnrollmentCard item={item} key={item.public_id} onAction={(kind) => setDialog({ kind, item })} />)}</div> : <div className="bg-white rounded-16 p-40 text-center"><Icon name="people" size={44} /><h2 className="font-18 mt-12">Aucune inscription trouvée</h2><p className="font-13 text-gray-500 mb-0">Modifiez les filtres ou accordez un premier accès manuel.</p></div>}
    <Pagination filters={filters} page={initial.pagination.current_page} pages={initial.pagination.last_page} />
    {dialog ? <EnrollmentDialog dialog={dialog} onClose={() => setDialog(null)} onSuccess={() => { setDialog(null); router.refresh(); }} /> : null}
  </section>;
}

function Stat({ icon, label, value, tone = "primary" }: { icon: IconName; label: string; value: number; tone?: string }) { return <article className="admin-enrollments__stat bg-white rounded-16 p-16"><span className={`admin-enrollments__stat-icon is-${tone}`}><Icon name={icon} size={21} /></span><span>{label}</span><strong>{value}</strong></article>; }

function EnrollmentCard({ item, onAction }: { item: AdminEnrollment; onAction: (kind: "revoke" | "restore" | "access") => void }) {
  return <article className="admin-enrollment-card bg-white rounded-16 p-16">
    <div className="admin-enrollment-card__person"><span className="admin-enrollment-card__avatar"><Icon name="profile-circle" size={25} /></span><div><h2>{item.learner_name}</h2><p>{item.course_title}</p></div></div>
    <div className="admin-enrollment-card__meta"><span className={`admin-enrollment-card__status is-${item.status}`}>{statusLabels[item.status]}</span><span>{sourceLabels[item.source_kind]}</span><span>Accordé le {formatDate(item.access_granted_at)}</span><span>{item.access_expires_at ? `Expire le ${formatDate(item.access_expires_at)}` : "Accès illimité"}</span></div>
    {item.revocation_reason ? <p className="admin-enrollment-card__reason"><strong>Motif :</strong> {item.revocation_reason}</p> : null}
    <div className="admin-enrollment-card__actions"><button className="btn btn-outline-primary btn-sm" disabled={item.status === "revoked"} onClick={() => onAction("access")} type="button"><Icon name="calendar-tick" size={16} /><span className="ml-6">Durée</span></button>{item.can_revoke ? <button className="btn btn-outline-danger btn-sm" onClick={() => onAction("revoke")} type="button"><Icon name="close-circle" size={16} /><span className="ml-6">Révoquer</span></button> : null}{item.can_restore ? <button className="btn btn-primary btn-sm" onClick={() => onAction("restore")} type="button"><Icon name="refresh-2" size={16} /><span className="ml-6">Restaurer</span></button> : null}</div>
  </article>;
}

function EnrollmentDialog({ dialog, onClose, onSuccess }: { dialog: Dialog; onClose: () => void; onSuccess: () => void }) {
  const [busy, setBusy] = useState(false), [error, setError] = useState("");
  const [accountSearch, setAccountSearch] = useState(""), [courseSearch, setCourseSearch] = useState("");
  const [accounts, setAccounts] = useState<EnrollmentOption[]>([]), [courses, setCourses] = useState<EnrollmentOption[]>([]);
  const requestID = useRef(crypto.randomUUID());
  useEffect(() => { if (dialog.kind !== "create") return; const timer = window.setTimeout(() => void loadOptions("accounts", accountSearch, setAccounts), 250); return () => window.clearTimeout(timer); }, [accountSearch, dialog.kind]);
  useEffect(() => { if (dialog.kind !== "create") return; const timer = window.setTimeout(() => void loadOptions("courses", courseSearch, setCourses), 250); return () => window.clearTimeout(timer); }, [courseSearch, dialog.kind]);
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault(); setBusy(true); setError(""); const form = new FormData(event.currentTarget);
    let endpoint = "/api/v3/admin/enrollments", method: "POST" | "PATCH" = "POST", body: Record<string, unknown> = {};
    if (dialog.kind === "create") body = { learner_public_id: form.get("learner_public_id"), course_public_id: form.get("course_public_id"), ...optionalExpiry(form) };
    else if (dialog.kind === "revoke") { endpoint += `/${dialog.item.public_id}/revoke`; body = { reason: String(form.get("reason") ?? "").trim() }; }
    else if (dialog.kind === "restore") { endpoint += `/${dialog.item.public_id}/restore`; body = optionalExpiry(form); }
    else { endpoint += `/${dialog.item.public_id}/access`; method = "PATCH"; const unlimited = form.get("unlimited") === "on"; body = { unlimited, ...(unlimited ? {} : optionalExpiry(form)) }; }
    try {
      const response = await fetch(endpoint, { method, credentials: "same-origin", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": requestID.current }, body: JSON.stringify(body) });
      const payload = await response.json() as { success?: boolean; error?: { message?: string } };
      if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? "La modification a échoué.");
      onSuccess();
    } catch (caught) { setError(caught instanceof Error ? caught.message : "La modification a échoué."); }
    finally { setBusy(false); }
  };
  const title = dialog.kind === "create" ? "Accorder un accès" : dialog.kind === "revoke" ? "Révoquer l’accès" : dialog.kind === "restore" ? "Restaurer l’accès" : "Modifier la durée";
  return <div className="admin-enrollment-dialog" onMouseDown={(event) => { if (event.target === event.currentTarget && !busy) onClose(); }} role="presentation"><div aria-labelledby="adminEnrollmentDialogTitle" aria-modal="true" className="admin-enrollment-dialog__panel bg-white rounded-16" role="dialog"><header><div><span className="font-11 text-gray-500 text-uppercase">Gestion sécurisée</span><h2 className="font-20 mb-0" id="adminEnrollmentDialogTitle">{title}</h2></div><button aria-label="Fermer" className="public-discovery-icon-btn" disabled={busy} onClick={onClose} type="button"><Icon name="close-circle" size={21} /></button></header><form onSubmit={submit}>
    {dialog.kind === "create" ? <><label><span>Rechercher un apprenant</span><input autoFocus onChange={(event) => setAccountSearch(event.target.value)} placeholder="Nom d’affichage" value={accountSearch} /></label><label><span>Apprenant</span><select name="learner_public_id" required><option value="">Sélectionner</option>{accounts.map((option) => <option key={option.public_id} value={option.public_id}>{option.label}{option.meta ? ` · ${option.meta}` : ""}</option>)}</select></label><label><span>Rechercher un cours</span><input onChange={(event) => setCourseSearch(event.target.value)} placeholder="Titre du cours" value={courseSearch} /></label><label><span>Cours</span><select name="course_public_id" required><option value="">Sélectionner</option>{courses.map((option) => <option key={option.public_id} value={option.public_id}>{option.label}{option.meta ? ` · ${option.meta}` : ""}</option>)}</select></label><ExpiryField optional /></> : null}
    {dialog.kind === "revoke" ? <label><span>Motif obligatoire</span><textarea autoFocus maxLength={500} minLength={1} name="reason" placeholder="Expliquez la raison de la révocation" required rows={4} /></label> : null}
    {dialog.kind === "restore" ? <><p className="font-13 text-gray-500">L’accès à <strong>{dialog.item.course_title}</strong> sera restauré pour {dialog.item.learner_name}.</p><ExpiryField optional /></> : null}
    {dialog.kind === "access" ? <><label className="admin-enrollment-dialog__check"><input name="unlimited" type="checkbox" /><span>Accès illimité</span></label><ExpiryField /></> : null}
    {error ? <p className="admin-enrollment-dialog__error" role="alert">{error}</p> : null}<footer><button className="btn btn-outline-primary" disabled={busy} onClick={onClose} type="button">Annuler</button><button className="btn btn-primary" disabled={busy} type="submit"><Icon name={busy ? "refresh-2" : "shield-tick"} size={17} /><span className="ml-6">{busy ? "Enregistrement…" : "Confirmer"}</span></button></footer>
  </form></div></div>;
}

function ExpiryField({ optional = false }: { optional?: boolean }) { return <label><span>Date d’expiration {optional ? "(facultative)" : ""}</span><input name="access_expires_at" type="datetime-local" /></label>; }
async function loadOptions(kind: "accounts" | "courses", search: string, update: (items: EnrollmentOption[]) => void) { try { const response = await fetch(`/api/v3/admin/enrollments/options?${new URLSearchParams({ kind, search })}`, { credentials: "same-origin", cache: "no-store" }); const payload = await response.json() as { success?: boolean; data?: EnrollmentOption[] }; update(response.ok && payload.success && payload.data ? payload.data : []); } catch { update([]); } }
function optionalExpiry(form: FormData) { const value = String(form.get("access_expires_at") ?? "").trim(); return value ? { access_expires_at: new Date(value).toISOString() } : {}; }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function formatDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short" }).format(new Date(value)); }
function hasFilters(filters: AdminEnrollmentFilters) { return Boolean(filters.status || filters.source || filters.search || filters.course || filters.page > 1); }
function Pagination({ filters, page, pages }: { filters: AdminEnrollmentFilters; page: number; pages: number }) { if (pages <= 1) return null; const href = (target: number) => { const query = new URLSearchParams(); for (const key of ["status", "source", "search", "course"] as const) if (filters[key]) query.set(key, String(filters[key])); query.set("page", String(target)); return `/panel/admin/enrollments?${query}` as Route; }; return <nav aria-label="Pagination des inscriptions" className="d-flex align-items-center justify-content-center gap-8 mt-20">{page > 1 ? <Link className="btn btn-outline-primary btn-sm" href={href(page - 1)}>Précédent</Link> : null}<span className="font-13 text-gray-500">Page {page} sur {pages}</span>{page < pages ? <Link className="btn btn-outline-primary btn-sm" href={href(page + 1)}>Suivant</Link> : null}</nav>; }
