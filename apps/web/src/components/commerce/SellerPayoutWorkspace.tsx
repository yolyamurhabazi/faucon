"use client";

import type { Route } from "next";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useRef, useState, useTransition, type FormEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import type { CommercePayout, CommercePayoutSummary } from "@/lib/commerce-api";

export interface SellerPayoutFilters { status: string; currency: string; page: number; }
interface InitialData { summary: CommercePayoutSummary; items: CommercePayout[]; pagination: { current_page: number; last_page: number; per_page: number; total: number }; }
interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string }; }

export function SellerPayoutWorkspace({ initial, filters }: { initial: InitialData; filters: SellerPayoutFilters }) {
  const router = useRouter();
  const requestID = useRef(crypto.randomUUID());
  const [filterPending, startFilterTransition] = useTransition();
  const [showRequest, setShowRequest] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  const submitFilters = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const form = new FormData(event.currentTarget), query = new URLSearchParams();
    const status = String(form.get("status") ?? ""), currency = String(form.get("currency") ?? "").trim().toUpperCase();
    if (status) query.set("status", status);
    if (currency) query.set("currency", currency);
    startFilterTransition(() => router.push(`/panel/financial/payouts${query.size ? `?${query}` : ""}` as Route));
  };

  const submitRequest = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault(); setBusy(true); setError(""); setNotice("");
    const form = new FormData(event.currentTarget);
    const amount = Number(String(form.get("amount") ?? "").replace(",", "."));
    if (!Number.isFinite(amount) || amount <= 0) { setError("Saisissez un montant supérieur à zéro."); setBusy(false); return; }
    const amountMinor = Math.round(amount * 100);
    if (!Number.isSafeInteger(amountMinor) || amountMinor > initial.summary.available_minor) { setError("Le montant dépasse votre solde disponible."); setBusy(false); return; }
    try {
      const response = await fetch("/api/v3/me/payouts", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": requestID.current }, body: JSON.stringify({ amount_minor: amountMinor, currency: filters.currency, destination_label: String(form.get("destination_label") ?? "").trim() }) });
      const payload = await response.json() as Envelope<CommercePayout>;
      if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? "La demande de reversement n’a pas été enregistrée.");
      requestID.current = crypto.randomUUID(); setShowRequest(false); setNotice("Votre demande est réservée et attend la confirmation du prestataire."); router.refresh();
    } catch (caught) { setError(caught instanceof Error ? caught.message : "La demande de reversement n’a pas été enregistrée."); }
    finally { setBusy(false); }
  };

  return <section className="payout-workspace" aria-busy={busy || filterPending}>
    <header className="commerce-report-hero bg-white rounded-16 p-24"><div><span className="font-12 text-gray-500 text-uppercase">Finance vendeur</span><h1 className="font-24 font-weight-bold mb-0">Mes reversements</h1><p className="font-13 text-gray-500 mt-8 mb-0">Demandez un versement depuis votre solde comptable disponible et suivez chaque décision.</p></div><button className="btn btn-primary" disabled={initial.summary.available_minor <= 0} onClick={() => setShowRequest((value) => !value)} type="button"><Icon name={showRequest ? "close-circle" : "send-2"} size={18} /><span className="ml-6">{showRequest ? "Fermer" : "Demander un reversement"}</span></button></header>
    <div className="commerce-report-stats mt-16"><PayoutStat icon="receipt-item" label="Solde comptable" value={formatMoney(initial.summary.ledger_balance_minor, filters.currency)} /><PayoutStat icon="clock-1" label="Réservé" tone="warning" value={formatMoney(initial.summary.pending_minor, filters.currency)} /><PayoutStat icon="card" label="Disponible" tone="success" value={formatMoney(initial.summary.available_minor, filters.currency)} /><PayoutStat icon="tick-circle" label="Déjà reversé" value={formatMoney(initial.summary.completed_minor, filters.currency)} /></div>
    {showRequest ? <form className="payout-request bg-white rounded-16 p-20 mt-16" onSubmit={submitRequest}><header><span><Icon name="shield-security" size={22} /></span><div><h2 className="font-18 mb-0">Nouvelle demande</h2><p className="font-12 text-gray-500 mb-0">Le montant est réservé immédiatement. Utilisez uniquement une destination déjà vérifiée.</p></div></header><div className="payout-request__grid"><label><span>Montant ({filters.currency})</span><input autoFocus max={initial.summary.available_minor / 100} min="0.01" name="amount" required step="0.01" type="number" /></label><label><span>Destination vérifiée</span><input maxLength={160} minLength={3} name="destination_label" placeholder="Mobile Money vérifié •••• 1234" required /></label></div><p className="payout-security-note"><Icon name="shield-tick" size={17} />Ne saisissez jamais de numéro bancaire complet, code secret ou mot de passe.</p>{error ? <p className="commerce-cart__error" role="alert">{error}</p> : null}<button className="btn btn-primary" disabled={busy} type="submit"><Icon name={busy ? "refresh-2" : "send-2"} size={18} /><span className="ml-6">{busy ? "Enregistrement…" : "Confirmer la demande"}</span></button></form> : null}
    {notice ? <p className="payout-notice mt-16" role="status"><Icon name="tick-circle" size={18} />{notice}</p> : null}
    <form className="financial-journal__filters payout-workspace__filters bg-white rounded-16 p-16 mt-16" method="get" onSubmit={submitFilters}><label><span>Statut</span><select defaultValue={filters.status} name="status"><option value="">Tous</option><option value="requested">En attente</option><option value="completed">Versés</option><option value="rejected">Rejetés</option></select></label><label><span>Devise</span><input defaultValue={filters.currency} maxLength={3} minLength={3} name="currency" pattern="[A-Za-z]{3}" required /></label><button className="btn btn-primary" disabled={filterPending} type="submit"><Icon name="search-normal" size={18} /><span className="ml-6">Filtrer</span></button></form>
    <div className="d-flex align-items-center justify-content-between mt-16 mb-12"><p className="font-13 text-gray-500 mb-0">{initial.pagination.total} demande{initial.pagination.total === 1 ? "" : "s"}</p>{filters.status || filters.page > 1 ? <Link className="font-13 text-primary" href={`/panel/financial/payouts?currency=${filters.currency}` as Route}>Réinitialiser</Link> : null}</div>
    {initial.items.length ? <div className="payout-list">{initial.items.map((item) => <PayoutCard item={item} key={item.public_id} />)}</div> : <div className="bg-white rounded-16 p-40 text-center"><Icon name="receipt-item" size={44} /><h2 className="font-18 mt-12">Aucune demande</h2><p className="font-13 text-gray-500 mb-0">Vos demandes de reversement apparaîtront ici avec leur statut vérifiable.</p></div>}
    <PayoutPagination base="/panel/financial/payouts" filters={filters} page={initial.pagination.current_page} pages={initial.pagination.last_page} />
  </section>;
}

function PayoutCard({ item }: { item: CommercePayout }) { return <article className="payout-card bg-white rounded-16"><span className={`payout-card__icon is-${item.status}`}><Icon name={item.status === "completed" ? "tick-circle" : item.status === "rejected" ? "close-circle" : "clock-1"} size={22} /></span><div className="payout-card__identity"><strong>{item.destination_label}</strong><small>Demandé le {formatDate(item.requested_at)} · {shortID(item.public_id)}</small>{item.status === "completed" && item.provider ? <span>{item.provider} · référence •••• {item.provider_reference_last4}</span> : null}{item.rejection_reason ? <span className="text-danger">{item.rejection_reason}</span> : null}</div><strong className="payout-card__amount">{formatMoney(item.amount_minor, item.currency)}</strong><span className={`commerce-status is-${item.status === "completed" ? "posted" : item.status === "rejected" ? "rejected" : "processing"}`}>{statusLabel(item.status)}</span></article>; }
function PayoutStat({ icon, label, value, tone = "primary" }: { icon: "receipt-item" | "clock-1" | "card" | "tick-circle"; label: string; value: string; tone?: string }) { return <article className="commerce-report-stat bg-white rounded-16 p-16"><span className={`commerce-report-stat__icon is-${tone}`}><Icon name={icon} size={21} /></span><span>{label}</span><strong>{value}</strong></article>; }
function PayoutPagination({ base, filters, page, pages }: { base: string; filters: SellerPayoutFilters; page: number; pages: number }) { if (pages <= 1) return null; const href = (target: number) => { const query = new URLSearchParams({ currency: filters.currency, page: String(target) }); if (filters.status) query.set("status", filters.status); return `${base}?${query}` as Route; }; return <nav aria-label="Pagination des reversements" className="d-flex align-items-center justify-content-center gap-8 mt-20">{page > 1 ? <Link className="btn btn-outline-primary btn-sm" href={href(page - 1)}>Précédent</Link> : null}<span className="font-13 text-gray-500">Page {page} sur {pages}</span>{page < pages ? <Link className="btn btn-outline-primary btn-sm" href={href(page + 1)}>Suivant</Link> : null}</nav>; }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function statusLabel(value: CommercePayout["status"]) { return ({ requested: "En attente", completed: "Versé", rejected: "Rejeté" } as const)[value]; }
function shortID(value: string) { return value.slice(0, 8).toUpperCase(); }
function formatMoney(amount: number, currency: string) { return new Intl.NumberFormat("fr-FR", { style: "currency", currency }).format(amount / 100); }
function formatDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short", timeZone: "Africa/Johannesburg" }).format(new Date(value)); }
