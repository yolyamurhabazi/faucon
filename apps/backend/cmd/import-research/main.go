package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"lms.local/platform/internal/platform/config"
)

type snapshot struct {
	SchemaVersion int                        `json:"schema_version"`
	Source        string                     `json:"source"`
	GeneratedAt   time.Time                  `json:"generated_at"`
	Counts        map[string]int             `json:"counts"`
	Data          map[string]json.RawMessage `json:"data"`
}

type importStep struct {
	source string
	target string
	query  string
}

func main() {
	snapshotPath := flag.String("snapshot", "", "path to the Laravel Research JSON snapshot")
	runID := flag.String("run", "", "loaded/reconciled migration run UUID used as the Research source")
	strictCounts := flag.Bool("strict-counts", true, "require exact source and target row counts")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if (*snapshotPath == "") == (*runID == "") {
		logger.Error("exactly one Research source is required: snapshot or migration run")
		os.Exit(2)
	}

	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	pool, err := pgxpool.New(ctx, cfg.PostgresURL)
	if err != nil {
		logger.Error("open PostgreSQL pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	var source snapshot
	if *snapshotPath != "" {
		contents, err := os.ReadFile(*snapshotPath)
		if err != nil {
			logger.Error("read research snapshot", "error", err)
			os.Exit(1)
		}
		if err := json.Unmarshal(contents, &source); err != nil {
			logger.Error("decode research snapshot", "error", err)
			os.Exit(1)
		}
		if (source.SchemaVersion != 1 && source.SchemaVersion != 2) || source.Source != "laravel-mysql" {
			logger.Error("unsupported research snapshot", "schema_version", source.SchemaVersion, "source", source.Source)
			os.Exit(1)
		}
	} else {
		var err error
		source, err = researchSnapshotFromRun(ctx, pool, strings.TrimSpace(*runID))
		if err != nil {
			logger.Error("build Research snapshot from migration run", "run_id", *runID, "error", err)
			os.Exit(1)
		}
	}

	if err := importSnapshot(ctx, pool, source, *strictCounts, logger); err != nil {
		logger.Error("import Research snapshot", "error", err)
		os.Exit(1)
	}

	logger.Info("Research snapshot imported",
		"generated_at", source.GeneratedAt,
		"schema_version", source.SchemaVersion,
		"tables", len(importSteps()),
	)
}

var stagedResearchTables = []string{
	"research_subjects", "research_subject_translations", "research_records",
	"research_record_translations", "research_record_subjects", "research_keywords",
	"research_contributors", "research_affiliations", "research_identifiers",
	"research_versions", "research_files", "research_relations", "research_references",
	"research_editorial_decisions", "research_metric_events", "research_metric_aggregates",
	"research_saved_searches", "research_recordables", "research_skill",
}

func researchSnapshotFromRun(ctx context.Context, pool *pgxpool.Pool, requestedRun string) (snapshot, error) {
	query := `SELECT id::text, generated_at FROM migration.runs WHERE status IN ('loaded', 'reconciled')`
	args := []any{}
	if requestedRun != "" {
		query += " AND id = $1::uuid"
		args = append(args, requestedRun)
	}
	query += " ORDER BY started_at DESC LIMIT 1"
	var runID string
	var generatedAt time.Time
	if err := pool.QueryRow(ctx, query, args...).Scan(&runID, &generatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return snapshot{}, errors.New("no loaded or reconciled migration run found")
		}
		return snapshot{}, err
	}

	var hasCurrentRows bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (
SELECT 1 FROM migration.current_rows WHERE run_id = $1::uuid
)`, runID).Scan(&hasCurrentRows); err != nil {
		return snapshot{}, err
	}
	load := func(table string) ([]map[string]any, error) {
		return stagedRows(ctx, pool, runID, table, hasCurrentRows)
	}

	data := make(map[string]json.RawMessage, len(stagedResearchTables)+5)
	counts := make(map[string]int, len(stagedResearchTables)+5)
	direct := make(map[string][]map[string]any, len(stagedResearchTables)+1)
	for _, table := range append(append([]string{}, stagedResearchTables...), "users") {
		rows, err := load(table)
		if err != nil {
			return snapshot{}, fmt.Errorf("read staged %s: %w", table, err)
		}
		direct[table] = rows
		encoded, _ := json.Marshal(rows)
		data[table] = encoded
		counts[table] = len(rows)
	}

	recordIDs := idSet(direct["research_records"], "id")
	comments, err := load("professional_comments")
	if err != nil {
		return snapshot{}, err
	}
	researchComments := make([]map[string]any, 0)
	for _, row := range comments {
		if stringValue(row["commentable_type"]) != `App\Models\ResearchRecord` || !recordIDs[stringValue(row["commentable_id"])] {
			continue
		}
		copy := cloneRow(row)
		copy["research_record_id"] = copy["commentable_id"]
		delete(copy, "commentable_type")
		delete(copy, "commentable_id")
		researchComments = append(researchComments, copy)
	}
	commentIDs := idSet(researchComments, "id")

	reactions, err := load("professional_reactions")
	if err != nil {
		return snapshot{}, err
	}
	researchReactions := make([]map[string]any, 0)
	for _, row := range reactions {
		typeName, targetID := stringValue(row["reactable_type"]), stringValue(row["reactable_id"])
		isRecord := typeName == `App\Models\ResearchRecord` && recordIDs[targetID]
		isComment := typeName == `App\Models\ProfessionalComment` && commentIDs[targetID]
		if !isRecord && !isComment {
			continue
		}
		copy := cloneRow(row)
		if isRecord {
			copy["research_record_id"] = copy["reactable_id"]
			copy["research_comment_id"] = nil
		} else {
			copy["research_record_id"] = nil
			copy["research_comment_id"] = copy["reactable_id"]
		}
		delete(copy, "reactable_type")
		delete(copy, "reactable_id")
		researchReactions = append(researchReactions, copy)
	}

	researchBookmarks, err := filteredPolymorphicRows(load, "professional_bookmarks", "bookmarkable_type", "bookmarkable_id", "research_record_id", recordIDs)
	if err != nil {
		return snapshot{}, err
	}
	researchReports, err := filteredPolymorphicRows(load, "professional_reports", "reportable_type", "reportable_id", "research_record_id", recordIDs)
	if err != nil {
		return snapshot{}, err
	}
	for name, rows := range map[string][]map[string]any{
		"research_comments": researchComments, "research_reactions": researchReactions,
		"research_bookmarks": researchBookmarks, "research_reports": researchReports,
	} {
		encoded, _ := json.Marshal(rows)
		data[name], counts[name] = encoded, len(rows)
	}
	return snapshot{SchemaVersion: 2, Source: "laravel-migration-current-state", GeneratedAt: generatedAt, Counts: counts, Data: data}, nil
}

func stagedRows(ctx context.Context, pool *pgxpool.Pool, runID, table string, current bool) ([]map[string]any, error) {
	query := `SELECT payload FROM migration.source_rows
WHERE run_id = $1::uuid AND table_name = $2 ORDER BY batch_number, row_number`
	if current {
		query = `SELECT payload FROM migration.active_source_rows
WHERE run_id = $1::uuid AND table_name = $2 ORDER BY source_key_sha256`
	}
	rows, err := pool.Query(ctx, query, runID, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]map[string]any, 0)
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		var row map[string]any
		if err := decoder.Decode(&row); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func idSet(rows []map[string]any, column string) map[string]bool {
	result := make(map[string]bool, len(rows))
	for _, row := range rows {
		result[stringValue(row[column])] = true
	}
	return result
}

func stringValue(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

func cloneRow(source map[string]any) map[string]any {
	copy := make(map[string]any, len(source)+2)
	for key, value := range source {
		copy[key] = value
	}
	return copy
}

func filteredPolymorphicRows(load func(string) ([]map[string]any, error), table, typeColumn, idColumn, targetColumn string, recordIDs map[string]bool) ([]map[string]any, error) {
	rows, err := load(table)
	if err != nil {
		return nil, err
	}
	result := make([]map[string]any, 0)
	for _, row := range rows {
		if stringValue(row[typeColumn]) != `App\Models\ResearchRecord` || !recordIDs[stringValue(row[idColumn])] {
			continue
		}
		copy := cloneRow(row)
		copy[targetColumn] = copy[idColumn]
		delete(copy, typeColumn)
		delete(copy, idColumn)
		result = append(result, copy)
	}
	return result, nil
}

func importSnapshot(ctx context.Context, pool *pgxpool.Pool, source snapshot, strictCounts bool, logger *slog.Logger) error {
	transaction, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return fmt.Errorf("begin import transaction: %w", err)
	}
	defer func() { _ = transaction.Rollback(context.Background()) }()

	if _, err := transaction.Exec(ctx, "SET LOCAL TIME ZONE 'UTC'"); err != nil {
		return fmt.Errorf("set import timezone: %w", err)
	}

	for _, step := range importSteps() {
		rows := source.Data[step.source]
		if len(rows) == 0 {
			rows = json.RawMessage("[]")
		}

		result, err := transaction.Exec(ctx, step.query, string(rows))
		if err != nil {
			return fmt.Errorf("import %s: %w", step.source, err)
		}
		logger.Info("Research table imported", "source", step.source, "target", step.target, "affected", result.RowsAffected())
	}

	if err := reconcileCounts(ctx, transaction, source.Counts, strictCounts); err != nil {
		return err
	}

	if err := transaction.Commit(ctx); err != nil {
		return fmt.Errorf("commit import transaction: %w", err)
	}

	return nil
}

func reconcileCounts(ctx context.Context, transaction pgx.Tx, sourceCounts map[string]int, strict bool) error {
	var differences []string
	for _, step := range importSteps() {
		if step.target == "" {
			continue
		}
		expected := sourceCounts[step.source]
		var actual int
		if err := transaction.QueryRow(ctx, "SELECT count(*) FROM "+step.target).Scan(&actual); err != nil {
			return fmt.Errorf("count %s: %w", step.target, err)
		}

		mismatch := actual < expected
		if strict {
			mismatch = actual != expected
		}
		if mismatch {
			differences = append(differences, fmt.Sprintf("%s source=%d target=%d", step.source, expected, actual))
		}
	}

	if len(differences) > 0 {
		sort.Strings(differences)
		return fmt.Errorf("research reconciliation failed: %w: %v", errors.New("row count mismatch"), differences)
	}
	return nil
}

func importSteps() []importStep {
	return []importStep{
		{
			source: "users",
			target: "identity.accounts",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(
        id bigint, full_name text, status text, created_at bigint,
        updated_at bigint, deleted_at bigint
    )
)
INSERT INTO identity.accounts (
    legacy_id, display_name, status, created_at, updated_at, deleted_at
)
SELECT
    id,
    COALESCE(NULLIF(full_name, ''), 'User ' || id::text),
    CASE WHEN status IN ('active', 'pending', 'inactive') THEN status ELSE 'inactive' END,
    COALESCE(to_timestamp(created_at), CURRENT_TIMESTAMP),
    COALESCE(to_timestamp(updated_at), to_timestamp(created_at), CURRENT_TIMESTAMP),
    CASE WHEN deleted_at IS NULL THEN NULL ELSE to_timestamp(deleted_at) END
FROM source
ON CONFLICT (legacy_id) DO UPDATE SET
    display_name = EXCLUDED.display_name,
    status = EXCLUDED.status,
    updated_at = EXCLUDED.updated_at,
    deleted_at = EXCLUDED.deleted_at`,
		},
		{
			source: "research_subjects",
			target: "research.subjects",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(
        id bigint, public_id uuid, parent_id bigint, slug text, synonyms text,
        active integer, created_at timestamptz, updated_at timestamptz
    )
)
INSERT INTO research.subjects (
    id, legacy_id, parent_id, slug, synonyms, active, created_at, updated_at
)
SELECT public_id, id, NULL, slug, NULLIF(synonyms, '')::jsonb, active <> 0,
       COALESCE(created_at, CURRENT_TIMESTAMP), COALESCE(updated_at, created_at, CURRENT_TIMESTAMP)
FROM source
ON CONFLICT (legacy_id) DO UPDATE SET
    slug = EXCLUDED.slug, synonyms = EXCLUDED.synonyms, active = EXCLUDED.active,
    updated_at = EXCLUDED.updated_at`,
		},
		{
			source: "research_subjects",
			target: "",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(id bigint, parent_id bigint)
)
UPDATE research.subjects child
SET parent_id = parent.id
FROM source
LEFT JOIN research.subjects parent ON parent.legacy_id = source.parent_id
WHERE child.legacy_id = source.id
  AND child.parent_id IS DISTINCT FROM parent.id`,
		},
		{
			source: "research_subject_translations",
			target: "research.subject_translations",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(
        id bigint, research_subject_id bigint, locale text, title text, description text
    )
)
INSERT INTO research.subject_translations (legacy_id, subject_id, locale, title, description)
SELECT source.id, subject.id, source.locale, source.title, source.description
FROM source JOIN research.subjects subject ON subject.legacy_id = source.research_subject_id
ON CONFLICT (legacy_id) DO UPDATE SET
    subject_id = EXCLUDED.subject_id, locale = EXCLUDED.locale,
    title = EXCLUDED.title, description = EXCLUDED.description`,
		},
		{
			source: "research_records",
			target: "research.records",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(
        id bigint, public_id uuid, owner_id bigint, slug text, type text,
        language text, status text, publication_claim text, access_level text,
        rights_confirmed integer, license_code text, license_url text,
        publication_date date, submitted_at timestamptz, published_at timestamptz,
        embargo_until timestamptz, journal_title text, volume text, issue text,
        page_range text, publisher text, edition text, institution text, degree text,
        conference_name text, country text, external_url text, metadata text,
        created_at timestamptz, updated_at timestamptz, deleted_at timestamptz
    )
)
INSERT INTO research.records (
    id, legacy_id, owner_id, slug, type, language, status, publication_claim,
    access_level, rights_confirmed, license_code, license_url, publication_date,
    submitted_at, published_at, embargo_until, journal_title, volume, issue,
    page_range, publisher, edition, institution, degree, conference_name, country,
    external_url, metadata, created_at, updated_at, deleted_at
)
SELECT source.public_id, source.id, account.id, source.slug, source.type,
       source.language, source.status, source.publication_claim, source.access_level,
       source.rights_confirmed <> 0, source.license_code, source.license_url,
       source.publication_date, source.submitted_at, source.published_at,
       source.embargo_until, source.journal_title, source.volume, source.issue,
       source.page_range, source.publisher, source.edition, source.institution,
       source.degree, source.conference_name, source.country, source.external_url,
       NULLIF(source.metadata, '')::jsonb,
       COALESCE(source.created_at, CURRENT_TIMESTAMP),
       COALESCE(source.updated_at, source.created_at, CURRENT_TIMESTAMP), source.deleted_at
FROM source JOIN identity.accounts account ON account.legacy_id = source.owner_id
ON CONFLICT (legacy_id) DO UPDATE SET
    owner_id = EXCLUDED.owner_id, slug = EXCLUDED.slug, type = EXCLUDED.type,
    language = EXCLUDED.language, status = EXCLUDED.status,
    publication_claim = EXCLUDED.publication_claim, access_level = EXCLUDED.access_level,
    rights_confirmed = EXCLUDED.rights_confirmed, license_code = EXCLUDED.license_code,
    license_url = EXCLUDED.license_url, publication_date = EXCLUDED.publication_date,
    submitted_at = EXCLUDED.submitted_at, published_at = EXCLUDED.published_at,
    embargo_until = EXCLUDED.embargo_until, journal_title = EXCLUDED.journal_title,
    volume = EXCLUDED.volume, issue = EXCLUDED.issue, page_range = EXCLUDED.page_range,
    publisher = EXCLUDED.publisher, edition = EXCLUDED.edition,
    institution = EXCLUDED.institution, degree = EXCLUDED.degree,
    conference_name = EXCLUDED.conference_name, country = EXCLUDED.country,
    external_url = EXCLUDED.external_url, metadata = EXCLUDED.metadata,
    updated_at = EXCLUDED.updated_at, deleted_at = EXCLUDED.deleted_at`,
		},
		{
			source: "research_record_translations",
			target: "research.record_translations",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(
        id bigint, research_record_id bigint, locale text, title text, abstract text,
        description text, methodology text, results text, limitations text, context text
    )
)
INSERT INTO research.record_translations (
    legacy_id, record_id, locale, title, abstract, description, methodology,
    results, limitations, context
)
SELECT source.id, record.id, source.locale, source.title, source.abstract,
       source.description, source.methodology, source.results, source.limitations, source.context
FROM source JOIN research.records record ON record.legacy_id = source.research_record_id
ON CONFLICT (legacy_id) DO UPDATE SET
    record_id = EXCLUDED.record_id, locale = EXCLUDED.locale, title = EXCLUDED.title,
    abstract = EXCLUDED.abstract, description = EXCLUDED.description,
    methodology = EXCLUDED.methodology, results = EXCLUDED.results,
    limitations = EXCLUDED.limitations, context = EXCLUDED.context`,
		},
		{
			source: "research_record_subjects",
			target: "research.record_subjects",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(
        id bigint, research_record_id bigint, research_subject_id bigint, is_primary integer
    )
)
INSERT INTO research.record_subjects (legacy_id, record_id, subject_id, is_primary)
SELECT source.id, record.id, subject.id, source.is_primary <> 0
FROM source
JOIN research.records record ON record.legacy_id = source.research_record_id
JOIN research.subjects subject ON subject.legacy_id = source.research_subject_id
ON CONFLICT (legacy_id) DO UPDATE SET
    record_id = EXCLUDED.record_id, subject_id = EXCLUDED.subject_id,
    is_primary = EXCLUDED.is_primary`,
		},
		{
			source: "research_keywords",
			target: "research.keywords",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(
        id bigint, research_record_id bigint, keyword text,
        normalized_keyword text, locale text
    )
)
INSERT INTO research.keywords (legacy_id, record_id, keyword, normalized_keyword, locale)
SELECT source.id, record.id, source.keyword, source.normalized_keyword, source.locale
FROM source JOIN research.records record ON record.legacy_id = source.research_record_id
ON CONFLICT (legacy_id) DO UPDATE SET
    record_id = EXCLUDED.record_id, keyword = EXCLUDED.keyword,
    normalized_keyword = EXCLUDED.normalized_keyword, locale = EXCLUDED.locale`,
		},
		{
			source: "research_contributors",
			target: "research.contributors",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(
        id bigint, public_id uuid, research_record_id bigint, user_id bigint,
        position integer, role text, given_name text, family_name text,
        display_name text, orcid text, orcid_verified integer, is_corresponding integer,
        created_at timestamptz, updated_at timestamptz
    )
)
INSERT INTO research.contributors (
    id, legacy_id, record_id, account_id, position, role, given_name, family_name,
    display_name, orcid, orcid_verified, is_corresponding, created_at, updated_at
)
SELECT source.public_id, source.id, record.id, account.id, source.position,
       source.role, source.given_name, source.family_name, source.display_name,
       source.orcid, source.orcid_verified <> 0, source.is_corresponding <> 0,
       COALESCE(source.created_at, CURRENT_TIMESTAMP),
       COALESCE(source.updated_at, source.created_at, CURRENT_TIMESTAMP)
FROM source
JOIN research.records record ON record.legacy_id = source.research_record_id
LEFT JOIN identity.accounts account ON account.legacy_id = source.user_id
ON CONFLICT (legacy_id) DO UPDATE SET
    record_id = EXCLUDED.record_id, account_id = EXCLUDED.account_id,
    position = EXCLUDED.position, role = EXCLUDED.role,
    given_name = EXCLUDED.given_name, family_name = EXCLUDED.family_name,
    display_name = EXCLUDED.display_name, orcid = EXCLUDED.orcid,
    orcid_verified = EXCLUDED.orcid_verified,
    is_corresponding = EXCLUDED.is_corresponding, updated_at = EXCLUDED.updated_at`,
		},
		{
			source: "research_affiliations",
			target: "research.affiliations",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(
        id bigint, research_contributor_id bigint, name text, department text,
        country text, ror_id text, created_at timestamptz, updated_at timestamptz
    )
)
INSERT INTO research.affiliations (
    legacy_id, contributor_id, name, department, country, ror_id, created_at, updated_at
)
SELECT source.id, contributor.id, source.name, source.department, source.country,
       source.ror_id, COALESCE(source.created_at, CURRENT_TIMESTAMP),
       COALESCE(source.updated_at, source.created_at, CURRENT_TIMESTAMP)
FROM source JOIN research.contributors contributor
    ON contributor.legacy_id = source.research_contributor_id
ON CONFLICT (legacy_id) DO UPDATE SET
    contributor_id = EXCLUDED.contributor_id, name = EXCLUDED.name,
    department = EXCLUDED.department, country = EXCLUDED.country,
    ror_id = EXCLUDED.ror_id, updated_at = EXCLUDED.updated_at`,
		},
		{
			source: "research_identifiers",
			target: "research.identifiers",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(
        id bigint, research_record_id bigint, scheme text, value text,
        normalized_value text, verified integer, resolver_url text,
        created_at timestamptz, updated_at timestamptz
    )
)
INSERT INTO research.identifiers (
    legacy_id, record_id, scheme, value, normalized_value, verified,
    resolver_url, created_at, updated_at
)
SELECT source.id, record.id, source.scheme, source.value, source.normalized_value,
       source.verified <> 0, source.resolver_url,
       COALESCE(source.created_at, CURRENT_TIMESTAMP),
       COALESCE(source.updated_at, source.created_at, CURRENT_TIMESTAMP)
FROM source JOIN research.records record ON record.legacy_id = source.research_record_id
ON CONFLICT (legacy_id) DO UPDATE SET
    record_id = EXCLUDED.record_id, scheme = EXCLUDED.scheme, value = EXCLUDED.value,
    normalized_value = EXCLUDED.normalized_value, verified = EXCLUDED.verified,
    resolver_url = EXCLUDED.resolver_url, updated_at = EXCLUDED.updated_at`,
		},
		{
			source: "research_versions",
			target: "research.versions",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(
        id bigint, public_id uuid, research_record_id bigint, version_number integer,
        created_by bigint, status text, change_summary text, metadata_snapshot text,
        published_at timestamptz, created_at timestamptz, updated_at timestamptz
    )
)
INSERT INTO research.versions (
    id, legacy_id, record_id, version_number, created_by, status, change_summary,
    metadata_snapshot, published_at, created_at, updated_at
)
SELECT source.public_id, source.id, record.id, source.version_number, account.id, source.status,
       source.change_summary, NULLIF(source.metadata_snapshot, '')::jsonb,
       source.published_at, COALESCE(source.created_at, CURRENT_TIMESTAMP),
       COALESCE(source.updated_at, source.created_at, CURRENT_TIMESTAMP)
FROM source
JOIN research.records record ON record.legacy_id = source.research_record_id
JOIN identity.accounts account ON account.legacy_id = source.created_by
ON CONFLICT (legacy_id) DO UPDATE SET
    record_id = EXCLUDED.record_id, version_number = EXCLUDED.version_number,
    created_by = EXCLUDED.created_by, status = EXCLUDED.status,
    change_summary = EXCLUDED.change_summary,
    metadata_snapshot = EXCLUDED.metadata_snapshot,
    published_at = EXCLUDED.published_at, updated_at = EXCLUDED.updated_at`,
		},
		{
			source: "research_files",
			target: "research.files",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(
        id bigint, public_id uuid, research_version_id bigint, role text,
        storage_disk text, storage_path text, original_name text, mime_type text,
        extension text, size_bytes bigint, checksum_sha256 text, access_level text,
        embargo_until timestamptz, virus_scan_status text, scan_message text,
        page_count integer, extracted_text_path text, download_count bigint,
        created_at timestamptz, updated_at timestamptz, deleted_at timestamptz
    )
)
INSERT INTO research.files (
    id, legacy_id, version_id, role, storage_disk, storage_path, original_name,
    mime_type, extension, size_bytes, checksum_sha256, access_level, embargo_until,
    virus_scan_status, scan_message, page_count, extracted_text_path, download_count,
    created_at, updated_at, deleted_at
)
SELECT source.public_id, source.id, version.id, source.role, source.storage_disk,
       source.storage_path, source.original_name, source.mime_type, source.extension,
       source.size_bytes, source.checksum_sha256, source.access_level,
       source.embargo_until, source.virus_scan_status, source.scan_message,
       source.page_count, source.extracted_text_path, source.download_count,
       COALESCE(source.created_at, CURRENT_TIMESTAMP),
       COALESCE(source.updated_at, source.created_at, CURRENT_TIMESTAMP), source.deleted_at
FROM source JOIN research.versions version ON version.legacy_id = source.research_version_id
ON CONFLICT (legacy_id) DO UPDATE SET
    version_id = EXCLUDED.version_id, role = EXCLUDED.role,
    storage_disk = EXCLUDED.storage_disk, storage_path = EXCLUDED.storage_path,
    original_name = EXCLUDED.original_name, mime_type = EXCLUDED.mime_type,
    extension = EXCLUDED.extension, size_bytes = EXCLUDED.size_bytes,
    checksum_sha256 = EXCLUDED.checksum_sha256, access_level = EXCLUDED.access_level,
    embargo_until = EXCLUDED.embargo_until, virus_scan_status = EXCLUDED.virus_scan_status,
    scan_message = EXCLUDED.scan_message, page_count = EXCLUDED.page_count,
    extracted_text_path = EXCLUDED.extracted_text_path,
    download_count = EXCLUDED.download_count, updated_at = EXCLUDED.updated_at,
    deleted_at = EXCLUDED.deleted_at`,
		},
		{
			source: "research_relations",
			target: "research.relations",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(
        id bigint, research_record_id bigint, related_record_id bigint,
        relation_type text, external_identifier text, external_url text,
        created_at timestamptz, updated_at timestamptz
    )
)
INSERT INTO research.relations (
    legacy_id, record_id, related_record_id, relation_type,
    external_identifier, external_url, created_at, updated_at
)
SELECT source.id, record.id, related.id, source.relation_type,
       source.external_identifier, source.external_url,
       COALESCE(source.created_at, CURRENT_TIMESTAMP),
       COALESCE(source.updated_at, source.created_at, CURRENT_TIMESTAMP)
FROM source
JOIN research.records record ON record.legacy_id = source.research_record_id
LEFT JOIN research.records related ON related.legacy_id = source.related_record_id
ON CONFLICT (legacy_id) DO UPDATE SET
    record_id = EXCLUDED.record_id, related_record_id = EXCLUDED.related_record_id,
    relation_type = EXCLUDED.relation_type,
    external_identifier = EXCLUDED.external_identifier,
    external_url = EXCLUDED.external_url, updated_at = EXCLUDED.updated_at`,
		},
		{
			source: "research_references",
			target: "research.bibliographic_references",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(
        id bigint, research_record_id bigint, cited_record_id bigint, position integer,
        doi text, title text, raw_citation text, authors text, publication_year integer,
        url text, created_at timestamptz, updated_at timestamptz
    )
)
INSERT INTO research.bibliographic_references (
    legacy_id, record_id, cited_record_id, position, doi, title, raw_citation,
    authors, publication_year, url, created_at, updated_at
)
SELECT source.id, record.id, cited.id, source.position, source.doi, source.title,
       source.raw_citation, NULLIF(source.authors, '')::jsonb,
       source.publication_year, source.url,
       COALESCE(source.created_at, CURRENT_TIMESTAMP),
       COALESCE(source.updated_at, source.created_at, CURRENT_TIMESTAMP)
FROM source
JOIN research.records record ON record.legacy_id = source.research_record_id
LEFT JOIN research.records cited ON cited.legacy_id = source.cited_record_id
ON CONFLICT (legacy_id) DO UPDATE SET
    record_id = EXCLUDED.record_id, cited_record_id = EXCLUDED.cited_record_id,
    position = EXCLUDED.position, doi = EXCLUDED.doi, title = EXCLUDED.title,
    raw_citation = EXCLUDED.raw_citation, authors = EXCLUDED.authors,
    publication_year = EXCLUDED.publication_year, url = EXCLUDED.url,
    updated_at = EXCLUDED.updated_at`,
		},
		{
			source: "research_editorial_decisions",
			target: "research.editorial_decisions",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(
        id bigint, public_id uuid, research_record_id bigint, actor_id bigint,
        decision text, reason text, metadata text, created_at timestamptz
    )
)
INSERT INTO research.editorial_decisions (
    id, legacy_id, record_id, actor_id, decision, reason, metadata, created_at
)
SELECT source.public_id, source.id, record.id, actor.id, source.decision,
       source.reason, NULLIF(source.metadata, '')::jsonb,
       COALESCE(source.created_at, CURRENT_TIMESTAMP)
FROM source
JOIN research.records record ON record.legacy_id = source.research_record_id
JOIN identity.accounts actor ON actor.legacy_id = source.actor_id
ON CONFLICT (legacy_id) DO UPDATE SET
    record_id = EXCLUDED.record_id, actor_id = EXCLUDED.actor_id,
    decision = EXCLUDED.decision, reason = EXCLUDED.reason,
    metadata = EXCLUDED.metadata, created_at = EXCLUDED.created_at`,
		},
		{
			source: "research_metric_events",
			target: "research.metric_events",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(
        id bigint, event_id uuid, research_record_id bigint, research_file_id bigint,
        user_id bigint, event_type text, visitor_hash text, session_hash text,
        metadata text, occurred_at timestamptz
    )
)
INSERT INTO research.metric_events (
    id, legacy_id, record_id, file_id, account_id, event_type, visitor_hash,
    session_hash, metadata, occurred_at
)
SELECT source.event_id, source.id, record.id, file.id, account.id,
       source.event_type, source.visitor_hash, source.session_hash,
       NULLIF(source.metadata, '')::jsonb, COALESCE(source.occurred_at, CURRENT_TIMESTAMP)
FROM source
JOIN research.records record ON record.legacy_id = source.research_record_id
LEFT JOIN research.files file ON file.legacy_id = source.research_file_id
LEFT JOIN identity.accounts account ON account.legacy_id = source.user_id
ON CONFLICT (legacy_id) DO UPDATE SET
    record_id = EXCLUDED.record_id, file_id = EXCLUDED.file_id,
    account_id = EXCLUDED.account_id, event_type = EXCLUDED.event_type,
    visitor_hash = EXCLUDED.visitor_hash, session_hash = EXCLUDED.session_hash,
    metadata = EXCLUDED.metadata, occurred_at = EXCLUDED.occurred_at`,
		},
		{
			source: "research_metric_aggregates",
			target: "research.metric_aggregates",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(
        id bigint, research_record_id bigint, metric_date date, metric_type text,
        total_count bigint, unique_count bigint, created_at timestamptz, updated_at timestamptz
    )
)
INSERT INTO research.metric_aggregates (
    legacy_id, record_id, metric_date, metric_type, total_count, unique_count,
    created_at, updated_at
)
SELECT source.id, record.id, source.metric_date, source.metric_type,
       source.total_count, source.unique_count,
       COALESCE(source.created_at, CURRENT_TIMESTAMP),
       COALESCE(source.updated_at, source.created_at, CURRENT_TIMESTAMP)
FROM source JOIN research.records record ON record.legacy_id = source.research_record_id
ON CONFLICT (legacy_id) DO UPDATE SET
    record_id = EXCLUDED.record_id, metric_date = EXCLUDED.metric_date,
    metric_type = EXCLUDED.metric_type, total_count = EXCLUDED.total_count,
    unique_count = EXCLUDED.unique_count, updated_at = EXCLUDED.updated_at`,
		},
		{
			source: "research_saved_searches",
			target: "research.saved_searches",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(
        id bigint, public_id uuid, user_id bigint, name text, filters text,
        alerts_enabled integer, last_notified_at timestamptz,
        created_at timestamptz, updated_at timestamptz
    )
)
INSERT INTO research.saved_searches (
    id, legacy_id, account_id, name, filters, alerts_enabled, last_notified_at,
    created_at, updated_at
)
SELECT source.public_id, source.id, account.id, source.name, source.filters::jsonb,
       source.alerts_enabled <> 0, source.last_notified_at,
       COALESCE(source.created_at, CURRENT_TIMESTAMP),
       COALESCE(source.updated_at, source.created_at, CURRENT_TIMESTAMP)
FROM source JOIN identity.accounts account ON account.legacy_id = source.user_id
ON CONFLICT (legacy_id) DO UPDATE SET
    account_id = EXCLUDED.account_id, name = EXCLUDED.name,
    filters = EXCLUDED.filters, alerts_enabled = EXCLUDED.alerts_enabled,
    last_notified_at = EXCLUDED.last_notified_at, updated_at = EXCLUDED.updated_at`,
		},
		{
			source: "research_recordables",
			target: "research.recordables",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(
        id bigint, research_record_id bigint, recordable_type text,
        recordable_id bigint, relation_role text,
        created_at timestamptz, updated_at timestamptz
    )
)
INSERT INTO research.recordables (
    legacy_id, record_id, recordable_type, recordable_legacy_id,
    relation_role, created_at, updated_at
)
SELECT source.id, record.id, source.recordable_type, source.recordable_id,
       source.relation_role, COALESCE(source.created_at, CURRENT_TIMESTAMP),
       COALESCE(source.updated_at, source.created_at, CURRENT_TIMESTAMP)
FROM source JOIN research.records record ON record.legacy_id = source.research_record_id
ON CONFLICT (legacy_id) DO UPDATE SET
    record_id = EXCLUDED.record_id, recordable_type = EXCLUDED.recordable_type,
    recordable_legacy_id = EXCLUDED.recordable_legacy_id,
    relation_role = EXCLUDED.relation_role, updated_at = EXCLUDED.updated_at`,
		},
		{
			source: "research_skill",
			target: "research.record_skills",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(
        id bigint, research_record_id bigint, skill_id bigint, relation_type text,
        created_at timestamptz, updated_at timestamptz
    )
)
INSERT INTO research.record_skills (
    legacy_id, record_id, skill_legacy_id, relation_type, created_at, updated_at
)
SELECT source.id, record.id, source.skill_id, source.relation_type,
       COALESCE(source.created_at, CURRENT_TIMESTAMP),
       COALESCE(source.updated_at, source.created_at, CURRENT_TIMESTAMP)
FROM source JOIN research.records record ON record.legacy_id = source.research_record_id
ON CONFLICT (legacy_id) DO UPDATE SET
    record_id = EXCLUDED.record_id, skill_legacy_id = EXCLUDED.skill_legacy_id,
    relation_type = EXCLUDED.relation_type, updated_at = EXCLUDED.updated_at`,
		},
		{
			source: "research_comments",
			target: "research.comments",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(
        id bigint, public_id uuid, user_id bigint, research_record_id bigint,
        parent_id bigint, body text, gif_url text, status text,
        created_at timestamptz, updated_at timestamptz, deleted_at timestamptz
    )
)
INSERT INTO research.comments (
    id, legacy_id, record_id, author_id, parent_id, body, gif_url, status,
    created_at, updated_at, deleted_at
)
SELECT COALESCE(source.public_id, md5('research-comment:' || source.id::text)::uuid),
       source.id, record.id, account.id, NULL, source.body, source.gif_url,
       source.status, COALESCE(source.created_at, CURRENT_TIMESTAMP),
       COALESCE(source.updated_at, source.created_at, CURRENT_TIMESTAMP), source.deleted_at
FROM source
JOIN research.records record ON record.legacy_id = source.research_record_id
JOIN identity.accounts account ON account.legacy_id = source.user_id
ON CONFLICT (legacy_id) DO UPDATE SET
    record_id = EXCLUDED.record_id, author_id = EXCLUDED.author_id,
    body = EXCLUDED.body, gif_url = EXCLUDED.gif_url, status = EXCLUDED.status,
    updated_at = EXCLUDED.updated_at, deleted_at = EXCLUDED.deleted_at`,
		},
		{
			source: "research_comments",
			target: "",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(id bigint, parent_id bigint)
)
UPDATE research.comments child
SET parent_id = parent.id
FROM source
LEFT JOIN research.comments parent ON parent.legacy_id = source.parent_id
WHERE child.legacy_id = source.id
  AND child.parent_id IS DISTINCT FROM parent.id`,
		},
		{
			source: "research_reactions",
			target: "research.reactions",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(
        id bigint, user_id bigint, research_record_id bigint, research_comment_id bigint,
        type text, created_at timestamptz, updated_at timestamptz
    )
)
INSERT INTO research.reactions (
    id, legacy_id, actor_id, record_id, comment_id, type, created_at, updated_at
)
SELECT md5('research-reaction:' || source.id::text)::uuid, source.id, account.id,
       record.id, comment.id, source.type,
       COALESCE(source.created_at, CURRENT_TIMESTAMP),
       COALESCE(source.updated_at, source.created_at, CURRENT_TIMESTAMP)
FROM source
JOIN identity.accounts account ON account.legacy_id = source.user_id
LEFT JOIN research.records record ON record.legacy_id = source.research_record_id
LEFT JOIN research.comments comment ON comment.legacy_id = source.research_comment_id
WHERE (record.id IS NOT NULL AND comment.id IS NULL)
   OR (record.id IS NULL AND comment.id IS NOT NULL)
ON CONFLICT (legacy_id) DO UPDATE SET
    actor_id = EXCLUDED.actor_id, record_id = EXCLUDED.record_id,
    comment_id = EXCLUDED.comment_id, type = EXCLUDED.type,
    updated_at = EXCLUDED.updated_at`,
		},
		{
			source: "research_bookmarks",
			target: "research.bookmarks",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(
        id bigint, user_id bigint, research_record_id bigint,
        created_at timestamptz, updated_at timestamptz
    )
)
INSERT INTO research.bookmarks (
    id, legacy_id, account_id, record_id, created_at, updated_at
)
SELECT md5('research-bookmark:' || source.id::text)::uuid, source.id, account.id,
       record.id, COALESCE(source.created_at, CURRENT_TIMESTAMP),
       COALESCE(source.updated_at, source.created_at, CURRENT_TIMESTAMP)
FROM source
JOIN identity.accounts account ON account.legacy_id = source.user_id
JOIN research.records record ON record.legacy_id = source.research_record_id
ON CONFLICT (legacy_id) DO UPDATE SET
    account_id = EXCLUDED.account_id, record_id = EXCLUDED.record_id,
    updated_at = EXCLUDED.updated_at`,
		},
		{
			source: "research_reports",
			target: "research.reports",
			query: `
WITH source AS (
    SELECT * FROM jsonb_to_recordset($1::jsonb) AS item(
        id bigint, public_id uuid, reporter_id bigint, research_record_id bigint,
        reason text, details text, risk_score integer, status text,
        moderator_id bigint, resolution text, created_at timestamptz, updated_at timestamptz
    )
)
INSERT INTO research.reports (
    id, legacy_id, reporter_id, record_id, reason, details, risk_score, status,
    moderator_id, resolution, created_at, updated_at
)
SELECT COALESCE(source.public_id, md5('research-report:' || source.id::text)::uuid),
       source.id, reporter.id, record.id, source.reason, source.details,
       source.risk_score, source.status, moderator.id, source.resolution,
       COALESCE(source.created_at, CURRENT_TIMESTAMP),
       COALESCE(source.updated_at, source.created_at, CURRENT_TIMESTAMP)
FROM source
JOIN identity.accounts reporter ON reporter.legacy_id = source.reporter_id
JOIN research.records record ON record.legacy_id = source.research_record_id
LEFT JOIN identity.accounts moderator ON moderator.legacy_id = source.moderator_id
ON CONFLICT (legacy_id) DO UPDATE SET
    reporter_id = EXCLUDED.reporter_id, record_id = EXCLUDED.record_id,
    reason = EXCLUDED.reason, details = EXCLUDED.details,
    risk_score = EXCLUDED.risk_score, status = EXCLUDED.status,
    moderator_id = EXCLUDED.moderator_id, resolution = EXCLUDED.resolution,
    updated_at = EXCLUDED.updated_at`,
		},
	}
}
