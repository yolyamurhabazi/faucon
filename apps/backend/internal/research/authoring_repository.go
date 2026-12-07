package research

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	platformdatabase "lms.local/platform/internal/platform/database"
)

const (
	researchCreateScope   = "research.record.create"
	researchUpdateScope   = "research.record.update"
	researchSubmitScope   = "research.record.submit"
	researchModerateScope = "research.record.moderate"
)

type managedQueryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (repository *PostgresRepository) AuthoringOptions(ctx context.Context, locale string) (AuthoringOptions, error) {
	subjects, err := repository.Subjects(ctx, locale)
	if err != nil {
		return AuthoringOptions{}, err
	}
	return AuthoringOptions{
		Subjects:          subjects,
		Types:             []string{"journal_article", "preprint", "book", "book_chapter", "thesis", "conference_paper", "report", "dataset"},
		Languages:         []string{"fr", "en", "sw", "ar", "pt", "es"},
		AccessLevels:      []string{"public", "authenticated", "embargo", "private"},
		PublicationClaims: []string{"community_deposit", "external_publication", "peer_reviewed", "corrected"},
		ContributorRoles:  []string{"author", "co_author", "editor", "supervisor", "translator"},
		IdentifierSchemes: []string{"doi", "isbn", "issn", "pmid", "handle", "other"},
		Licenses: []AuthoringLicense{
			{Code: "CC-BY-4.0", Label: "Creative Commons Attribution 4.0", URL: "https://creativecommons.org/licenses/by/4.0/"},
			{Code: "CC-BY-SA-4.0", Label: "Creative Commons Attribution-ShareAlike 4.0", URL: "https://creativecommons.org/licenses/by-sa/4.0/"},
			{Code: "CC-BY-NC-4.0", Label: "Creative Commons Attribution-NonCommercial 4.0", URL: "https://creativecommons.org/licenses/by-nc/4.0/"},
			{Code: "CC0-1.0", Label: "CC0 1.0", URL: "https://creativecommons.org/publicdomain/zero/1.0/"},
			{Code: "ARR", Label: "Tous droits réservés"},
		},
	}, nil
}

func (repository *PostgresRepository) ListManaged(ctx context.Context, query ManagedQuery) (ManagedPage, error) {
	page, perPage := normalizedManagedPage(query.Page, query.PerPage)
	status := normalizeManagedStatus(query.Status, "")
	rows, err := repository.pool.Query(ctx, managedResearchSelect+`
WHERE record.deleted_at IS NULL AND record.owner_id=$2::uuid
  AND ($3::text='' OR record.status=$3)
  AND ($4::text='' OR translation.search_document @@ websearch_to_tsquery('simple',$4) OR translation.title ILIKE '%'||$4||'%')
ORDER BY record.updated_at DESC,record.id DESC LIMIT $5 OFFSET $6`, normalizeLocale(query.Locale), query.ActorID, status,
		strings.TrimSpace(query.Search), perPage, (page-1)*perPage)
	if err != nil {
		return ManagedPage{}, fmt.Errorf("query managed Research records: %w", err)
	}
	items, total, err := repository.scanManagedRecords(rows)
	if err != nil {
		return ManagedPage{}, err
	}
	if err := repository.hydrateManagedRecords(ctx, repository.pool, items, query.Locale); err != nil {
		return ManagedPage{}, err
	}
	return ManagedPage{Items: items, Page: managedPageMeta(page, perPage, total)}, nil
}

func (repository *PostgresRepository) ListModeration(ctx context.Context, query ModerationQuery) (ModerationPage, error) {
	page, perPage := normalizedManagedPage(query.Page, query.PerPage)
	status := normalizeManagedStatus(query.Status, "submitted")
	rows, err := repository.pool.Query(ctx, managedResearchSelect+`
WHERE record.deleted_at IS NULL AND record.status=$2
  AND ($3::text='' OR translation.search_document @@ websearch_to_tsquery('simple',$3) OR translation.title ILIKE '%'||$3||'%')
ORDER BY record.submitted_at DESC NULLS LAST,record.updated_at DESC,record.id DESC LIMIT $4 OFFSET $5`,
		normalizeLocale(query.Locale), status, strings.TrimSpace(query.Search), perPage, (page-1)*perPage)
	if err != nil {
		return ModerationPage{}, fmt.Errorf("query Research moderation queue: %w", err)
	}
	items, total, err := repository.scanManagedRecords(rows)
	if err != nil {
		return ModerationPage{}, err
	}
	if err := repository.hydrateManagedRecords(ctx, repository.pool, items, query.Locale); err != nil {
		return ModerationPage{}, err
	}
	return ModerationPage{Items: items, Page: managedPageMeta(page, perPage, total)}, nil
}

func (repository *PostgresRepository) FindManaged(ctx context.Context, actorID, identifier, locale string, canManageAll bool) (ManagedRecord, error) {
	return repository.loadManagedRecord(ctx, repository.pool, actorID, identifier, locale, canManageAll)
}

func (repository *PostgresRepository) CreateManaged(ctx context.Context, command ManagedCommand) (ManagedMutation, error) {
	return platformdatabase.RetrySerializable(ctx, func() (ManagedMutation, error) {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return ManagedMutation{}, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		hash, err := researchMutationHash("create", "", command.Input)
		if err != nil {
			return ManagedMutation{}, err
		}
		storedID, reused, err := reserveResearchMutation(ctx, tx, researchCreateScope, command.IdempotencyKey, hash, command.ActorID)
		if err != nil {
			return ManagedMutation{}, err
		}
		if reused {
			return repository.replayedResearchMutation(ctx, tx, command, storedID)
		}
		if err := validateResearchRelations(ctx, tx, "", command.Input); err != nil {
			return ManagedMutation{}, err
		}
		recordID, versionID := uuid.NewString(), uuid.NewString()
		slug := managedResearchSlug(command.Input.Title, recordID)
		if _, err := tx.Exec(ctx, `INSERT INTO research.records(id,legacy_id,owner_id,slug,type,language,status,publication_claim,
access_level,rights_confirmed,license_code,license_url,publication_date,embargo_until,journal_title,volume,issue,page_range,
publisher,edition,institution,degree,conference_name,country,external_url,metadata,created_at,updated_at)
VALUES($1::uuid,NULL,$2::uuid,$3,$4,$5,'draft',$6,$7,$8,NULLIF($9,''),NULLIF($10,''),NULLIF($11,'')::date,$12,
NULLIF($13,''),NULLIF($14,''),NULLIF($15,''),NULLIF($16,''),NULLIF($17,''),NULLIF($18,''),NULLIF($19,''),NULLIF($20,''),
NULLIF($21,''),NULLIF($22,''),NULLIF($23,''),'{}'::jsonb,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, recordID, command.ActorID, slug,
			command.Input.Type, command.Input.Language, command.Input.PublicationClaim, command.Input.AccessLevel, command.Input.RightsConfirmed,
			command.Input.LicenseCode, command.Input.LicenseURL, command.Input.PublicationDate, command.Input.EmbargoUntil,
			command.Input.JournalTitle, command.Input.Volume, command.Input.Issue, command.Input.PageRange, command.Input.Publisher,
			command.Input.Edition, command.Input.Institution, command.Input.Degree, command.Input.ConferenceName, command.Input.Country,
			command.Input.ExternalURL); err != nil {
			return ManagedMutation{}, fmt.Errorf("create Research draft: %w", err)
		}
		if err := replaceResearchRelations(ctx, tx, recordID, command.Input); err != nil {
			return ManagedMutation{}, err
		}
		snapshot, _ := json.Marshal(researchVersionSnapshot(command.Input))
		if _, err := tx.Exec(ctx, `INSERT INTO research.versions(id,legacy_id,record_id,version_number,created_by,status,change_summary,metadata_snapshot,created_at,updated_at)
VALUES($1::uuid,NULL,$2::uuid,1,$3::uuid,'current','Version initiale',$4::jsonb,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, versionID, recordID, command.ActorID, snapshot); err != nil {
			return ManagedMutation{}, fmt.Errorf("create Research version: %w", err)
		}
		if err := recordResearchMutation(ctx, tx, command.ActorID, recordID, "ResearchDraftCreated", "research.record.created", "draft", command.Input.Type); err != nil {
			return ManagedMutation{}, err
		}
		if err := completeResearchMutation(ctx, tx, researchCreateScope, command.IdempotencyKey, recordID, 201); err != nil {
			return ManagedMutation{}, err
		}
		item, err := repository.loadManagedRecord(ctx, tx, command.ActorID, recordID, command.Locale, command.CanManageAll)
		if err != nil {
			return ManagedMutation{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return ManagedMutation{}, err
		}
		return ManagedMutation{Record: item}, nil
	})
}

func (repository *PostgresRepository) UpdateManaged(ctx context.Context, command ManagedCommand) (ManagedMutation, error) {
	return platformdatabase.RetrySerializable(ctx, func() (ManagedMutation, error) {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return ManagedMutation{}, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		hash, err := researchMutationHash("update", command.Identifier, command.Input)
		if err != nil {
			return ManagedMutation{}, err
		}
		storedID, reused, err := reserveResearchMutation(ctx, tx, researchUpdateScope, command.IdempotencyKey, hash, command.ActorID)
		if err != nil {
			return ManagedMutation{}, err
		}
		if reused {
			return repository.replayedResearchMutation(ctx, tx, command, storedID)
		}
		var recordID, status string
		err = tx.QueryRow(ctx, `SELECT id::text,status FROM research.records WHERE deleted_at IS NULL
AND (id::text=$1 OR slug=$1) AND ($3 OR owner_id=$2::uuid) FOR UPDATE`, command.Identifier, command.ActorID, command.CanManageAll).
			Scan(&recordID, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ManagedMutation{}, ErrManagedNotFound
		}
		if err != nil {
			return ManagedMutation{}, err
		}
		if status == "submitted" || status == "withdrawn" || status == "retracted" {
			return ManagedMutation{}, ErrManagedLocked
		}
		if err := validateResearchRelations(ctx, tx, recordID, command.Input); err != nil {
			return ManagedMutation{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE research.records SET type=$2,language=$3,status='draft',publication_claim=$4,
access_level=$5,rights_confirmed=$6,license_code=NULLIF($7,''),license_url=NULLIF($8,''),publication_date=NULLIF($9,'')::date,
embargo_until=$10,journal_title=NULLIF($11,''),volume=NULLIF($12,''),issue=NULLIF($13,''),page_range=NULLIF($14,''),
publisher=NULLIF($15,''),edition=NULLIF($16,''),institution=NULLIF($17,''),degree=NULLIF($18,''),conference_name=NULLIF($19,''),
country=NULLIF($20,''),external_url=NULLIF($21,''),reviewer_message=NULL,reviewed_at=NULL,reviewed_by=NULL,submitted_at=NULL,
published_at=NULL,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, recordID, command.Input.Type, command.Input.Language,
			command.Input.PublicationClaim, command.Input.AccessLevel, command.Input.RightsConfirmed, command.Input.LicenseCode,
			command.Input.LicenseURL, command.Input.PublicationDate, command.Input.EmbargoUntil, command.Input.JournalTitle,
			command.Input.Volume, command.Input.Issue, command.Input.PageRange, command.Input.Publisher, command.Input.Edition,
			command.Input.Institution, command.Input.Degree, command.Input.ConferenceName, command.Input.Country, command.Input.ExternalURL); err != nil {
			return ManagedMutation{}, fmt.Errorf("update Research draft: %w", err)
		}
		if err := replaceResearchRelations(ctx, tx, recordID, command.Input); err != nil {
			return ManagedMutation{}, err
		}
		snapshot, _ := json.Marshal(researchVersionSnapshot(command.Input))
		if _, err := tx.Exec(ctx, `UPDATE research.versions SET metadata_snapshot=$2::jsonb,updated_at=CURRENT_TIMESTAMP
WHERE record_id=$1::uuid AND status='current'`, recordID, snapshot); err != nil {
			return ManagedMutation{}, err
		}
		if err := recordResearchMutation(ctx, tx, command.ActorID, recordID, "ResearchDraftUpdated", "research.record.updated", "draft", command.Input.Type); err != nil {
			return ManagedMutation{}, err
		}
		if err := completeResearchMutation(ctx, tx, researchUpdateScope, command.IdempotencyKey, recordID, 200); err != nil {
			return ManagedMutation{}, err
		}
		item, err := repository.loadManagedRecord(ctx, tx, command.ActorID, recordID, command.Locale, command.CanManageAll)
		if err != nil {
			return ManagedMutation{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return ManagedMutation{}, err
		}
		return ManagedMutation{Record: item}, nil
	})
}

func (repository *PostgresRepository) SubmitManaged(ctx context.Context, command ManagedCommand) (ManagedMutation, error) {
	return platformdatabase.RetrySerializable(ctx, func() (ManagedMutation, error) {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return ManagedMutation{}, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		hash, _ := researchMutationHash("submit", command.Identifier, ManagedRecordInput{})
		storedID, reused, err := reserveResearchMutation(ctx, tx, researchSubmitScope, command.IdempotencyKey, hash, command.ActorID)
		if err != nil {
			return ManagedMutation{}, err
		}
		if reused {
			return repository.replayedResearchMutation(ctx, tx, command, storedID)
		}
		var recordID, recordType string
		var complete bool
		err = tx.QueryRow(ctx, `SELECT record.id::text,record.type,
record.rights_confirmed AND EXISTS(SELECT 1 FROM research.record_translations t WHERE t.record_id=record.id AND char_length(trim(t.title))>=3)
AND EXISTS(SELECT 1 FROM research.record_subjects s WHERE s.record_id=record.id)
AND EXISTS(SELECT 1 FROM research.contributors c WHERE c.record_id=record.id)
FROM research.records record WHERE record.deleted_at IS NULL AND (record.id::text=$1 OR record.slug=$1)
AND ($3 OR record.owner_id=$2::uuid) AND record.status IN ('draft','changes_requested','rejected') FOR UPDATE`,
			command.Identifier, command.ActorID, command.CanManageAll).Scan(&recordID, &recordType, &complete)
		if errors.Is(err, pgx.ErrNoRows) {
			return ManagedMutation{}, ErrManagedLocked
		}
		if err != nil {
			return ManagedMutation{}, err
		}
		if !complete {
			return ManagedMutation{}, ErrManagedIncomplete
		}
		if _, err := tx.Exec(ctx, `UPDATE research.records SET status='submitted',submitted_at=CURRENT_TIMESTAMP,
reviewer_message=NULL,reviewed_at=NULL,reviewed_by=NULL,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, recordID); err != nil {
			return ManagedMutation{}, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO research.editorial_decisions(id,legacy_id,record_id,actor_id,decision,reason,metadata,idempotency_key,created_at)
VALUES($1::uuid,NULL,$2::uuid,$3::uuid,'submitted',NULL,'{}'::jsonb,$4::uuid,CURRENT_TIMESTAMP)`, uuid.NewString(), recordID, command.ActorID, command.IdempotencyKey); err != nil {
			return ManagedMutation{}, err
		}
		if err := recordResearchMutation(ctx, tx, command.ActorID, recordID, "ResearchSubmitted", "research.record.submitted", "submitted", recordType); err != nil {
			return ManagedMutation{}, err
		}
		if err := completeResearchMutation(ctx, tx, researchSubmitScope, command.IdempotencyKey, recordID, 200); err != nil {
			return ManagedMutation{}, err
		}
		item, err := repository.loadManagedRecord(ctx, tx, command.ActorID, recordID, command.Locale, command.CanManageAll)
		if err != nil {
			return ManagedMutation{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return ManagedMutation{}, err
		}
		return ManagedMutation{Record: item}, nil
	})
}

func (repository *PostgresRepository) Moderate(ctx context.Context, command ModerationCommand) (ManagedMutation, error) {
	return platformdatabase.RetrySerializable(ctx, func() (ManagedMutation, error) {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return ManagedMutation{}, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		hashInput := ManagedRecordInput{Title: command.Decision, Description: command.Reason}
		hash, _ := researchMutationHash("moderate", command.Identifier, hashInput)
		storedID, reused, err := reserveResearchMutation(ctx, tx, researchModerateScope, command.IdempotencyKey, hash, command.ActorID)
		if err != nil {
			return ManagedMutation{}, err
		}
		if reused {
			return repository.replayedResearchModeration(ctx, tx, command, storedID)
		}
		var recordID, recordType, currentStatus string
		err = tx.QueryRow(ctx, `SELECT id::text,type,status FROM research.records WHERE deleted_at IS NULL
AND (id::text=$1 OR slug=$1) FOR UPDATE`, command.Identifier).Scan(&recordID, &recordType, &currentStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			return ManagedMutation{}, ErrManagedNotFound
		}
		if err != nil {
			return ManagedMutation{}, err
		}
		status, decision := "", command.Decision
		switch command.Decision {
		case "approve":
			if currentStatus != "submitted" {
				return ManagedMutation{}, ErrModerationState
			}
			status, decision = "published", "approved"
		case "request_changes":
			if currentStatus != "submitted" {
				return ManagedMutation{}, ErrModerationState
			}
			status = "changes_requested"
		case "reject":
			if currentStatus != "submitted" {
				return ManagedMutation{}, ErrModerationState
			}
			status, decision = "rejected", "rejected"
		case "withdraw":
			if currentStatus != "published" {
				return ManagedMutation{}, ErrModerationState
			}
			status, decision = "withdrawn", "withdrawn"
		case "retract":
			if currentStatus != "published" && currentStatus != "withdrawn" {
				return ManagedMutation{}, ErrModerationState
			}
			status, decision = "retracted", "retracted"
		default:
			return ManagedMutation{}, ErrModerationState
		}
		if _, err := tx.Exec(ctx, `UPDATE research.records SET status=$2::text,reviewer_message=NULLIF($3::text,''),reviewed_at=CURRENT_TIMESTAMP,
reviewed_by=$4::uuid,published_at=CASE WHEN $2::text='published' THEN COALESCE(published_at,CURRENT_TIMESTAMP) ELSE published_at END,
publication_claim=CASE WHEN $2::text='withdrawn' THEN 'withdrawn' WHEN $2::text='retracted' THEN 'retracted' ELSE publication_claim END,
updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, recordID, status, command.Reason, command.ActorID); err != nil {
			return ManagedMutation{}, err
		}
		if status == "published" {
			if _, err := tx.Exec(ctx, `UPDATE research.versions SET published_at=COALESCE(published_at,CURRENT_TIMESTAMP),updated_at=CURRENT_TIMESTAMP
WHERE record_id=$1::uuid AND status='current'`, recordID); err != nil {
				return ManagedMutation{}, err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO research.editorial_decisions(id,legacy_id,record_id,actor_id,decision,reason,metadata,idempotency_key,created_at)
VALUES($1::uuid,NULL,$2::uuid,$3::uuid,$4,NULLIF($5,''),'{}'::jsonb,$6::uuid,CURRENT_TIMESTAMP)`, uuid.NewString(), recordID,
			command.ActorID, decision, command.Reason, command.IdempotencyKey); err != nil {
			return ManagedMutation{}, err
		}
		if err := recordResearchMutation(ctx, tx, command.ActorID, recordID, "ResearchModerated", "research.record.moderated", status, recordType); err != nil {
			return ManagedMutation{}, err
		}
		if err := completeResearchMutation(ctx, tx, researchModerateScope, command.IdempotencyKey, recordID, 200); err != nil {
			return ManagedMutation{}, err
		}
		item, err := repository.loadManagedRecord(ctx, tx, command.ActorID, recordID, command.Locale, true)
		if err != nil {
			return ManagedMutation{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return ManagedMutation{}, err
		}
		return ManagedMutation{Record: item}, nil
	})
}

const managedResearchSelect = `SELECT record.id::text,record.slug,record.type,record.language,record.status,
record.publication_claim,record.access_level,record.rights_confirmed,COALESCE(record.license_code,''),COALESCE(record.license_url,''),
COALESCE(to_char(record.publication_date,'YYYY-MM-DD'),''),record.published_at,record.embargo_until,
COALESCE(record.journal_title,''),COALESCE(record.volume,''),COALESCE(record.issue,''),COALESCE(record.page_range,''),
COALESCE(record.publisher,''),COALESCE(record.edition,''),COALESCE(record.institution,''),COALESCE(record.degree,''),
COALESCE(record.conference_name,''),COALESCE(record.country,''),COALESCE(record.external_url,''),
COALESCE(translation.title,''),COALESCE(translation.abstract,''),COALESCE(translation.description,''),
COALESCE(translation.methodology,''),COALESCE(translation.results,''),COALESCE(translation.limitations,''),COALESCE(translation.context,''),
COALESCE(record.reviewer_message,''),record.submitted_at,record.reviewed_at,record.created_at,record.updated_at,count(*) OVER()
FROM research.records record
LEFT JOIN LATERAL (` + `SELECT value.title,value.abstract,value.description,value.methodology,value.results,value.limitations,value.context,value.search_document
FROM research.record_translations value WHERE value.record_id=record.id
ORDER BY CASE WHEN value.locale=$1 THEN 0 WHEN value.locale=split_part($1,'-',1) THEN 1 WHEN value.locale='en' THEN 2
WHEN value.locale='fr' THEN 3 ELSE 4 END,value.locale LIMIT 1` + `) translation ON true `

func (repository *PostgresRepository) scanManagedRecords(rows pgx.Rows) ([]ManagedRecord, int, error) {
	defer rows.Close()
	items, total := make([]ManagedRecord, 0), 0
	for rows.Next() {
		var item ManagedRecord
		var rowTotal int
		if err := rows.Scan(&item.PublicID, &item.Slug, &item.Type, &item.Language, &item.Status,
			&item.PublicationClaim, &item.AccessLevel, &item.RightsConfirmed, &item.License.Code, &item.License.URL,
			&item.PublicationDate, &item.PublishedAt, &item.EmbargoUntil, &item.Journal.Title, &item.Journal.Volume,
			&item.Journal.Issue, &item.Journal.Pages, &item.Publisher, &item.Edition, &item.Institution, &item.Degree,
			&item.ConferenceName, &item.Country, &item.ExternalURL, &item.Title, &item.Abstract, &item.Description,
			&item.Methodology, &item.Results, &item.Limitations, &item.Context, &item.ReviewerMessage, &item.SubmittedAt,
			&item.ReviewedAt, &item.CreatedAt, &item.UpdatedAt, &rowTotal); err != nil {
			return nil, 0, fmt.Errorf("scan managed Research record: %w", err)
		}
		item.URL = repository.canonicalURL(item.PublicID, item.Slug)
		item.PublicPath = "/research/" + item.PublicID + "/" + item.Slug
		item.EditorPath = "/panel/research/" + item.PublicID + "/edit"
		item.CanEdit = item.Status == "draft" || item.Status == "changes_requested" || item.Status == "rejected"
		item.CanSubmit = item.CanEdit && item.RightsConfirmed
		item.Subjects, item.Keywords, item.Contributors, item.Identifiers = []Subject{}, []string{}, []Contributor{}, []Identifier{}
		items = append(items, item)
		total = rowTotal
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (repository *PostgresRepository) loadManagedRecord(ctx context.Context, querier managedQueryer, actorID, identifier, locale string, canManageAll bool) (ManagedRecord, error) {
	rows, err := querier.Query(ctx, managedResearchSelect+` WHERE record.deleted_at IS NULL AND (record.id::text=$2 OR record.slug=$2)
AND ($4 OR record.owner_id=$3::uuid)`, normalizeLocale(locale), strings.TrimSpace(identifier), actorID, canManageAll)
	if err != nil {
		return ManagedRecord{}, err
	}
	items, _, err := repository.scanManagedRecords(rows)
	if err != nil {
		return ManagedRecord{}, err
	}
	if len(items) == 0 {
		return ManagedRecord{}, ErrManagedNotFound
	}
	if err := repository.hydrateManagedRecords(ctx, querier, items, locale); err != nil {
		return ManagedRecord{}, err
	}
	return items[0], nil
}

func (repository *PostgresRepository) hydrateManagedRecords(ctx context.Context, querier managedQueryer, items []ManagedRecord, locale string) error {
	if len(items) == 0 {
		return nil
	}
	// Public hydration methods use repository.pool. Managed transactional reads
	// need the same batched relation queries against their transaction.
	ids := make([]string, 0, len(items))
	positions := make(map[string]int, len(items))
	for index := range items {
		ids = append(ids, items[index].PublicID)
		positions[items[index].PublicID] = index
	}
	rows, err := querier.Query(ctx, `SELECT relation.record_id::text,subject.id::text,subject.slug,
COALESCE(translation.title,''),COALESCE(translation.description,''),relation.is_primary
FROM research.record_subjects relation JOIN research.subjects subject ON subject.id=relation.subject_id
LEFT JOIN LATERAL (`+localizedSubjectTranslationSQL("subject.id", "$2")+`) translation ON true
WHERE relation.record_id=ANY($1::uuid[]) ORDER BY relation.record_id,relation.is_primary DESC,translation.title`, ids, normalizeLocale(locale))
	if err != nil {
		return err
	}
	for rows.Next() {
		var recordID string
		var subject Subject
		if err := rows.Scan(&recordID, &subject.PublicID, &subject.Slug, &subject.Title, &subject.Description, &subject.IsPrimary); err != nil {
			rows.Close()
			return err
		}
		items[positions[recordID]].Subjects = append(items[positions[recordID]].Subjects, subject)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	rows, err = querier.Query(ctx, `SELECT record_id::text,keyword FROM research.keywords WHERE record_id=ANY($1::uuid[]) ORDER BY record_id,keyword`, ids)
	if err != nil {
		return err
	}
	for rows.Next() {
		var recordID, keyword string
		if err := rows.Scan(&recordID, &keyword); err != nil {
			rows.Close()
			return err
		}
		items[positions[recordID]].Keywords = append(items[positions[recordID]].Keywords, keyword)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	rows, err = querier.Query(ctx, `SELECT contributor.record_id::text,contributor.id::text,contributor.display_name,
COALESCE(contributor.given_name,''),COALESCE(contributor.family_name,''),contributor.role,
COALESCE(contributor.orcid,''),contributor.orcid_verified,contributor.is_corresponding,COALESCE(affiliation.name,''),
COALESCE(affiliation.department,''),COALESCE(affiliation.country,''),COALESCE(affiliation.ror_id,'')
FROM research.contributors contributor LEFT JOIN research.affiliations affiliation ON affiliation.contributor_id=contributor.id
WHERE contributor.record_id=ANY($1::uuid[]) ORDER BY contributor.record_id,contributor.position,affiliation.id`, ids)
	if err != nil {
		return err
	}
	contributorPositions := map[string]map[string]int{}
	for rows.Next() {
		var recordID, name, department, country, rorID string
		var contributor Contributor
		if err := rows.Scan(&recordID, &contributor.PublicID, &contributor.DisplayName, &contributor.GivenName, &contributor.FamilyName, &contributor.Role, &contributor.ORCID,
			&contributor.ORCIDVerified, &contributor.IsCorresponding, &name, &department, &country, &rorID); err != nil {
			rows.Close()
			return err
		}
		if contributorPositions[recordID] == nil {
			contributorPositions[recordID] = map[string]int{}
		}
		position, exists := contributorPositions[recordID][contributor.PublicID]
		if !exists {
			position = len(items[positions[recordID]].Contributors)
			contributor.Affiliations = []Affiliation{}
			items[positions[recordID]].Contributors = append(items[positions[recordID]].Contributors, contributor)
			contributorPositions[recordID][contributor.PublicID] = position
		}
		if name != "" {
			items[positions[recordID]].Contributors[position].Affiliations = append(items[positions[recordID]].Contributors[position].Affiliations, Affiliation{Name: name, Department: department, Country: country, RORID: rorID})
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	rows, err = querier.Query(ctx, `SELECT record_id::text,scheme,value,verified,COALESCE(resolver_url,'') FROM research.identifiers
WHERE record_id=ANY($1::uuid[]) ORDER BY record_id,scheme,value`, ids)
	if err != nil {
		return err
	}
	for rows.Next() {
		var recordID string
		var identifier Identifier
		if err := rows.Scan(&recordID, &identifier.Scheme, &identifier.Value, &identifier.Verified, &identifier.ResolverURL); err != nil {
			rows.Close()
			return err
		}
		items[positions[recordID]].Identifiers = append(items[positions[recordID]].Identifiers, identifier)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	rows, err = querier.Query(ctx, `SELECT version.record_id::text,file.id::text,file.role,file.original_name,file.mime_type,
file.size_bytes,file.access_level,file.embargo_until,file.virus_scan_status,file.download_count
FROM research.files file JOIN research.versions version ON version.id=file.version_id
WHERE version.record_id=ANY($1::uuid[]) AND version.status='current' AND file.deleted_at IS NULL
ORDER BY version.record_id,CASE file.role WHEN 'primary' THEN 0 ELSE 1 END,file.created_at,file.id`, ids)
	if err != nil {
		return err
	}
	for rows.Next() {
		var recordID string
		var file File
		if err := rows.Scan(&recordID, &file.PublicID, &file.Role, &file.Name, &file.MIMEType, &file.SizeBytes,
			&file.AccessLevel, &file.EmbargoUntil, &file.ScanStatus, &file.Downloads); err != nil {
			rows.Close()
			return err
		}
		items[positions[recordID]].Files = append(items[positions[recordID]].Files, file)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	return nil
}

func validateResearchRelations(ctx context.Context, tx pgx.Tx, recordID string, input ManagedRecordInput) error {
	if len(input.SubjectIDs) > 0 {
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM research.subjects WHERE active AND id=ANY($1::uuid[])`, input.SubjectIDs).Scan(&count); err != nil {
			return err
		}
		if count != len(input.SubjectIDs) {
			return ErrManagedSubject
		}
	}
	for _, identifier := range input.Identifiers {
		var duplicate bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM research.identifiers WHERE scheme=$1 AND normalized_value=$2
AND ($3::text='' OR record_id<>$3::uuid))`, identifier.Scheme, normalizeIdentifier(identifier.Value), recordID).Scan(&duplicate); err != nil {
			return err
		}
		if duplicate {
			return ErrManagedIdentifier
		}
	}
	return nil
}

func replaceResearchRelations(ctx context.Context, tx pgx.Tx, recordID string, input ManagedRecordInput) error {
	if _, err := tx.Exec(ctx, `DELETE FROM research.record_translations WHERE record_id=$1::uuid`, recordID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO research.record_translations(legacy_id,record_id,locale,title,abstract,description,methodology,results,limitations,context)
VALUES(NULL,$1::uuid,$2,$3,NULLIF($4,''),NULLIF($5,''),NULLIF($6,''),NULLIF($7,''),NULLIF($8,''),NULLIF($9,''))`,
		recordID, normalizeLocale(input.Locale), input.Title, input.Abstract, input.Description, input.Methodology, input.Results, input.Limitations, input.Context); err != nil {
		return fmt.Errorf("store Research translation: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM research.record_subjects WHERE record_id=$1::uuid`, recordID); err != nil {
		return err
	}
	for index, subjectID := range input.SubjectIDs {
		if _, err := tx.Exec(ctx, `INSERT INTO research.record_subjects(legacy_id,record_id,subject_id,is_primary)
VALUES(NULL,$1::uuid,$2::uuid,$3)`, recordID, subjectID, index == 0); err != nil {
			return fmt.Errorf("store Research subject: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM research.keywords WHERE record_id=$1::uuid`, recordID); err != nil {
		return err
	}
	for _, keyword := range input.Keywords {
		if _, err := tx.Exec(ctx, `INSERT INTO research.keywords(legacy_id,record_id,keyword,normalized_keyword,locale)
VALUES(NULL,$1::uuid,$2,$3,$4)`, recordID, keyword, strings.ToLower(keyword), normalizeLocale(input.Locale)); err != nil {
			return fmt.Errorf("store Research keyword: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM research.contributors WHERE record_id=$1::uuid`, recordID); err != nil {
		return err
	}
	for index, contributor := range input.Contributors {
		contributorID := uuid.NewString()
		if _, err := tx.Exec(ctx, `INSERT INTO research.contributors(id,legacy_id,record_id,position,role,given_name,family_name,display_name,orcid,orcid_verified,is_corresponding,created_at,updated_at)
VALUES($1::uuid,NULL,$2::uuid,$3,$4,NULLIF($5,''),NULLIF($6,''),$7,NULLIF($8,''),false,$9,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`,
			contributorID, recordID, index+1, contributor.Role, contributor.GivenName, contributor.FamilyName, contributor.DisplayName,
			contributor.ORCID, contributor.IsCorresponding); err != nil {
			return fmt.Errorf("store Research contributor: %w", err)
		}
		for _, affiliation := range contributor.Affiliations {
			if _, err := tx.Exec(ctx, `INSERT INTO research.affiliations(legacy_id,contributor_id,name,department,country,ror_id,created_at,updated_at)
VALUES(NULL,$1::uuid,$2,NULLIF($3,''),NULLIF($4,''),NULLIF($5,''),CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, contributorID,
				affiliation.Name, affiliation.Department, affiliation.Country, affiliation.RORID); err != nil {
				return fmt.Errorf("store Research affiliation: %w", err)
			}
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM research.identifiers WHERE record_id=$1::uuid`, recordID); err != nil {
		return err
	}
	for _, identifier := range input.Identifiers {
		resolver := researchIdentifierResolver(identifier.Scheme, identifier.Value)
		if _, err := tx.Exec(ctx, `INSERT INTO research.identifiers(legacy_id,record_id,scheme,value,normalized_value,verified,resolver_url,created_at,updated_at)
VALUES(NULL,$1::uuid,$2,$3,$4,false,NULLIF($5,''),CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, recordID, identifier.Scheme,
			identifier.Value, normalizeIdentifier(identifier.Value), resolver); err != nil {
			return fmt.Errorf("store Research identifier: %w", err)
		}
	}
	return nil
}

func researchIdentifierResolver(scheme, value string) string {
	normalized := normalizeIdentifier(value)
	switch scheme {
	case "doi":
		return "https://doi.org/" + normalized
	case "pmid":
		return "https://pubmed.ncbi.nlm.nih.gov/" + normalized + "/"
	case "handle":
		return "https://hdl.handle.net/" + normalized
	default:
		return ""
	}
}

func (repository *PostgresRepository) replayedResearchMutation(ctx context.Context, tx pgx.Tx, command ManagedCommand, storedID string) (ManagedMutation, error) {
	item, err := repository.loadManagedRecord(ctx, tx, command.ActorID, storedID, command.Locale, command.CanManageAll)
	if err != nil {
		return ManagedMutation{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ManagedMutation{}, err
	}
	return ManagedMutation{Record: item, Reused: true}, nil
}

func (repository *PostgresRepository) replayedResearchModeration(ctx context.Context, tx pgx.Tx, command ModerationCommand, storedID string) (ManagedMutation, error) {
	item, err := repository.loadManagedRecord(ctx, tx, command.ActorID, storedID, command.Locale, true)
	if err != nil {
		return ManagedMutation{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ManagedMutation{}, err
	}
	return ManagedMutation{Record: item, Reused: true}, nil
}

func reserveResearchMutation(ctx context.Context, tx pgx.Tx, scope, key, hash, actorID string) (string, bool, error) {
	result, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at)
VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, scope, key, hash, actorID)
	if err != nil {
		return "", false, err
	}
	if result.RowsAffected() == 1 {
		return "", false, nil
	}
	var storedHash, storedOwner string
	var body []byte
	var completedAt *time.Time
	if err := tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),response_body,completed_at FROM platform.idempotency_keys
WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, key).Scan(&storedHash, &storedOwner, &body, &completedAt); err != nil {
		return "", false, err
	}
	var response struct {
		RecordID string `json:"record_public_id"`
	}
	if storedHash != hash || storedOwner != actorID || completedAt == nil || json.Unmarshal(body, &response) != nil || response.RecordID == "" {
		return "", false, ErrManagedIdempotency
	}
	return response.RecordID, true, nil
}

func completeResearchMutation(ctx context.Context, tx pgx.Tx, scope, key, recordID string, status int) error {
	body, _ := json.Marshal(map[string]string{"record_public_id": recordID})
	_, err := tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=$3,response_body=$4::jsonb,completed_at=CURRENT_TIMESTAMP
WHERE scope=$1 AND idempotency_key=$2`, scope, key, status, body)
	return err
}

func recordResearchMutation(ctx context.Context, tx pgx.Tx, actorID, recordID, eventType, action, status, kind string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
VALUES('research_record',$1::text,$2::text,jsonb_build_object('record_public_id',$1::text,'status',$3::text),'{"contains_private_data":false}'::jsonb)`, recordID, eventType, status); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes)
VALUES($1::uuid,$2::text,'research_record',$3::text,jsonb_build_object('status',$4::text,'type',$5::text))`, actorID, action, recordID, status, kind)
	return err
}

func researchMutationHash(operation, identifier string, input ManagedRecordInput) (string, error) {
	payload, err := json.Marshal(struct {
		Operation  string             `json:"operation"`
		Identifier string             `json:"identifier"`
		Input      ManagedRecordInput `json:"input"`
	}{operation, identifier, input})
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
}

func researchVersionSnapshot(input ManagedRecordInput) map[string]any {
	return map[string]any{"type": input.Type, "language": input.Language, "title": input.Title, "publication_claim": input.PublicationClaim,
		"access_level": input.AccessLevel, "subjects": len(input.SubjectIDs), "contributors": len(input.Contributors), "identifiers": len(input.Identifiers)}
}

func normalizeManagedStatus(value, fallback string) string {
	value = strings.TrimSpace(value)
	for _, allowed := range []string{"draft", "submitted", "changes_requested", "published", "rejected", "withdrawn", "retracted"} {
		if value == allowed {
			return value
		}
	}
	return fallback
}

func normalizedManagedPage(page, perPage int) (int, int) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 12
	}
	if perPage > 48 {
		perPage = 48
	}
	return page, perPage
}

func managedPageMeta(page, perPage, total int) PageMeta {
	last := 1
	if total > 0 {
		last = (total + perPage - 1) / perPage
	}
	return PageMeta{CurrentPage: page, PerPage: perPage, Total: total, LastPage: last}
}

var nonResearchSlug = regexp.MustCompile(`[^a-z0-9]+`)

func managedResearchSlug(title, recordID string) string {
	base := strings.Trim(nonResearchSlug.ReplaceAllString(strings.ToLower(title), "-"), "-")
	if base == "" {
		base = "research"
	}
	if len(base) > 145 {
		base = strings.Trim(base[:145], "-")
	}
	return base + "-" + recordID[:8]
}
