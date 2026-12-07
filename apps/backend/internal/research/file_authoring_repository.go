package research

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

	platformdatabase "lms.local/platform/internal/platform/database"
)

const (
	researchFileUploadScope = "research.file.upload"
	researchFileDeleteScope = "research.file.delete"
)

func (repository *PostgresRepository) CreateManagedFile(ctx context.Context, command ManagedFileCommand) (ManagedFileMutation, error) {
	return platformdatabase.RetrySerializable(ctx, func() (ManagedFileMutation, error) {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return ManagedFileMutation{}, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()

		hash, err := managedResearchFileHash("upload", command.Identifier, command.Input)
		if err != nil {
			return ManagedFileMutation{}, err
		}
		storedID, reused, err := reserveResearchMutation(ctx, tx, researchFileUploadScope, command.IdempotencyKey, hash, command.ActorID)
		if err != nil {
			return ManagedFileMutation{}, err
		}
		if reused {
			file, err := repository.loadManagedFile(ctx, tx, command.ActorID, command.Identifier, storedID, command.CanManageAll, false)
			if err != nil {
				return ManagedFileMutation{}, err
			}
			if err := tx.Commit(ctx); err != nil {
				return ManagedFileMutation{}, err
			}
			return ManagedFileMutation{File: file, Reused: true}, nil
		}

		recordID, versionID, status, err := lockManagedResearchVersion(ctx, tx, command.ActorID, command.Identifier, command.CanManageAll)
		if err != nil {
			return ManagedFileMutation{}, err
		}
		if status != "draft" && status != "changes_requested" {
			return ManagedFileMutation{}, ErrManagedLocked
		}
		maximumFiles := command.MaximumFiles
		if maximumFiles < 1 {
			maximumFiles = 10
		}
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM research.files WHERE version_id=$1::uuid AND deleted_at IS NULL`, versionID).Scan(&count); err != nil {
			return ManagedFileMutation{}, err
		}
		if count >= maximumFiles {
			return ManagedFileMutation{}, ErrManagedFileLimit
		}
		var duplicate bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM research.files WHERE version_id=$1::uuid AND checksum_sha256=$2 AND deleted_at IS NULL)`, versionID, command.Input.Checksum).Scan(&duplicate); err != nil {
			return ManagedFileMutation{}, err
		}
		if duplicate {
			return ManagedFileMutation{}, ErrManagedFileExists
		}
		if _, err := tx.Exec(ctx, `INSERT INTO research.files(
id,legacy_id,version_id,role,storage_disk,storage_path,original_name,mime_type,extension,size_bytes,checksum_sha256,
access_level,embargo_until,virus_scan_status,created_at,updated_at)
VALUES($1::uuid,NULL,$2::uuid,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`,
			command.Input.PublicID, versionID, command.Input.Role, command.Input.StorageDisk, command.Input.StoragePath,
			command.Input.OriginalName, command.Input.MIMEType, command.Input.Extension, command.Input.SizeBytes,
			command.Input.Checksum, command.Input.AccessLevel, command.Input.EmbargoUntil, command.Input.ScanStatus); err != nil {
			return ManagedFileMutation{}, fmt.Errorf("create Research file: %w", err)
		}
		if err := recordResearchFileMutation(ctx, tx, command.ActorID, recordID, command.Input.PublicID, "ResearchFileUploaded", "research.file.uploaded", "uploaded"); err != nil {
			return ManagedFileMutation{}, err
		}
		if err := completeResearchMutation(ctx, tx, researchFileUploadScope, command.IdempotencyKey, command.Input.PublicID, 201); err != nil {
			return ManagedFileMutation{}, err
		}
		file, err := repository.loadManagedFile(ctx, tx, command.ActorID, recordID, command.Input.PublicID, command.CanManageAll, false)
		if err != nil {
			return ManagedFileMutation{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return ManagedFileMutation{}, err
		}
		return ManagedFileMutation{File: file}, nil
	})
}

func (repository *PostgresRepository) DeleteManagedFile(ctx context.Context, command ManagedFileDeleteCommand) (ManagedFileMutation, error) {
	return platformdatabase.RetrySerializable(ctx, func() (ManagedFileMutation, error) {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return ManagedFileMutation{}, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		hash, _ := managedResearchFileHash("delete", command.Identifier, ManagedFileInput{PublicID: command.FileID})
		storedID, reused, err := reserveResearchMutation(ctx, tx, researchFileDeleteScope, command.IdempotencyKey, hash, command.ActorID)
		if err != nil {
			return ManagedFileMutation{}, err
		}
		if reused {
			file, err := repository.loadManagedFile(ctx, tx, command.ActorID, command.Identifier, storedID, command.CanManageAll, true)
			if err != nil {
				return ManagedFileMutation{}, err
			}
			if err := tx.Commit(ctx); err != nil {
				return ManagedFileMutation{}, err
			}
			return ManagedFileMutation{File: file, Reused: true}, nil
		}
		recordID, _, status, err := lockManagedResearchVersion(ctx, tx, command.ActorID, command.Identifier, command.CanManageAll)
		if err != nil {
			return ManagedFileMutation{}, err
		}
		if status != "draft" && status != "changes_requested" {
			return ManagedFileMutation{}, ErrManagedLocked
		}
		file, err := repository.loadManagedFile(ctx, tx, command.ActorID, recordID, command.FileID, command.CanManageAll, false)
		if err != nil {
			return ManagedFileMutation{}, err
		}
		result, err := tx.Exec(ctx, `UPDATE research.files SET deleted_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND deleted_at IS NULL`, command.FileID)
		if err != nil {
			return ManagedFileMutation{}, err
		}
		if result.RowsAffected() != 1 {
			return ManagedFileMutation{}, ErrManagedNotFound
		}
		if err := recordResearchFileMutation(ctx, tx, command.ActorID, recordID, command.FileID, "ResearchFileRemoved", "research.file.removed", "removed"); err != nil {
			return ManagedFileMutation{}, err
		}
		if err := completeResearchMutation(ctx, tx, researchFileDeleteScope, command.IdempotencyKey, command.FileID, 200); err != nil {
			return ManagedFileMutation{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return ManagedFileMutation{}, err
		}
		return ManagedFileMutation{File: file}, nil
	})
}

func lockManagedResearchVersion(ctx context.Context, tx pgx.Tx, actorID, identifier string, canManageAll bool) (string, string, string, error) {
	var recordID, versionID, status string
	err := tx.QueryRow(ctx, `SELECT record.id::text,version.id::text,record.status
FROM research.records record JOIN research.versions version ON version.record_id=record.id AND version.status='current'
WHERE record.deleted_at IS NULL AND (record.id::text=$2 OR record.slug=$2) AND ($3 OR record.owner_id=$1::uuid)
FOR UPDATE OF record,version`, actorID, strings.TrimSpace(identifier), canManageAll).Scan(&recordID, &versionID, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", "", ErrManagedNotFound
	}
	return recordID, versionID, status, err
}

func (repository *PostgresRepository) loadManagedFile(ctx context.Context, tx pgx.Tx, actorID, identifier, fileID string, canManageAll, includeDeleted bool) (File, error) {
	var file File
	err := tx.QueryRow(ctx, `SELECT file.id::text,file.role,file.original_name,file.mime_type,file.size_bytes,file.access_level,
file.embargo_until,file.virus_scan_status,file.download_count
FROM research.files file JOIN research.versions version ON version.id=file.version_id
JOIN research.records record ON record.id=version.record_id
WHERE record.deleted_at IS NULL AND (record.id::text=$2 OR record.slug=$2) AND file.id=$3::uuid
AND ($4 OR record.owner_id=$1::uuid) AND ($5 OR file.deleted_at IS NULL)`, actorID, strings.TrimSpace(identifier), fileID,
		canManageAll, includeDeleted).Scan(&file.PublicID, &file.Role, &file.Name, &file.MIMEType, &file.SizeBytes,
		&file.AccessLevel, &file.EmbargoUntil, &file.ScanStatus, &file.Downloads)
	if errors.Is(err, pgx.ErrNoRows) {
		return File{}, ErrManagedNotFound
	}
	return file, err
}

func managedResearchFileHash(operation, identifier string, input ManagedFileInput) (string, error) {
	fileID := ""
	if operation == "delete" {
		fileID = input.PublicID
	}
	payload, err := json.Marshal(struct {
		Operation    string     `json:"operation"`
		Identifier   string     `json:"identifier"`
		FileID       string     `json:"file_id,omitempty"`
		OriginalName string     `json:"original_name,omitempty"`
		MIMEType     string     `json:"mime_type,omitempty"`
		SizeBytes    int64      `json:"size_bytes,omitempty"`
		Checksum     string     `json:"checksum,omitempty"`
		Role         string     `json:"role,omitempty"`
		AccessLevel  string     `json:"access_level,omitempty"`
		EmbargoUntil *time.Time `json:"embargo_until,omitempty"`
	}{operation, strings.TrimSpace(identifier), fileID, input.OriginalName, input.MIMEType, input.SizeBytes,
		input.Checksum, input.Role, input.AccessLevel, input.EmbargoUntil})
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
}

func recordResearchFileMutation(ctx context.Context, tx pgx.Tx, actorID, recordID, fileID, eventType, action, status string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
VALUES('research_record',$1::text,$3::text,jsonb_build_object('record_public_id',$1::text,'file_public_id',$2::text,'status',$4::text),
'{"contains_private_data":false}'::jsonb)`, recordID, fileID, eventType, status); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes)
VALUES($1::uuid,$2::text,'research_record',$3::text,jsonb_build_object('file_public_id',$4::text,'status',$5::text))`,
		actorID, action, recordID, fileID, status)
	return err
}
