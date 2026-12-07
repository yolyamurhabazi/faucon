"use client";

import type { Route } from "next";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useRef, useState, useTransition, type FormEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import type { CommercePaymentReconciliation, CommercePaymentReconciliationLine } from "@/lib/commerce-api";

export interface PaymentReconciliationFilters { provider: string; status: string; page: number; }
interface InitialData { items: CommercePaymentReconciliation[]; pagination: { current_page: number; last_page: number; per_page: number; total: number }; }
interface StatementRecord { provider_reference: string; status: "captured" | "refunded" | "failed" | "cancelled"; amount_minor: number; currency: string; }
interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string }; }

const statuses = new Set(["captured", "refunded", "failed", "cancelled"]);

export function PaymentReconciliationWorkspace({ initial, filters }: { initial: InitialData; filters: PaymentReconciliationFilters }) {
  const router = useRouter();
  const [pending, startTransition] = useTransition();
  const [showImport, setShowImport] = useState(false);
  const [expanded, setExpanded] = useState<string | null>(null);
  const [details, setDetails] = useState<Record<string, CommercePaymentReconciliation>>({});
  const [loadingDetail, setLoadingDetail] = useState("");
  const [detailError, setDetailError] = useState("");
  const submitFilters = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const form = new FormData(event.currentTarget), query = new URLSearchParams();
    for (const key of ["provider", "status"]) { const value = String(form.get(key) ?? "").trim(); if (value) query.set(key, value); }
    startTransition(() => router.push(`/panel/admin/payment-reconciliation${query.size ? `?${query}` : ""}` as Route));
  };
  const toggle = async (item: CommercePaymentReconciliation) => {
    if (expanded === item.public_id) { setExpanded(null); return; }
    setExpanded(item.public_id); setDetailError("");
    if (details[item.public_id]) return;
    setLoadingDetail(item.public_id);
    try {
      const response = await fetch(`/api/v3/admin/payment-reconciliations/${item.public_id}`, { credentials: "same-origin", cache: "no-store" });
      const payload = await response.json() as Envelope<CommercePaymentReconciliation>;
      if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Le détail du rapprochement est indisponible.");
      setDetails((current) => ({ ...current, [item.public_id]: payload.data! }));
    } catch (caught) { setDetailError(caught instanceof Error ? caught.message : "Le détail du rapprochement est indisponible."); }
    finally { setLoadingDetail(""); }
  };
  const balanced = initial.items.filter((item) => item.status === "balanced").length;
  const discrepancies = initial.items.reduce((sum, item) => sum + item.discrepancy_count, 0);
  return <section className="payment-reconciliation" aria-busy={pending}>
    <header className="commerce-report-hero bg-white rounded-16 p-24"><div><span className="font-12 text-gray-500 text-uppercase">Contrôle financier</span><h1 className="font-24 font-weight-bold mb-0">Rapprochement des paiements</h1><p className="font-13 text-gray-500 mt-8 mb-0">Comparez un relevé prestataire aux paiements internes, sans modifier automatiquement les commandes.</p></div><button className="btn btn-primary" onClick={() => setShowImport((value) => !value)} type="button"><Icon name={showImport ? "close-circle" : "document-upload"} size={18} /><span className="ml-6">{showImport ? "Fermer" : "Importer un relevé"}</span></button></header>
    <div className="commerce-report-stats mt-16"><ReportStat icon="document" label="Rapprochements" value={initial.pagination.total} /><ReportStat icon="tick-circle" label="Équilibrés sur cette page" tone="success" value={balanced} /><ReportStat icon="flag" label="Écarts sur cette page" tone={discrepancies ? "danger" : "success"} value={discrepancies} /></div>
    {showImport ? <StatementImport onCreated={() => { setShowImport(false); router.refresh(); }} /> : null}
    <form className="financial-journal__filters payment-reconciliation__filters bg-white rounded-16 p-16 mt-16" method="get" onSubmit={submitFilters}><label><span>Prestataire</span><input defaultValue={filters.provider} maxLength={64} name="provider" pattern="[a-z0-9][a-z0-9_-]{0,63}" placeholder="provider-name" /></label><label><span>Statut</span><select defaultValue={filters.status} name="status"><option value="">Tous</option><option value="balanced">Équilibré</option><option value="review_required">Révision requise</option></select></label><button className="btn btn-primary" disabled={pending} type="submit"><Icon name="search-normal" size={18} /><span className="ml-6">Filtrer</span></button></form>
    <div className="d-flex align-items-center justify-content-between mt-16 mb-12"><p className="font-13 text-gray-500 mb-0">{initial.pagination.total} rapprochement{initial.pagination.total === 1 ? "" : "s"}</p>{filters.provider || filters.status || filters.page > 1 ? <Link className="font-13 text-primary" href="/panel/admin/payment-reconciliation">Réinitialiser</Link> : null}</div>
    {detailError ? <p className="commerce-cart__error mb-12" role="alert">{detailError}</p> : null}
    {initial.items.length ? <div className="payment-reconciliation__list">{initial.items.map((item) => {
      const open = expanded === item.public_id, detail = details[item.public_id];
      return <article className="reconciliation-card bg-white rounded-16" key={item.public_id}><button aria-expanded={open} className="reconciliation-card__summary" onClick={() => void toggle(item)} type="button"><span className={`reconciliation-card__icon is-${item.status}`}><Icon name={item.status === "balanced" ? "tick-circle" : "flag"} size={21} /></span><span className="reconciliation-card__identity"><strong>{item.provider}</strong><small>{item.statement_reference} · {formatDate(item.created_at)}</small></span><span className="reconciliation-card__score"><strong>{item.matched_count}/{Math.max(item.statement_count, item.internal_count)}</strong><small>correspondances</small></span><span className={`commerce-status is-${item.status === "balanced" ? "posted" : "rejected"}`}>{item.status === "balanced" ? "Équilibré" : `${item.discrepancy_count} écart${item.discrepancy_count === 1 ? "" : "s"}`}</span><Icon name={loadingDetail === item.public_id ? "refresh-2" : open ? "arrow-up" : "arrow-down"} size={18} /></button>{open ? <ReconciliationDetail item={detail ?? item} loading={loadingDetail === item.public_id} /> : null}</article>;
    })}</div> : <div className="bg-white rounded-16 p-40 text-center"><Icon name="search-status" size={44} /><h2 className="font-18 mt-12">Aucun rapprochement</h2><p className="font-13 text-gray-500 mb-0">Importez un relevé de paiement pour créer la première comparaison immuable.</p></div>}
    <Pagination filters={filters} page={initial.pagination.current_page} pages={initial.pagination.last_page} />
  </section>;
}

function StatementImport({ onCreated }: { onCreated: () => void }) {
  const [busy, setBusy] = useState(false), [error, setError] = useState(""), [recordCount, setRecordCount] = useState<number | null>(null);
  const requestID = useRef(crypto.randomUUID());
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault(); setBusy(true); setError(""); setRecordCount(null);
    const form = new FormData(event.currentTarget), currency = String(form.get("currency") ?? "").trim().toUpperCase();
    try {
      const records = parseRecords(String(form.get("records") ?? ""), currency); setRecordCount(records.length);
      const start = new Date(String(form.get("period_start") ?? "")), end = new Date(String(form.get("period_end") ?? ""));
      if (!Number.isFinite(start.getTime()) || !Number.isFinite(end.getTime()) || end <= start) throw new Error("La période du relevé est invalide.");
      const body = { provider: String(form.get("provider") ?? "").trim().toLowerCase(), statement_reference: String(form.get("statement_reference") ?? "").trim(), period_start: start.toISOString(), period_end: end.toISOString(), currency, records };
      const response = await fetch("/api/v3/admin/payment-reconciliations", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": requestID.current }, body: JSON.stringify(body) });
      const payload = await response.json() as Envelope<CommercePaymentReconciliation>;
      if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? "Le relevé n’a pas été rapproché.");
      requestID.current = crypto.randomUUID(); onCreated();
    } catch (caught) { setError(caught instanceof Error ? caught.message : "Le relevé n’a pas été rapproché."); }
    finally { setBusy(false); }
  };
  return <form className="statement-import bg-white rounded-16 p-20 mt-16" onSubmit={submit}><header><div><span className="font-11 text-gray-500 text-uppercase">Instantané immuable</span><h2 className="font-18 mb-0">Importer un relevé prestataire</h2></div><span><Icon name="shield-security" size={22} /></span></header><div className="statement-import__grid"><label><span>Prestataire</span><input maxLength={64} name="provider" pattern="[a-z0-9][a-z0-9_-]{0,63}" placeholder="provider-name" required /></label><label><span>Référence du relevé</span><input maxLength={191} name="statement_reference" required /></label><label><span>Début de période</span><input defaultValue={localDate(-24)} name="period_start" required type="datetime-local" /></label><label><span>Fin de période</span><input defaultValue={localDate(0)} name="period_end" required type="datetime-local" /></label><label><span>Devise</span><input defaultValue="USD" maxLength={3} minLength={3} name="currency" pattern="[A-Za-z]{3}" required /></label></div><label className="statement-import__records"><span>Lignes CSV ou tableau JSON</span><textarea maxLength={500000} name="records" placeholder={'provider_reference,status,amount_minor,currency\nPAY-001,captured,19900,USD'} required rows={7} /><small>Montants en unités mineures. Statuts : captured, refunded, failed ou cancelled. Maximum 2 000 lignes.</small></label>{recordCount !== null ? <p className="statement-import__count"><Icon name="document" size={16} />{recordCount} ligne{recordCount === 1 ? "" : "s"} analysée{recordCount === 1 ? "" : "s"}</p> : null}{error ? <p className="commerce-cart__error" role="alert">{error}</p> : null}<footer><p><Icon name="shield-tick" size={17} />Cette opération détecte les écarts; elle ne capture ni ne rembourse aucun paiement.</p><button className="btn btn-primary" disabled={busy} type="submit"><Icon name={busy ? "refresh-2" : "search-status"} size={18} /><span className="ml-6">{busy ? "Comparaison…" : "Comparer le relevé"}</span></button></footer></form>;
}

function ReconciliationDetail({ item, loading }: { item: CommercePaymentReconciliation; loading: boolean }) {
  if (loading && !item.lines) return <div className="reconciliation-detail is-loading"><Icon name="refresh-2" size={22} /><span>Chargement des lignes sécurisées…</span></div>;
  return <div className="reconciliation-detail"><div className="reconciliation-detail__totals"><span><small>Relevé</small><strong>{formatMoney(item.statement_total_minor, item.currency)}</strong></span><span><small>Interne</small><strong>{formatMoney(item.internal_total_minor, item.currency)}</strong></span><span><small>Période</small><strong>{formatShortDate(item.period_start)} – {formatShortDate(item.period_end)}</strong></span></div>{item.lines?.length ? <div className="reconciliation-lines">{item.lines.map((line) => <ReconciliationLine key={line.public_id} line={line} />)}</div> : <p className="font-12 text-gray-500 mb-0">Aucune ligne détaillée.</p>}</div>;
}

function ReconciliationLine({ line }: { line: CommercePaymentReconciliationLine }) { const matched = line.result === "matched"; return <div className={`reconciliation-line is-${matched ? "matched" : "difference"}`}><span><Icon name={matched ? "tick-circle" : "flag"} size={17} /></span><div><strong>{line.provider_reference}</strong><small>{resultLabel(line.result)}</small></div><div><small>Prestataire</small><strong>{line.statement_amount_minor === undefined ? "—" : formatMoney(line.statement_amount_minor, line.currency)}</strong><span>{line.statement_status ? statusLabel(line.statement_status) : "Absent"}</span></div><div><small>LMS</small><strong>{line.internal_amount_minor === undefined ? "—" : formatMoney(line.internal_amount_minor, line.currency)}</strong><span>{line.internal_status ? statusLabel(line.internal_status) : "Absent"}</span></div></div>; }
function ReportStat({ icon, label, value, tone = "primary" }: { icon: "document" | "tick-circle" | "flag"; label: string; value: number; tone?: string }) { return <article className="commerce-report-stat bg-white rounded-16 p-16"><span className={`commerce-report-stat__icon is-${tone}`}><Icon name={icon} size={21} /></span><span>{label}</span><strong>{value}</strong></article>; }
function Pagination({ filters, page, pages }: { filters: PaymentReconciliationFilters; page: number; pages: number }) { if (pages <= 1) return null; const href = (target: number) => { const query = new URLSearchParams(); if (filters.provider) query.set("provider", filters.provider); if (filters.status) query.set("status", filters.status); query.set("page", String(target)); return `/panel/admin/payment-reconciliation?${query}` as Route; }; return <nav aria-label="Pagination des rapprochements" className="d-flex align-items-center justify-content-center gap-8 mt-20">{page > 1 ? <Link className="btn btn-outline-primary btn-sm" href={href(page - 1)}>Précédent</Link> : null}<span className="font-13 text-gray-500">Page {page} sur {pages}</span>{page < pages ? <Link className="btn btn-outline-primary btn-sm" href={href(page + 1)}>Suivant</Link> : null}</nav>; }

function parseRecords(raw: string, fallbackCurrency: string): StatementRecord[] {
  const value = raw.trim(); if (!value) throw new Error("Ajoutez au moins une ligne au relevé.");
  let records: Array<Record<string, unknown>>;
  if (value.startsWith("[")) {
    const parsed: unknown = JSON.parse(value); if (!Array.isArray(parsed)) throw new Error("Le JSON doit contenir un tableau de lignes."); records = parsed as Array<Record<string, unknown>>;
  } else {
    const lines = value.split(/\r?\n/).map((line) => line.trim()).filter(Boolean); if (!lines.length) throw new Error("Le fichier CSV est vide.");
    const delimiter = lines[0].includes(";") && !lines[0].includes(",") ? ";" : ",";
    const rows = lines.map((line) => parseCSVLine(line, delimiter));
    const normalized = rows[0].map((field) => field.trim().toLowerCase());
    const hasHeader = normalized.includes("provider_reference") && normalized.includes("status") && normalized.includes("amount_minor");
    const indexes = hasHeader ? { reference: normalized.indexOf("provider_reference"), status: normalized.indexOf("status"), amount: normalized.indexOf("amount_minor"), currency: normalized.indexOf("currency") } : { reference: 0, status: 1, amount: 2, currency: 3 };
    records = rows.slice(hasHeader ? 1 : 0).map((row) => ({ provider_reference: row[indexes.reference], status: row[indexes.status], amount_minor: row[indexes.amount], currency: indexes.currency >= 0 ? row[indexes.currency] : fallbackCurrency }));
  }
  if (!records.length || records.length > 2000) throw new Error("Le relevé doit contenir entre 1 et 2 000 lignes.");
  const seen = new Set<string>();
  return records.map((record, index) => {
    const provider_reference = String(record.provider_reference ?? "").trim(), status = String(record.status ?? "").trim().toLowerCase(), currency = String(record.currency ?? fallbackCurrency).trim().toUpperCase(), amount = typeof record.amount_minor === "number" ? record.amount_minor : Number(String(record.amount_minor ?? "").trim());
    if (!provider_reference || provider_reference.length > 191 || /[\r\n\0]/.test(provider_reference)) throw new Error(`Référence invalide à la ligne ${index + 1}.`);
    if (seen.has(provider_reference)) throw new Error(`La référence ${provider_reference} est présente plusieurs fois.`); seen.add(provider_reference);
    if (!statuses.has(status)) throw new Error(`Statut invalide à la ligne ${index + 1}.`);
    if (!Number.isSafeInteger(amount) || amount <= 0) throw new Error(`Montant invalide à la ligne ${index + 1}.`);
    if (!/^[A-Z]{3}$/.test(currency) || currency !== fallbackCurrency) throw new Error(`Devise incohérente à la ligne ${index + 1}.`);
    return { provider_reference, status: status as StatementRecord["status"], amount_minor: amount, currency };
  });
}
function parseCSVLine(line: string, delimiter: string) { const fields: string[] = []; let current = "", quoted = false; for (let index = 0; index < line.length; index++) { const character = line[index]; if (character === '"') { if (quoted && line[index + 1] === '"') { current += '"'; index++; } else quoted = !quoted; } else if (character === delimiter && !quoted) { fields.push(current.trim()); current = ""; } else current += character; } if (quoted) throw new Error("Une ligne CSV contient des guillemets non fermés."); fields.push(current.trim()); return fields; }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function localDate(hours: number) { const date = new Date(Date.now() + hours * 3_600_000), local = new Date(date.getTime() - date.getTimezoneOffset() * 60_000); return local.toISOString().slice(0, 16); }
function resultLabel(value: CommercePaymentReconciliationLine["result"]) { return ({ matched: "Correspondance exacte", missing_internal: "Absent dans le LMS", missing_provider: "Absent du relevé", amount_mismatch: "Montants différents", status_mismatch: "Statuts différents", currency_mismatch: "Devises différentes" } as const)[value]; }
function statusLabel(value: string) { return ({ captured: "Capturé", refunded: "Remboursé", failed: "Échoué", cancelled: "Annulé" } as Record<string, string>)[value] ?? value; }
function formatMoney(amount: number, currency: string) { return new Intl.NumberFormat("fr-FR", { style: "currency", currency }).format(amount / 100); }
function formatDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short", timeZone: "Africa/Johannesburg" }).format(new Date(value)); }
function formatShortDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "short", timeZone: "Africa/Johannesburg" }).format(new Date(value)); }
