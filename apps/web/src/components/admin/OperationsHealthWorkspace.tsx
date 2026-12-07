"use client";

import { useCallback, useEffect, useState } from "react";

import { Icon, type IconName } from "@/components/theme/Icon";
import type { OperationalHealth } from "@/lib/operations-api";

interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string }; }

export function OperationsHealthWorkspace({ initial }: { initial: OperationalHealth }) {
  const [snapshot, setSnapshot] = useState(initial);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const refresh = useCallback(async () => {
    if (document.visibilityState !== "visible") return;
    setBusy(true);
    try {
      const response = await fetch("/api/v3/admin/operations/health", { credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json" } });
      const payload = await response.json() as Envelope<OperationalHealth>;
      if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "L’état de la plateforme est indisponible.");
      setSnapshot(payload.data);
      setError("");
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "L’état de la plateforme est indisponible.");
    } finally {
      setBusy(false);
    }
  }, []);

  useEffect(() => {
    const interval = window.setInterval(() => void refresh(), 15_000);
    return () => window.clearInterval(interval);
  }, [refresh]);

  const issues = operationalIssues(snapshot);
  return <section aria-busy={busy} className="operations-health">
    <header className="offline-admin__hero bg-white rounded-16 p-24">
      <div><span className="font-12 text-gray-500 text-uppercase">Exploitation sécurisée</span><h1 className="font-24 font-weight-bold mb-0">État de la plateforme</h1><p className="font-13 text-gray-500 mt-8 mb-0">Agrégats techniques uniquement · actualisation automatique toutes les 15 secondes.</p></div>
      <div className="operations-health__hero-actions"><StatusBadge status={snapshot.status} /><button className="btn btn-outline-primary" disabled={busy} onClick={() => void refresh()} type="button"><Icon className={busy ? "is-spinning" : ""} name="refresh-2" size={18} /><span className="ml-6">Actualiser</span></button></div>
    </header>

    {error ? <div className="operations-health__notice is-danger mt-16" role="alert"><Icon name="shield-security" size={20} /><span>{error} La dernière mesure valide reste affichée.</span></div> : null}
    {issues.length ? <div className="operations-health__notice is-warning mt-16"><Icon name="message-notif" size={20} /><div><strong>{issues.length} point{issues.length > 1 ? "s" : ""} à traiter</strong><ul>{issues.map((issue) => <li key={issue}>{issue}</li>)}</ul></div></div> : <div className="operations-health__notice is-success mt-16"><Icon name="shield-tick" size={20} /><span>Aucun signal opérationnel anormal.</span></div>}

    <div className="offline-admin__stats mt-16">
      <Metric icon="document" label="Migration PostgreSQL" value={`v${snapshot.database.migration_version}`} />
      <Metric icon="send-2" label="Événements en attente" tone={snapshot.outbox.pending ? "warning" : "success"} value={formatCount(snapshot.outbox.pending)} />
      <Metric icon="shield-security" label="Échecs outbox" tone={snapshot.outbox.failed ? "danger" : "success"} value={formatCount(snapshot.outbox.failed)} />
      <Metric icon="search-status" label="Rapprochements à revoir" tone={snapshot.payments.reconciliations_requiring_review ? "warning" : "success"} value={formatCount(snapshot.payments.reconciliations_requiring_review)} />
    </div>

    <div className="operations-health__grid mt-16">
      <HealthPanel icon="document" title="PostgreSQL" status={snapshot.database.status}><HealthRow label="Taille" value={formatBytes(snapshot.database.size_bytes)} /><HealthRow label="Latence de mesure" value={`${snapshot.database.latency_ms} ms`} /><HealthRow label="Connexions ouvertes" value={`${snapshot.database.open_connections}`} /><HealthRow label="Utilisées / inactives" value={`${snapshot.database.in_use_connections} / ${snapshot.database.idle_connections}`} /></HealthPanel>
      <HealthPanel icon="repeat" title="Redis et diffusion" status={snapshot.redis.status}><HealthRow label="Latence" value={`${snapshot.redis.latency_ms} ms`} /><HealthRow label="Flux durable" value={`${formatCount(snapshot.redis.event_stream_length)} événement(s)`} /><HealthRow label="Contrat" value="Au moins une fois" /><HealthRow label="Déduplication" value="event_id côté consommateur" /></HealthPanel>
      <HealthPanel icon="send-2" title="Outbox PostgreSQL" status={snapshot.outbox.failed ? "attention" : "ready"}><HealthRow label="En attente" value={formatCount(snapshot.outbox.pending)} /><HealthRow label="Verrouillés" value={formatCount(snapshot.outbox.locked)} /><HealthRow label="Âge du plus ancien" value={formatDuration(snapshot.outbox.oldest_pending_seconds)} /><HealthRow label="Tentatives maximales" value={formatCount(snapshot.outbox.maximum_attempts)} /></HealthPanel>
      <HealthPanel icon="card" title="Paiements et contrôle" status={snapshot.payments.webhooks_failed || snapshot.payments.reconciliations_requiring_review ? "attention" : "ready"}><HealthRow label="Webhooks reçus" value={formatCount(snapshot.payments.webhooks_received)} /><HealthRow label="Webhooks en échec" value={formatCount(snapshot.payments.webhooks_failed)} /><HealthRow label="Rapprochements à revoir" value={formatCount(snapshot.payments.reconciliations_requiring_review)} /><HealthRow label="Reversements demandés" value={formatCount(snapshot.payments.payouts_requested)} /></HealthPanel>
    </div>

    <footer className="operations-health__footer bg-white rounded-16 p-16 mt-16"><Icon name="clock-1" size={18} /><span>Dernière mesure : {new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "medium" }).format(new Date(snapshot.generated_at))}</span><span>·</span><span>{formatCount(snapshot.maintenance.expired_idempotency_keys)} clé(s) d’idempotence expirée(s) à nettoyer</span></footer>
  </section>;
}

function StatusBadge({ status }: { status: OperationalHealth["status"] }) { const labels = { healthy: "Opérationnel", attention: "Attention requise", degraded: "Dégradé" }; return <span className={`operations-health__status is-${status}`}><span />{labels[status]}</span>; }
function Metric({ icon, label, value, tone = "primary" }: { icon: IconName; label: string; value: string; tone?: string }) { return <article className="offline-admin__stat bg-white rounded-16 p-16"><span className={`offline-admin__stat-icon is-${tone}`}><Icon name={icon} size={21} /></span><span>{label}</span><strong>{value}</strong></article>; }
function HealthPanel({ icon, title, status, children }: { icon: IconName; title: string; status: string; children: React.ReactNode }) { return <article className="operations-health__panel bg-white rounded-16 p-20"><header><span className="operations-health__panel-icon"><Icon name={icon} size={21} /></span><h2>{title}</h2><span className={`operations-health__dot is-${status}`} aria-label={`Statut ${status}`} /></header><dl>{children}</dl></article>; }
function HealthRow({ label, value }: { label: string; value: string }) { return <div><dt>{label}</dt><dd>{value}</dd></div>; }
function operationalIssues(snapshot: OperationalHealth) { const issues: string[] = []; if (snapshot.redis.status !== "ready") issues.push("Redis ne répond pas dans son état nominal."); if (snapshot.outbox.failed) issues.push(`${snapshot.outbox.failed} événement(s) outbox ont atteint l’échec terminal.`); if (snapshot.outbox.oldest_pending_seconds > 300) issues.push(`Le plus ancien événement attend depuis ${formatDuration(snapshot.outbox.oldest_pending_seconds)}.`); if (snapshot.payments.webhooks_failed) issues.push(`${snapshot.payments.webhooks_failed} webhook(s) de paiement sont en échec.`); if (snapshot.payments.reconciliations_requiring_review) issues.push(`${snapshot.payments.reconciliations_requiring_review} rapprochement(s) nécessitent une revue humaine.`); if (snapshot.maintenance.expired_idempotency_keys) issues.push(`${snapshot.maintenance.expired_idempotency_keys} clé(s) d’idempotence expirée(s) peuvent être purgées.`); return issues; }
function formatCount(value: number) { return new Intl.NumberFormat("fr-FR").format(value); }
function formatBytes(value: number) { if (value < 1024) return `${value} o`; const units = ["Ko", "Mo", "Go", "To"]; let amount = value / 1024, index = 0; while (amount >= 1024 && index < units.length - 1) { amount /= 1024; index += 1; } return `${amount.toLocaleString("fr-FR", { maximumFractionDigits: 1 })} ${units[index]}`; }
function formatDuration(seconds: number) { if (seconds < 60) return `${seconds} s`; if (seconds < 3600) return `${Math.floor(seconds / 60)} min`; if (seconds < 86400) return `${Math.floor(seconds / 3600)} h`; return `${Math.floor(seconds / 86400)} j`; }
