import "server-only";

import { execFileSync } from "node:child_process";
import { existsSync, readFileSync, readdirSync } from "node:fs";
import path from "node:path";

import type { MigrationDashboardSnapshot, MigrationDomainProgress, MigrationMilestone, MigrationSurfaceProgress, MigrationVerification } from "@/lib/migration-dashboard-types";

interface AuditSurface {
  surface: MigrationSurfaceProgress["surface"];
  total: number;
  native_next: number;
  legacy_fallback: number;
  coverage_percent: number;
}

interface AuditRoute { surface: string; controller: string; }

interface RouteAudit {
  generated_at?: string;
  source: { next_pages: number; next_redirects: number };
  surfaces: AuditSurface[];
  native_routes: AuditRoute[];
  fallback_routes: AuditRoute[];
}

interface RustProof {
  generated_at?: string;
  passed?: boolean;
  evidence?: { rust_unit_tests?: number };
  assertions?: Record<string, boolean>;
}

interface RouteMatrixReport {
  generated_at?: string;
  measurement?: { name?: string; note?: string; total?: number; native?: number; remaining?: number };
  authority?: MigrationDashboardSnapshot["route_matrix"]["authority"];
  domains?: MigrationDomainProgress[];
  milestones?: MigrationMilestone[];
}

const workspaceRoot = findWorkspaceRoot();
const baseBranch = process.env.LMS_MIGRATION_BASE_BRANCH?.trim() || "master";

export function getMigrationDashboardSnapshot(): MigrationDashboardSnapshot {
  const warnings: string[] = [];
  const audit = readRouteAudit(warnings);
  const tracked = gitList(["ls-files", "-z"]);
  const changedAtHead = gitList(["diff", "--name-only", "-z", `${baseBranch}...HEAD`]);
  const changedInWorktree = gitList(["diff", "--name-only", "-z"]);
  const statusLines = git(["status", "--porcelain=v1"]).split(/\r?\n/).filter(Boolean);
  const untracked = statusLines.filter((line) => line.startsWith("?? ")).map((line) => line.slice(3));
  const dirtyTracked = statusLines.filter((line) => !line.startsWith("?? ")).map((line) => line.slice(3));
  const touched = new Set([...changedAtHead, ...changedInWorktree, ...untracked]);
  const touchedTracked = new Set([...changedAtHead, ...changedInWorktree]);
  const surfaces = audit.surfaces.map((surface) => ({
    surface: surface.surface,
    total: surface.total,
    native: surface.native_next,
    remaining: surface.legacy_fallback,
    percent: surface.coverage_percent,
    launch_scope: surface.surface === "public" || surface.surface === "panel",
  }));
  const launchSurfaces = surfaces.filter((surface) => surface.launch_scope);
  const launchTotal = sum(launchSurfaces.map((surface) => surface.total));
  const launchNative = sum(launchSurfaces.map((surface) => surface.native));
  const launchRemaining = sum(launchSurfaces.map((surface) => surface.remaining));
  const admin = surfaces.find((surface) => surface.surface === "admin");
  const legacyAPI = surfaces.find((surface) => surface.surface === "api");

  const scopedRoutes = [...audit.native_routes, ...audit.fallback_routes].filter((route) => route.surface === "public" || route.surface === "panel");
  const nativeControllers = controllerSet(audit.native_routes.filter((route) => route.surface === "public" || route.surface === "panel"));
  const fallbackControllers = controllerSet(audit.fallback_routes.filter((route) => route.surface === "public" || route.surface === "panel"));
  const allControllers = controllerSet(scopedRoutes);
  const partialControllers = [...nativeControllers].filter((controller) => fallbackControllers.has(controller)).length;
  const fullyCoveredControllers = [...nativeControllers].filter((controller) => !fallbackControllers.has(controller)).length;

  const verification = readJSON<MigrationVerification>(path.join(workspaceRoot, "storage/app/migration-verification.json")) ?? { generated_at: null, checks: [] };
  const rustProof = readJSON<RustProof>(path.join(workspaceRoot, "docs/migration-v3/reports/media-pipeline-v3.json"));
  const routeMatrix = readRouteMatrix();
  const openAPI = readText("apps/backend/api/openapi.v3.json");
  const recentCommits = git(["log", "-12", "--format=%h%x1f%aI%x1f%s"]).split(/\r?\n/).filter(Boolean).map((line) => {
    const [hash = "", date = "", subject = ""] = line.split("\u001f");
    return { hash, date, subject };
  });

  if (statusLines.length) warnings.push(`${statusLines.length} fichier(s) non validé(s) sont présents dans l’arbre de travail.`);
  if (!verification.generated_at) warnings.push("Aucune exécution de vérification enregistrée pour ce tableau de bord.");
  if (!rustProof?.passed) warnings.push("La preuve du pipeline Rust est absente ou non validée.");
  if (!routeMatrix?.generated_at) warnings.push("La matrice des domaines et autorités n’a pas encore été générée.");
  if (routeMatrix?.measurement?.total !== undefined && routeMatrix.measurement.total !== launchTotal) warnings.push("La matrice des domaines ne correspond pas au dernier audit des routes.");

  return {
    generated_at: new Date().toISOString(),
    route_audit_generated_at: audit.generated_at ?? null,
    repository: {
      branch: git(["branch", "--show-current"]) || "inconnue",
      head: git(["rev-parse", "--short", "HEAD"]) || "inconnu",
      base: baseBranch,
      commits_ahead: numberFromGit(["rev-list", "--count", `${baseBranch}..HEAD`]),
      tracked_files: tracked.length,
      changed_since_base: touched.size,
      untouched_since_base: Math.max(0, tracked.length - touchedTracked.size),
      dirty_tracked_files: dirtyTracked.length,
      untracked_files: untracked.length,
      working_tree_files: [...new Set([...dirtyTracked, ...untracked])].slice(0, 30),
    },
    launch: {
      strategy: "hybrid",
      laravel_scope: "administration_only",
      total_routes: launchTotal,
      native_routes: launchNative,
      remaining_routes: launchRemaining,
      percent: percent(launchNative, launchTotal),
      surfaces,
      legacy_api_routes_to_retire: legacyAPI?.remaining ?? 0,
      admin_routes_kept_in_laravel: admin?.total ?? 0,
    },
    source_controllers: {
      total: allControllers.size,
      fully_covered: fullyCoveredControllers,
      partial: partialControllers,
      with_remaining_routes: fallbackControllers.size,
    },
    route_matrix: {
      generated_at: routeMatrix?.generated_at ?? null,
      measurement: routeMatrix?.measurement?.name ?? "structural_get_routes",
      note: routeMatrix?.measurement?.note ?? "Navigation GET ; les mutations sont mesurées par OpenAPI et les preuves de workflow.",
      domains: routeMatrix?.domains ?? [],
      milestones: routeMatrix?.milestones ?? [],
      authority: routeMatrix?.authority ?? {
        invariant: "one_write_authority_per_domain",
        administration_ui: "laravel",
        public_and_panel_ui: "nextjs",
        business_api: "go",
        primary_database: "postgresql",
        cache_queues_locks: "redis",
        media_compute: "rust",
        mysql_role: "legacy_read_source_during_transition",
        bidirectional_sync: false,
        dual_writes: false,
      },
    },
    implementation: {
      go_modules: directoryCount("apps/backend/internal"),
      go_files: tracked.filter((file) => file.startsWith("apps/backend/") && file.endsWith(".go")).length,
      next_source_files: tracked.filter((file) => file.startsWith("apps/web/src/") && /\.(ts|tsx)$/.test(file)).length,
      rust_files: tracked.filter((file) => file.startsWith("apps/media/src/") && file.endsWith(".rs")).length,
      laravel_files: tracked.filter((file) => (file.startsWith("app/") || file.startsWith("resources/views/")) && /\.(php|blade\.php)$/.test(file)).length,
      postgres_migrations: tracked.filter((file) => file.startsWith("apps/backend/internal/platform/database/migrations/") && file.endsWith(".sql")).length,
      openapi_operations: (openAPI.match(/"(?:get|post|put|patch|delete)"\s*:/g) ?? []).length,
      proof_scripts: tracked.filter((file) => file.startsWith("scripts/platform/prove-") && file.endsWith(".ps1")).length,
      sealed_reports: tracked.filter((file) => file.startsWith("docs/migration-v3/reports/") && file.endsWith(".json")).length,
      next_pages: audit.source.next_pages,
      next_redirects: audit.source.next_redirects,
    },
    changed_areas: [
      area("go", "Backend Go", tracked, touched, (file) => file.startsWith("apps/backend/") && file.endsWith(".go")),
      area("next", "Interface Next.js", tracked, touched, (file) => file.startsWith("apps/web/src/") && /\.(ts|tsx|css)$/.test(file)),
      area("rust", "Worker Rust", tracked, touched, (file) => file.startsWith("apps/media/") && /\.(rs|toml|lock)$/.test(file)),
      area("database", "Migrations PostgreSQL", tracked, touched, (file) => file.startsWith("apps/backend/internal/platform/database/migrations/") && file.endsWith(".sql")),
      area("proofs", "Preuves et rapports", tracked, touched, (file) => file.startsWith("scripts/platform/prove-") || file.startsWith("docs/migration-v3/reports/")),
      area("laravel", "Source Laravel conservée", tracked, touched, (file) => file.startsWith("app/") || file.startsWith("resources/views/")),
    ],
    verification,
    rust_proof: {
      passed: Boolean(rustProof?.passed),
      unit_tests: rustProof?.evidence?.rust_unit_tests ?? 0,
      assertions: rustProof?.assertions ? Object.keys(rustProof.assertions).length : 0,
      generated_at: rustProof?.generated_at ?? null,
    },
    recent_commits: recentCommits,
    warnings,
  };
}

function findWorkspaceRoot() {
  const candidates = [process.env.LMS_WORKSPACE_ROOT, path.resolve(process.cwd(), "../.."), process.cwd()].filter((value): value is string => Boolean(value));
  return candidates.find((candidate) => existsSync(path.join(candidate, "artisan"))) ?? path.resolve(process.cwd(), "../..");
}

function readRouteAudit(warnings: string[]): RouteAudit {
  const candidates = [
    path.join(workspaceRoot, "storage/app/route-migration-current-audit.json"),
    path.join(workspaceRoot, "docs/migration-v3/reports/route-migration-inventory.json"),
  ];
  for (const candidate of candidates) {
    const report = readJSON<RouteAudit>(candidate);
    if (report?.surfaces && report.native_routes && report.fallback_routes) return report;
  }
  warnings.push("Le rapport d’audit des routes est introuvable.");
  return { source: { next_pages: 0, next_redirects: 0 }, surfaces: [], native_routes: [], fallback_routes: [] };
}

function readRouteMatrix() {
  const candidates = [
    path.join(workspaceRoot, "storage/app/hybrid-route-matrix.json"),
    path.join(workspaceRoot, "docs/migration-v3/reports/hybrid-route-matrix.json"),
  ];
  for (const candidate of candidates) {
    const report = readJSON<RouteMatrixReport>(candidate);
    if (report?.domains && report.milestones && report.authority) return report;
  }
  return null;
}

function git(args: string[]) {
  try { return execFileSync("git", args, { cwd: workspaceRoot, encoding: "utf8", windowsHide: true, stdio: ["ignore", "pipe", "ignore"] }).trim(); }
  catch { return ""; }
}

function gitList(args: string[]) { return git(args).split("\0").filter(Boolean); }
function numberFromGit(args: string[]) { const value = Number(git(args)); return Number.isFinite(value) ? value : 0; }
function readText(relative: string) { try { return readFileSync(path.join(/* turbopackIgnore: true */ workspaceRoot, relative), "utf8"); } catch { return ""; } }
function readJSON<T>(file: string): T | null { try { return JSON.parse(readFileSync(/* turbopackIgnore: true */ file, "utf8")) as T; } catch { return null; } }
function directoryCount(relative: string) { try { return readdirSync(path.join(/* turbopackIgnore: true */ workspaceRoot, relative), { withFileTypes: true }).filter((entry) => entry.isDirectory()).length; } catch { return 0; } }
function sum(values: number[]) { return values.reduce((total, value) => total + value, 0); }
function percent(value: number, total: number) { return total > 0 ? Math.round((value / total) * 10_000) / 100 : 0; }
function controllerSet(routes: AuditRoute[]) { return new Set(routes.map((route) => route.controller.split("@")[0]).filter((controller) => controller.startsWith("App\\"))); }
function area(key: string, label: string, tracked: string[], touched: Set<string>, matches: (file: string) => boolean) {
  const files = tracked.filter(matches);
  return { key, label, changed: files.filter((file) => touched.has(file)).length, total: files.length };
}
