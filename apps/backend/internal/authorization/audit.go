package authorization

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type ParityCount struct {
	Source     int64 `json:"source"`
	Target     int64 `json:"target"`
	Mismatches int64 `json:"mismatches"`
}

type AuditReport struct {
	SchemaVersion  int         `json:"schema_version"`
	GeneratedAt    time.Time   `json:"generated_at"`
	Operations     int         `json:"operations"`
	Public         int         `json:"public_operations"`
	Anonymous      int         `json:"anonymous_challenge_operations"`
	Protected      int         `json:"protected_operations"`
	Administrators int         `json:"administrator_operations"`
	CSRF           int         `json:"csrf_protected_operations"`
	ResourceGuards int         `json:"resource_guarded_operations"`
	Permissions    []string    `json:"required_permissions"`
	Missing        []string    `json:"missing_permissions"`
	Sections       ParityCount `json:"permission_definitions"`
	Grants         ParityCount `json:"role_permission_grants"`
	Roles          ParityCount `json:"roles"`
	Policies       []Policy    `json:"policies"`
}

func Audit(ctx context.Context, pool *pgxpool.Pool, policies []Policy, now time.Time) (AuditReport, error) {
	report := AuditReport{SchemaVersion: 1, GeneratedAt: now.UTC(), Operations: len(policies), Policies: policies}
	permissionSet := map[string]struct{}{}
	for _, policy := range policies {
		if policy.Session {
			report.Protected++
		} else if policy.Access == AccessAnonymous {
			report.Anonymous++
		} else {
			report.Public++
		}
		if policy.Administrator {
			report.Administrators++
		}
		if policy.CSRF {
			report.CSRF++
		}
		if policy.ResourceGuard != "" {
			report.ResourceGuards++
		}
		if policy.Permission != "" {
			permissionSet[policy.Permission] = struct{}{}
		}
	}
	for permission := range permissionSet {
		report.Permissions = append(report.Permissions, permission)
	}
	sort.Strings(report.Permissions)

	if err := pool.QueryRow(ctx, `SELECT
  (SELECT count(*) FROM migration.active_source_rows WHERE table_name='sections'),
  (SELECT count(*) FROM identity.permissions),
  (SELECT count(*) FROM migration.active_source_rows source
   FULL JOIN identity.permissions target ON target.legacy_id=(source.payload->>'id')::bigint
   WHERE source.table_name='sections' AND (
     target.id IS NULL OR target.code::text<>source.payload->>'name'
     OR target.caption<>source.payload->>'caption'
     OR target.audience<>CASE WHEN source.payload->>'type'='admin' THEN 'admin' ELSE 'panel' END
   )),
  (SELECT count(*) FROM migration.active_source_rows WHERE table_name='permissions'),
  (SELECT count(*) FROM identity.role_permissions WHERE legacy_id>0),
  (SELECT count(*) FROM migration.active_source_rows source
   FULL JOIN identity.role_permissions target ON target.legacy_id=(source.payload->>'id')::bigint
   LEFT JOIN identity.roles role ON role.id=target.role_id
   LEFT JOIN identity.permissions permission ON permission.id=target.permission_id
   WHERE source.table_name='permissions' AND (
     target.id IS NULL OR role.legacy_id<>(source.payload->>'role_id')::bigint
     OR permission.legacy_id<>(source.payload->>'section_id')::bigint
     OR target.allowed<>((source.payload->>'allow')::int=1)
   )),
  (SELECT count(*) FROM migration.active_source_rows WHERE table_name='roles'),
  (SELECT count(*) FROM identity.roles WHERE legacy_id>0),
  (SELECT count(*) FROM migration.active_source_rows source
   FULL JOIN identity.roles target ON target.legacy_id=(source.payload->>'id')::bigint
   WHERE source.table_name='roles' AND (
     target.id IS NULL OR target.code::text<>source.payload->>'name'
     OR target.is_administrator<>((source.payload->>'is_admin')::int=1)
   ))`).Scan(
		&report.Sections.Source, &report.Sections.Target, &report.Sections.Mismatches,
		&report.Grants.Source, &report.Grants.Target, &report.Grants.Mismatches,
		&report.Roles.Source, &report.Roles.Target, &report.Roles.Mismatches,
	); err != nil {
		return AuditReport{}, fmt.Errorf("audit imported authorization parity: %w", err)
	}

	for _, permission := range report.Permissions {
		var exists bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM identity.permissions WHERE code=$1)`, permission).Scan(&exists); err != nil {
			return AuditReport{}, fmt.Errorf("audit permission %s: %w", permission, err)
		}
		if !exists {
			report.Missing = append(report.Missing, permission)
		}
	}
	return report, nil
}

func (report AuditReport) Validate() error {
	if report.Operations == 0 || report.Protected == 0 {
		return fmt.Errorf("authorization matrix is empty")
	}
	if report.Public+report.Anonymous+report.Protected != report.Operations {
		return fmt.Errorf("authorization operation totals are inconsistent")
	}
	if len(report.Missing) > 0 {
		return fmt.Errorf("missing imported permissions: %v", report.Missing)
	}
	for name, parity := range map[string]ParityCount{"permissions": report.Sections, "grants": report.Grants, "roles": report.Roles} {
		if parity.Source == 0 || parity.Source != parity.Target || parity.Mismatches != 0 {
			return fmt.Errorf("%s parity failed: source=%d target=%d mismatches=%d", name, parity.Source, parity.Target, parity.Mismatches)
		}
	}
	return nil
}
