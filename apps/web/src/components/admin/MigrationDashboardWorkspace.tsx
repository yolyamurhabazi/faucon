"use client";

import type { CSSProperties } from "react";
import { useCallback, useEffect, useState } from "react";

import { Icon, type IconName } from "@/components/theme/Icon";
import type { MigrationDashboardSnapshot, MigrationDomainProgress, MigrationMilestone, MigrationSurfaceProgress } from "@/lib/migration-dashboard-types";

import styles from "./MigrationDashboardWorkspace.module.css";

interface Envelope { success?: boolean; data?: MigrationDashboardSnapshot; error?: { message?: string }; }

const surfaceLabels: Record<MigrationSurfaceProgress["surface"], string> = { public: "Pages publiques", panel: "Panel utilisateur", admin: "Administration Laravel", api: "Ancienne API Laravel" };

export function MigrationDashboardWorkspace({ initial }: { initial: MigrationDashboardSnapshot }) {
  const [snapshot, setSnapshot] = useState(initial);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const refresh = useCallback(async () => {
    if (document.visibilityState !== "visible") return;
    setBusy(true);
    try {
      const response = await fetch("/api/v3/admin/migration-status", { credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json" } });
      const payload = await response.json() as Envelope;
      if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Le suivi de migration est indisponible.");
      setSnapshot(payload.data);
      setError("");
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "Le suivi de migration est indisponible.");
    } finally { setBusy(false); }
  }, []);

  useEffect(() => {
    const interval = window.setInterval(() => void refresh(), 10_000);
    return () => window.clearInterval(interval);
  }, [refresh]);

  const launchSurfaces = snapshot.launch.surfaces.filter((surface) => surface.launch_scope);
  const excludedSurfaces = snapshot.launch.surfaces.filter((surface) => !surface.launch_scope);

  return <section aria-busy={busy} className={styles.dashboard}>
    <header className={styles.hero}>
      <div className={styles.heroCopy}>
        <span className={styles.eyebrow}><Icon name="status-up" size={17} /> Migration hybride · mesure réelle du dépôt</span>
        <h1>Tableau de bord de migration</h1>
        <p>Seules les pages publiques et le panel utilisateur entrent dans l’objectif. L’administration reste sous Laravel.</p>
        <div className={styles.repositoryLine}><span>Branche <strong>{snapshot.repository.branch}</strong></span><span>Commit <code>{snapshot.repository.head}</code></span><span>{formatCount(snapshot.repository.commits_ahead)} commit(s) depuis {snapshot.repository.base}</span></div>
      </div>
      <div className={styles.heroProgress}>
        <div className={styles.progressRing} style={{ "--progress": `${snapshot.launch.percent * 3.6}deg` } as CSSProperties}><strong>{formatPercent(snapshot.launch.percent)}</strong><span>hors admin</span></div>
        <button className="btn btn-primary" disabled={busy} onClick={() => void refresh()} type="button"><Icon className={busy ? "is-spinning" : ""} name="refresh-2" size={18} /><span className="ml-6">Actualiser</span></button>
      </div>
    </header>

    {error ? <div className={`${styles.notice} ${styles.danger}`} role="alert"><Icon name="danger" size={20} /><span>{error} La dernière mesure valide reste affichée.</span></div> : null}
    {snapshot.warnings.length ? <div className={`${styles.notice} ${styles.warning}`}><Icon name="message-notif" size={20} /><div><strong>{snapshot.warnings.length} point(s) de vigilance</strong><ul>{snapshot.warnings.map((warning) => <li key={warning}>{warning}</li>)}</ul></div></div> : null}

    <div className={styles.metrics}>
      <Metric icon="task-square" label="Routes GET natives" value={`${formatCount(snapshot.launch.native_routes)} / ${formatCount(snapshot.launch.total_routes)}`} detail={`${formatCount(snapshot.launch.remaining_routes)} restantes · mutations suivies par OpenAPI`} />
      <Metric icon="document" label="Fichiers touchés" value={`${formatCount(snapshot.repository.changed_since_base)} / ${formatCount(snapshot.repository.tracked_files)}`} detail="depuis la branche master" />
      <Metric icon="category-2" label="Contrôleurs à traiter" value={formatCount(snapshot.source_controllers.with_remaining_routes)} detail={`${formatCount(snapshot.source_controllers.fully_covered)} entièrement couverts`} />
      <Metric icon="shield-tick" label="Administration conservée" value={formatCount(snapshot.launch.admin_routes_kept_in_laravel)} detail="routes hors objectif" tone="neutral" />
    </div>

    <div className={styles.primaryGrid}>
      <Panel title="Progression par surface" icon="status-up" subtitle="Calculée depuis l’export réel du routeur Laravel et le build Next">
        <div className={styles.surfaceList}>{launchSurfaces.map((surface) => <SurfaceRow key={surface.surface} surface={surface} />)}</div>
        <div className={styles.excluded}>{excludedSurfaces.map((surface) => <div key={surface.surface}><span>{surfaceLabels[surface.surface]}</span><strong>{surface.surface === "admin" ? `${surface.total} conservées` : `${surface.remaining} à retirer`}</strong></div>)}</div>
      </Panel>

      <Panel title="Fichiers et technologies" icon="folder-open" subtitle="Volumes réels actuellement suivis par Git">
        <div className={styles.techGrid}>
          <SmallMetric label="Modules Go" value={snapshot.implementation.go_modules} />
          <SmallMetric label="Fichiers Go" value={snapshot.implementation.go_files} />
          <SmallMetric label="Sources Next" value={snapshot.implementation.next_source_files} />
          <SmallMetric label="Sources Rust" value={snapshot.implementation.rust_files} />
          <SmallMetric label="Migrations SQL" value={snapshot.implementation.postgres_migrations} />
          <SmallMetric label="Opérations API" value={snapshot.implementation.openapi_operations} />
          <SmallMetric label="Pages Next" value={snapshot.implementation.next_pages} />
          <SmallMetric label="Preuves" value={snapshot.implementation.proof_scripts} />
        </div>
      </Panel>
    </div>

    <section className={styles.authority} aria-label="Architecture d’autorité">
      <div><Icon name="shield-tick" size={23} /><span><strong>Autorité d’écriture unique</strong><small>Pas de double écriture ni de synchronisation bidirectionnelle</small></span></div>
      <ol>
        <li><b>Administration</b><span>Laravel</span></li>
        <li><b>Public + panel</b><span>Next.js</span></li>
        <li><b>Métier</b><span>Go</span></li>
        <li><b>Données</b><span>PostgreSQL</span></li>
        <li><b>Cache / jobs</b><span>Redis</span></li>
        <li><b>Médias</b><span>Rust</span></li>
      </ol>
    </section>

    <Panel title="Progression par domaine" icon="hierarchy" subtitle={snapshot.route_matrix.note}>
      {snapshot.route_matrix.domains.length ? <div className={styles.domainTable} role="table" aria-label="Progression des domaines">
        <div className={styles.domainHead} role="row"><span>Domaine</span><span>Priorité / risque</span><span>Couverture GET</span><span>Restant</span></div>
        {snapshot.route_matrix.domains.map((domain) => <DomainRow domain={domain} key={domain.key} />)}
      </div> : <div className={styles.empty}><Icon name="hierarchy" size={34} /><span>La matrice sera affichée après le prochain audit.</span></div>}
    </Panel>

    <Panel title="Jalons de lancement" icon="flag" subtitle="Chaque jalon est calculé depuis un inventaire, un build ou une preuve vérifiable">
      <div className={styles.milestones}>{snapshot.route_matrix.milestones.map((milestone) => <MilestoneRow key={milestone.key} milestone={milestone} />)}</div>
    </Panel>

    <Panel title="Fichiers modifiés par zone" icon="document" subtitle="Le nombre restant est suivi par les routes, pas inventé à partir des fichiers">
      <div className={styles.areaGrid}>{snapshot.changed_areas.map((area) => {
        const areaPercent = area.total ? Math.round((area.changed / area.total) * 1000) / 10 : 0;
        return <article className={styles.areaCard} key={area.key}><div><strong>{area.label}</strong><span>{formatCount(area.changed)} modifié(s) sur {formatCount(area.total)}</span></div><div className={styles.track}><span style={{ width: `${Math.min(100, areaPercent)}%` }} /></div><b>{formatPercent(areaPercent)}</b></article>;
      })}</div>
    </Panel>

    <div className={styles.secondaryGrid}>
      <Panel title="Vérifications" icon="shield-security" subtitle={snapshot.verification.generated_at ? `Dernière exécution ${formatDate(snapshot.verification.generated_at)}` : "Aucune exécution enregistrée"}>
        {snapshot.verification.checks.length ? <div className={styles.checkList}>{snapshot.verification.checks.map((check) => <div key={check.name}><span className={`${styles.checkDot} ${styles[check.status]}`} /><div><strong>{check.name}</strong><small>{check.detail || statusLabel(check.status)}{check.duration_seconds ? ` · ${check.duration_seconds.toFixed(1)} s` : ""}</small></div></div>)}</div> : <div className={styles.empty}><Icon name="task-square" size={34} /><span>La prochaine vérification automatisée alimentera cette section.</span></div>}
        <div className={styles.rustProof}><Icon name={snapshot.rust_proof.passed ? "tick-circle" : "danger"} size={19} /><span>Rust médias : <strong>{snapshot.rust_proof.passed ? "preuve scellée" : "preuve absente"}</strong> · {snapshot.rust_proof.unit_tests} tests · {snapshot.rust_proof.assertions} assertions</span></div>
      </Panel>

      <Panel title="Travail en cours" icon="edit-2" subtitle={`${snapshot.repository.dirty_tracked_files} suivi(s) modifié(s) · ${snapshot.repository.untracked_files} non suivi(s)`}>
        {snapshot.repository.working_tree_files.length ? <ul className={styles.fileList}>{snapshot.repository.working_tree_files.map((file) => <li key={file}><code>{file}</code></li>)}</ul> : <div className={styles.empty}><Icon name="tick-circle" size={34} /><span>L’arbre de travail est propre.</span></div>}
      </Panel>
    </div>

    <Panel title="Historique réel" icon="clock-1" subtitle="Derniers commits de la branche de migration">
      <ol className={styles.timeline}>{snapshot.recent_commits.map((commit) => <li key={commit.hash}><code>{commit.hash}</code><span><strong>{commit.subject}</strong><small>{formatDate(commit.date)}</small></span></li>)}</ol>
    </Panel>

    <footer className={styles.footer}><Icon name="repeat" size={17} /><span>Actualisation automatique toutes les 10 secondes lorsque cet onglet est visible.</span><span>Mesure : {formatDate(snapshot.generated_at)}</span><span>Audit des routes : {snapshot.route_audit_generated_at ? formatDate(snapshot.route_audit_generated_at) : "indisponible"}</span></footer>
  </section>;
}

function Panel({ title, subtitle, icon, children }: { title: string; subtitle: string; icon: IconName; children: React.ReactNode }) {
  return <article className={styles.panel}><header><span><Icon name={icon} size={21} /></span><div><h2>{title}</h2><p>{subtitle}</p></div></header>{children}</article>;
}

function Metric({ icon, label, value, detail, tone = "primary" }: { icon: IconName; label: string; value: string; detail: string; tone?: "primary" | "neutral" }) {
  return <article className={`${styles.metric} ${tone === "neutral" ? styles.neutral : ""}`}><span><Icon name={icon} size={21} /></span><div><small>{label}</small><strong>{value}</strong><p>{detail}</p></div></article>;
}

function SmallMetric({ label, value }: { label: string; value: number }) { return <div><span>{label}</span><strong>{formatCount(value)}</strong></div>; }

function SurfaceRow({ surface }: { surface: MigrationSurfaceProgress }) {
  return <div className={styles.surface}><div><strong>{surfaceLabels[surface.surface]}</strong><span>{formatCount(surface.native)} migrées · {formatCount(surface.remaining)} restantes</span></div><b>{formatPercent(surface.percent)}</b><div className={styles.track}><span style={{ width: `${Math.min(100, surface.percent)}%` }} /></div></div>;
}

function DomainRow({ domain }: { domain: MigrationDomainProgress }) {
  return <article className={styles.domainRow} role="row">
    <div role="cell"><strong>{domain.label}</strong><small><code>{domain.key}</code> · Next.js + Go · PostgreSQL</small></div>
    <div role="cell"><span className={styles.priority}>P{domain.priority}</span><span className={`${styles.risk} ${styles[`risk_${domain.risk}`]}`}>{riskLabel(domain.risk)}</span></div>
    <div role="cell"><span><b>{formatCount(domain.native)}</b> / {formatCount(domain.total)}</span><div className={styles.track}><span style={{ width: `${Math.min(100, domain.percent)}%` }} /></div><small>{formatPercent(domain.percent)}</small></div>
    <strong role="cell">{formatCount(domain.remaining)}</strong>
  </article>;
}

function MilestoneRow({ milestone }: { milestone: MigrationMilestone }) {
  return <article className={styles.milestone}>
    <span className={`${styles.milestoneIcon} ${styles[`milestone_${milestone.status}`]}`}><Icon name={milestone.status === "completed" ? "tick-circle" : milestone.status === "in_progress" ? "status-up" : "clock-1"} size={19} /></span>
    <div><strong>{milestone.label}</strong><small>{formatCount(milestone.completed)} / {formatCount(milestone.total)} · {milestone.evidence.join(" · ")}</small><div className={styles.track}><span style={{ width: `${Math.min(100, milestone.percent)}%` }} /></div></div>
    <b>{formatPercent(milestone.percent)}</b>
  </article>;
}

function formatCount(value: number) { return new Intl.NumberFormat("fr-FR").format(value); }
function formatPercent(value: number) { return `${new Intl.NumberFormat("fr-FR", { maximumFractionDigits: 1 }).format(value)} %`; }
function formatDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short" }).format(new Date(value)); }
function statusLabel(status: MigrationVerificationStatus) { return ({ passed: "Réussi", failed: "Échec", unavailable: "Indisponible", not_run: "Non exécuté" } satisfies Record<MigrationVerificationStatus, string>)[status]; }
function riskLabel(risk: MigrationDomainProgress["risk"]) { return ({ critical: "Critique", high: "Élevé", medium: "Moyen", low: "Faible" } satisfies Record<MigrationDomainProgress["risk"], string>)[risk]; }
type MigrationVerificationStatus = MigrationDashboardSnapshot["verification"]["checks"][number]["status"];
