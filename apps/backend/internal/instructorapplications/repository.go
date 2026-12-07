package instructorapplications

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	draftScope      = "identity.instructor_application.draft"
	fileScope       = "identity.instructor_application.file.add"
	fileDeleteScope = "identity.instructor_application.file.delete"
	submitScope     = "identity.instructor_application.submit"
)

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (repository *PostgresRepository) Workspace(ctx context.Context, actorID, locale string, policy FilePolicy) (Workspace, error) {
	workspace := Workspace{Categories: []Category{}, Packages: []RegistrationPackage{}, FilePolicy: policy}
	locale = normalizedLocale(locale)
	rows, err := repository.pool.Query(ctx, `SELECT category.id::text,COALESCE(category.parent_id::text,''),category.slug,COALESCE(value.title,category.slug)
FROM learning.categories category
LEFT JOIN LATERAL(SELECT translation.title FROM learning.category_translations translation WHERE translation.category_id=category.id ORDER BY (translation.locale=$1) DESC,(translation.locale='fr') DESC,(translation.locale='en') DESC,translation.locale LIMIT 1) value ON true
WHERE category.enabled ORDER BY category.display_order,COALESCE(value.title,category.slug),category.id`, locale)
	if err != nil {
		return Workspace{}, fmt.Errorf("list instructor application categories: %w", err)
	}
	for rows.Next() {
		var item Category
		if err := rows.Scan(&item.PublicID, &item.ParentID, &item.Slug, &item.Title); err != nil {
			rows.Close()
			return Workspace{}, fmt.Errorf("scan instructor application category: %w", err)
		}
		workspace.Categories = append(workspace.Categories, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Workspace{}, fmt.Errorf("iterate instructor application categories: %w", err)
	}
	rows.Close()

	application, err := loadApplication(ctx, repository.pool, actorID, false)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return Workspace{}, err
	}
	if err == nil {
		workspace.Application = &application
	}

	packageRows, err := repository.pool.Query(ctx, `SELECT package.id::text,package.audience,COALESCE(value.title,''),COALESCE(value.description,''),package.duration_days,package.price_minor,package.currency,COALESCE(package.icon,''),package.limits
FROM identity.instructor_registration_packages package
LEFT JOIN LATERAL(SELECT translation.title,translation.description FROM identity.instructor_registration_package_translations translation WHERE translation.package_id=package.id ORDER BY (translation.locale=$1) DESC,(translation.locale='fr') DESC,(translation.locale='en') DESC,translation.locale LIMIT 1) value ON true
WHERE package.status='active' ORDER BY package.price_minor,package.duration_days,package.id`, locale)
	if err != nil {
		return Workspace{}, fmt.Errorf("list instructor registration packages: %w", err)
	}
	for packageRows.Next() {
		var item RegistrationPackage
		var limits []byte
		if err := packageRows.Scan(&item.PublicID, &item.Audience, &item.Title, &item.Description, &item.Duration, &item.PriceMinor, &item.Currency, &item.Icon, &limits); err != nil {
			packageRows.Close()
			return Workspace{}, fmt.Errorf("scan instructor registration package: %w", err)
		}
		item.Limits = map[string]any{}
		_ = json.Unmarshal(limits, &item.Limits)
		workspace.Packages = append(workspace.Packages, item)
	}
	if err := packageRows.Err(); err != nil {
		packageRows.Close()
		return Workspace{}, fmt.Errorf("iterate instructor registration packages: %w", err)
	}
	packageRows.Close()
	workspace.PackagesEnabled = len(workspace.Packages) > 0
	return workspace, nil
}

func (repository *PostgresRepository) SaveDraft(ctx context.Context, command DraftCommand) (Mutation, error) {
	hash, err := mutationHash(command.Input)
	if err != nil {
		return Mutation{}, err
	}
	return repository.mutate(ctx, draftScope, command.IdempotencyKey, hash, command.ActorID, func(tx pgx.Tx) (Mutation, error) {
		if err := validateCategories(ctx, tx, command.Input.CategoryIDs); err != nil {
			return Mutation{}, err
		}
		var applicationID, status string
		err := tx.QueryRow(ctx, `SELECT id::text,status FROM identity.instructor_applications WHERE account_id=$1::uuid FOR UPDATE`, command.ActorID).Scan(&applicationID, &status)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			err = tx.QueryRow(ctx, `INSERT INTO identity.instructor_applications(account_id,requested_role,description,status) VALUES($1::uuid,$2,$3,'draft') RETURNING id::text`, command.ActorID, command.Input.RequestedRole, nullable(command.Input.Description)).Scan(&applicationID)
		case err != nil:
			return Mutation{}, fmt.Errorf("lock instructor application: %w", err)
		case status != "draft" && status != "changes_requested" && status != "rejected":
			return Mutation{}, ErrStateConflict
		default:
			_, err = tx.Exec(ctx, `UPDATE identity.instructor_applications SET requested_role=$2,description=$3,status='draft',submitted_at=NULL,reviewed_at=NULL,reviewer_id=NULL,review_note=NULL,administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, applicationID, command.Input.RequestedRole, nullable(command.Input.Description))
		}
		if err != nil {
			return Mutation{}, fmt.Errorf("save instructor application draft: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM identity.instructor_application_occupations WHERE application_id=$1::uuid`, applicationID); err != nil {
			return Mutation{}, fmt.Errorf("replace instructor application categories: %w", err)
		}
		for _, categoryID := range command.Input.CategoryIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO identity.instructor_application_occupations(application_id,category_id) VALUES($1::uuid,$2::uuid)`, applicationID, categoryID); err != nil {
				return Mutation{}, fmt.Errorf("store instructor application category: %w", err)
			}
		}
		if err := recordMutation(ctx, tx, command.ActorID, applicationID, "identity.instructor_application.draft_saved", "InstructorApplicationDraftSaved", map[string]any{"requested_role": command.Input.RequestedRole, "category_count": len(command.Input.CategoryIDs)}); err != nil {
			return Mutation{}, err
		}
		application, err := loadApplication(ctx, tx, command.ActorID, false)
		return Mutation{Application: application}, err
	})
}

func (repository *PostgresRepository) AddFile(ctx context.Context, command FileCommand) (Mutation, error) {
	hash, err := mutationHash(map[string]any{"purpose": command.Input.Purpose, "checksum": command.Input.Checksum, "size": command.Input.SizeBytes})
	if err != nil {
		return Mutation{}, err
	}
	return repository.mutate(ctx, fileScope, command.IdempotencyKey, hash, command.ActorID, func(tx pgx.Tx) (Mutation, error) {
		var applicationID, status string
		if err := tx.QueryRow(ctx, `SELECT id::text,status FROM identity.instructor_applications WHERE account_id=$1::uuid FOR UPDATE`, command.ActorID).Scan(&applicationID, &status); errors.Is(err, pgx.ErrNoRows) {
			return Mutation{}, ErrNotFound
		} else if err != nil {
			return Mutation{}, fmt.Errorf("lock instructor application: %w", err)
		}
		if status != "draft" && status != "changes_requested" && status != "rejected" {
			return Mutation{}, ErrStateConflict
		}
		var removedPath string
		_ = tx.QueryRow(ctx, `UPDATE identity.instructor_application_files SET deleted_at=CURRENT_TIMESTAMP WHERE application_id=$1::uuid AND purpose=$2 AND deleted_at IS NULL RETURNING storage_path`, applicationID, command.Input.Purpose).Scan(&removedPath)
		if _, err := tx.Exec(ctx, `INSERT INTO identity.instructor_application_files(id,application_id,purpose,storage_disk,storage_path,original_name,mime_type,extension,size_bytes,checksum_sha256,scan_status) VALUES($1::uuid,$2::uuid,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, command.Input.PublicID, applicationID, command.Input.Purpose, command.Input.StorageDisk, command.Input.StoragePath, command.Input.OriginalName, command.Input.MIMEType, command.Input.Extension, command.Input.SizeBytes, command.Input.Checksum, command.Input.ScanStatus); err != nil {
			return Mutation{}, fmt.Errorf("store instructor application file: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE identity.instructor_applications SET administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, applicationID); err != nil {
			return Mutation{}, fmt.Errorf("version instructor application file: %w", err)
		}
		if err := recordMutation(ctx, tx, command.ActorID, applicationID, "identity.instructor_application.file_added", "InstructorApplicationFileAdded", map[string]any{"purpose": command.Input.Purpose, "scan_status": command.Input.ScanStatus}); err != nil {
			return Mutation{}, err
		}
		application, err := loadApplication(ctx, tx, command.ActorID, false)
		return Mutation{Application: application, RemovedPath: removedPath}, err
	})
}

func (repository *PostgresRepository) DeleteFile(ctx context.Context, command DeleteFileCommand) (Mutation, error) {
	hash, err := mutationHash(map[string]string{"file_id": command.FileID})
	if err != nil {
		return Mutation{}, err
	}
	return repository.mutate(ctx, fileDeleteScope, command.IdempotencyKey, hash, command.ActorID, func(tx pgx.Tx) (Mutation, error) {
		var applicationID, status, storagePath, purpose string
		err := tx.QueryRow(ctx, `SELECT application.id::text,application.status,file.storage_path,file.purpose FROM identity.instructor_application_files file JOIN identity.instructor_applications application ON application.id=file.application_id WHERE file.id=$1::uuid AND application.account_id=$2::uuid AND file.deleted_at IS NULL FOR UPDATE OF file,application`, command.FileID, command.ActorID).Scan(&applicationID, &status, &storagePath, &purpose)
		if errors.Is(err, pgx.ErrNoRows) {
			return Mutation{}, ErrFileNotFound
		}
		if err != nil {
			return Mutation{}, fmt.Errorf("lock instructor application file: %w", err)
		}
		if status != "draft" && status != "changes_requested" && status != "rejected" {
			return Mutation{}, ErrStateConflict
		}
		if _, err := tx.Exec(ctx, `UPDATE identity.instructor_application_files SET deleted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.FileID); err != nil {
			return Mutation{}, fmt.Errorf("remove instructor application file: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE identity.instructor_applications SET administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, applicationID); err != nil {
			return Mutation{}, fmt.Errorf("version instructor application file deletion: %w", err)
		}
		if err := recordMutation(ctx, tx, command.ActorID, applicationID, "identity.instructor_application.file_deleted", "InstructorApplicationFileDeleted", map[string]any{"purpose": purpose}); err != nil {
			return Mutation{}, err
		}
		application, err := loadApplication(ctx, tx, command.ActorID, false)
		return Mutation{Application: application, RemovedPath: storagePath}, err
	})
}

func (repository *PostgresRepository) Submit(ctx context.Context, command SubmitCommand) (Mutation, error) {
	hash, err := mutationHash(map[string]string{"actor_id": command.ActorID})
	if err != nil {
		return Mutation{}, err
	}
	return repository.mutate(ctx, submitScope, command.IdempotencyKey, hash, command.ActorID, func(tx pgx.Tx) (Mutation, error) {
		var applicationID, status string
		if err := tx.QueryRow(ctx, `SELECT id::text,status FROM identity.instructor_applications WHERE account_id=$1::uuid FOR UPDATE`, command.ActorID).Scan(&applicationID, &status); errors.Is(err, pgx.ErrNoRows) {
			return Mutation{}, ErrNotFound
		} else if err != nil {
			return Mutation{}, fmt.Errorf("lock instructor application: %w", err)
		}
		if status != "draft" && status != "changes_requested" && status != "rejected" {
			return Mutation{}, ErrStateConflict
		}
		var categoryCount, identityCount int
		if err := tx.QueryRow(ctx, `SELECT (SELECT count(*)::int FROM identity.instructor_application_occupations WHERE application_id=$1::uuid),(SELECT count(*)::int FROM identity.instructor_application_files WHERE application_id=$1::uuid AND purpose='identity_scan' AND deleted_at IS NULL AND scan_status IN ('not_configured','clean'))`, applicationID).Scan(&categoryCount, &identityCount); err != nil {
			return Mutation{}, fmt.Errorf("verify instructor application requirements: %w", err)
		}
		if categoryCount < 1 || identityCount != 1 {
			return Mutation{}, ErrRequirements
		}
		if _, err := tx.Exec(ctx, `UPDATE identity.instructor_applications SET status='pending',submitted_at=CURRENT_TIMESTAMP,reviewed_at=NULL,reviewer_id=NULL,review_note=NULL,administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, applicationID); err != nil {
			return Mutation{}, fmt.Errorf("submit instructor application: %w", err)
		}
		if err := recordMutation(ctx, tx, command.ActorID, applicationID, "identity.instructor_application.submitted", "InstructorApplicationSubmitted", map[string]any{"status": "pending"}); err != nil {
			return Mutation{}, err
		}
		application, err := loadApplication(ctx, tx, command.ActorID, false)
		return Mutation{Application: application}, err
	})
}

type queryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func loadApplication(ctx context.Context, query queryer, actorID string, byApplicationID bool) (Application, error) {
	condition := "application.account_id=$1::uuid"
	if byApplicationID {
		condition = "application.id=$1::uuid"
	}
	var item Application
	err := query.QueryRow(ctx, `SELECT application.id::text,application.requested_role,COALESCE(application.description,''),application.status,application.submitted_at,COALESCE(application.review_note,''),application.created_at,application.updated_at FROM identity.instructor_applications application WHERE `+condition, actorID).Scan(&item.PublicID, &item.RequestedRole, &item.Description, &item.Status, &item.SubmittedAt, &item.ReviewNote, &item.CreatedAt, &item.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Application{}, ErrNotFound
	}
	if err != nil {
		return Application{}, fmt.Errorf("load instructor application: %w", err)
	}
	item.CategoryIDs = []string{}
	item.Files = []File{}
	rows, err := query.Query(ctx, `SELECT category_id::text FROM identity.instructor_application_occupations WHERE application_id=$1::uuid ORDER BY category_id`, item.PublicID)
	if err != nil {
		return Application{}, fmt.Errorf("load instructor application categories: %w", err)
	}
	for rows.Next() {
		var categoryID string
		if err := rows.Scan(&categoryID); err != nil {
			rows.Close()
			return Application{}, fmt.Errorf("scan instructor application category: %w", err)
		}
		item.CategoryIDs = append(item.CategoryIDs, categoryID)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Application{}, err
	}
	rows.Close()
	fileRows, err := query.Query(ctx, `SELECT id::text,purpose,original_name,mime_type,extension,size_bytes,scan_status,created_at FROM identity.instructor_application_files WHERE application_id=$1::uuid AND deleted_at IS NULL ORDER BY purpose,id`, item.PublicID)
	if err != nil {
		return Application{}, fmt.Errorf("load instructor application files: %w", err)
	}
	for fileRows.Next() {
		var file File
		if err := fileRows.Scan(&file.PublicID, &file.Purpose, &file.OriginalName, &file.MIMEType, &file.Extension, &file.SizeBytes, &file.ScanStatus, &file.CreatedAt); err != nil {
			fileRows.Close()
			return Application{}, fmt.Errorf("scan instructor application file: %w", err)
		}
		item.Files = append(item.Files, file)
	}
	if err := fileRows.Err(); err != nil {
		fileRows.Close()
		return Application{}, err
	}
	fileRows.Close()
	return item, nil
}

func validateCategories(ctx context.Context, tx pgx.Tx, categoryIDs []string) error {
	if len(categoryIDs) < 1 || len(categoryIDs) > 20 {
		return ErrInvalidCategories
	}
	for _, categoryID := range categoryIDs {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM learning.categories WHERE id=$1::uuid AND enabled)`, categoryID).Scan(&exists); err != nil || !exists {
			return ErrInvalidCategories
		}
	}
	return nil
}

func (repository *PostgresRepository) mutate(ctx context.Context, scope, key, hash, actorID string, operation func(pgx.Tx) (Mutation, error)) (Mutation, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return Mutation{}, err
	}
	defer tx.Rollback(ctx)
	replay, reused, err := reserveMutation(ctx, tx, scope, key, hash, actorID)
	if err != nil {
		return Mutation{}, err
	}
	if reused {
		replay.Reused = true
		return replay, tx.Commit(ctx)
	}
	result, err := operation(tx)
	if err != nil {
		return Mutation{}, err
	}
	if err := completeMutation(ctx, tx, scope, key, result); err != nil {
		return Mutation{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Mutation{}, err
	}
	return result, nil
}

func reserveMutation(ctx context.Context, tx pgx.Tx, scope, key, hash, actorID string) (Mutation, bool, error) {
	result, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at) VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, scope, key, hash, actorID)
	if err != nil {
		return Mutation{}, false, fmt.Errorf("reserve instructor application mutation: %w", err)
	}
	if result.RowsAffected() == 1 {
		return Mutation{}, false, nil
	}
	var storedHash, storedOwner string
	var response []byte
	var completedAt *time.Time
	if err := tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),response_body,completed_at FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, key).Scan(&storedHash, &storedOwner, &response, &completedAt); err != nil {
		return Mutation{}, false, fmt.Errorf("load instructor application mutation: %w", err)
	}
	if storedHash != hash || storedOwner != actorID {
		return Mutation{}, false, ErrIdempotencyConflict
	}
	if completedAt == nil || len(response) == 0 {
		return Mutation{}, false, ErrIdempotencyBusy
	}
	var replay Mutation
	if err := json.Unmarshal(response, &replay); err != nil {
		return Mutation{}, false, fmt.Errorf("decode instructor application mutation: %w", err)
	}
	return replay, true, nil
}

func completeMutation(ctx context.Context, tx pgx.Tx, scope, key string, result Mutation) error {
	encoded, err := json.Marshal(result)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=200,response_body=$3::jsonb,completed_at=CURRENT_TIMESTAMP WHERE scope=$1 AND idempotency_key=$2`, scope, key, encoded)
	return err
}

func recordMutation(ctx context.Context, tx pgx.Tx, actorID, applicationID, action, event string, changes map[string]any) error {
	encoded, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context) VALUES($1::uuid,$2,'instructor_application',$3,$4::jsonb,'{"contains_private_data":false}'::jsonb)`, actorID, action, applicationID, encoded); err != nil {
		return fmt.Errorf("audit instructor application mutation: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('instructor_application',$1,$2,jsonb_build_object('application_public_id',$1::text,'actor_public_id',$3::text),'{"contains_private_data":false}'::jsonb)`, applicationID, event, actorID); err != nil {
		return fmt.Errorf("publish instructor application mutation: %w", err)
	}
	return nil
}

func mutationHash(value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:]), nil
}

func nullable(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return strings.TrimSpace(value)
}

func normalizedLocale(value string) string {
	value = strings.ToLower(strings.TrimSpace(strings.Split(value, ",")[0]))
	if index := strings.Index(value, ";"); index >= 0 {
		value = value[:index]
	}
	if value == "" || len(value) > 16 {
		return "fr"
	}
	return value
}
