export interface MigrationSurfaceProgress {
  surface: "public" | "panel" | "admin" | "api";
  total: number;
  native: number;
  remaining: number;
  percent: number;
  launch_scope: boolean;
}

export interface MigrationVerification {
  generated_at: string | null;
  checks: Array<{ name: string; status: "passed" | "failed" | "unavailable" | "not_run"; duration_seconds?: number; detail?: string }>;
}

export interface MigrationDomainProgress {
  key: string;
  label: string;
  priority: number;
  risk: "critical" | "high" | "medium" | "low";
  target_runtime: "next_go" | "go_api";
  data_authority: "postgresql_via_go";
  total: number;
  native: number;
  remaining: number;
  percent: number;
  status: "completed" | "in_progress" | "planned";
}

export interface MigrationMilestone {
  key: string;
  label: string;
  status: "completed" | "in_progress" | "planned";
  completed: number;
  total: number;
  percent: number;
  evidence: string[];
}

export interface MigrationDashboardSnapshot {
  generated_at: string;
  route_audit_generated_at: string | null;
  repository: {
    branch: string;
    head: string;
    base: string;
    commits_ahead: number;
    tracked_files: number;
    changed_since_base: number;
    untouched_since_base: number;
    dirty_tracked_files: number;
    untracked_files: number;
    working_tree_files: string[];
  };
  launch: {
    strategy: "hybrid";
    laravel_scope: "administration_only";
    total_routes: number;
    native_routes: number;
    remaining_routes: number;
    percent: number;
    surfaces: MigrationSurfaceProgress[];
    legacy_api_routes_to_retire: number;
    admin_routes_kept_in_laravel: number;
  };
  source_controllers: {
    total: number;
    fully_covered: number;
    partial: number;
    with_remaining_routes: number;
  };
  route_matrix: {
    generated_at: string | null;
    measurement: string;
    note: string;
    domains: MigrationDomainProgress[];
    milestones: MigrationMilestone[];
    authority: {
      invariant: string;
      administration_ui: string;
      public_and_panel_ui: string;
      business_api: string;
      primary_database: string;
      cache_queues_locks: string;
      media_compute: string;
      mysql_role: string;
      bidirectional_sync: boolean;
      dual_writes: boolean;
    };
  };
  implementation: {
    go_modules: number;
    go_files: number;
    next_source_files: number;
    rust_files: number;
    laravel_files: number;
    postgres_migrations: number;
    openapi_operations: number;
    proof_scripts: number;
    sealed_reports: number;
    next_pages: number;
    next_redirects: number;
  };
  changed_areas: Array<{ key: string; label: string; changed: number; total: number }>;
  verification: MigrationVerification;
  rust_proof: { passed: boolean; unit_tests: number; assertions: number; generated_at: string | null };
  recent_commits: Array<{ hash: string; date: string; subject: string }>;
  warnings: string[];
}
