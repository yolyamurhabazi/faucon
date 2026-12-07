package research

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrFileNotFound = errors.New("research file not found")

func (repository *PostgresRepository) FindFileDelivery(ctx context.Context, recordID, fileID, viewerID string) (FileDelivery, error) {
	var delivery FileDelivery
	err := repository.pool.QueryRow(ctx, `
SELECT file.id::text,file.role,file.original_name,file.mime_type,file.size_bytes,file.access_level,file.embargo_until,
       file.storage_disk,file.storage_path,file.checksum_sha256,file.virus_scan_status,
       record.id::text,record.owner_id::text,record.status,record.access_level,record.embargo_until,
       CASE WHEN NULLIF($3::text,'') IS NULL THEN false ELSE EXISTS(
           SELECT 1 FROM professional.blocks block
           WHERE (block.blocker_id=NULLIF($3::text,'')::uuid AND block.blocked_id=record.owner_id)
              OR (block.blocker_id=record.owner_id AND block.blocked_id=NULLIF($3::text,'')::uuid)
       ) END
FROM research.files file
JOIN research.versions version ON version.id=file.version_id
JOIN research.records record ON record.id=version.record_id
WHERE record.id=$1::uuid AND file.id=$2::uuid
  AND record.deleted_at IS NULL AND file.deleted_at IS NULL`, recordID, fileID, viewerID).Scan(
		&delivery.PublicID, &delivery.Role, &delivery.Name, &delivery.MIMEType,
		&delivery.SizeBytes, &delivery.AccessLevel, &delivery.EmbargoUntil,
		&delivery.StorageDisk, &delivery.StoragePath, &delivery.Checksum, &delivery.ScanStatus,
		&delivery.RecordID, &delivery.RecordOwnerID, &delivery.RecordStatus,
		&delivery.RecordAccessLevel, &delivery.RecordEmbargoUntil, &delivery.Blocked,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return FileDelivery{}, ErrFileNotFound
	}
	if err != nil {
		return FileDelivery{}, fmt.Errorf("query Research file delivery: %w", err)
	}
	return delivery, nil
}

func (repository *PostgresRepository) RecordFileMetric(ctx context.Context, metric FileMetric) (bool, error) {
	metadata := metric.Metadata
	if len(metadata) == 0 {
		metadata = json.RawMessage(`{}`)
	}
	if metric.OccurredAt.IsZero() {
		metric.OccurredAt = time.Now().UTC()
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return false, fmt.Errorf("begin Research file metric: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var eventID string
	err = tx.QueryRow(ctx, `
INSERT INTO research.metric_events(
    id,legacy_id,record_id,file_id,account_id,event_type,visitor_hash,metadata,occurred_at
) VALUES(
    gen_random_uuid(),NULL,$1::uuid,$2::uuid,NULLIF($3::text,'')::uuid,$4,$5,$6::jsonb,$7
) ON CONFLICT DO NOTHING
RETURNING id::text`, metric.RecordID, metric.FileID, metric.AccountID, metric.EventType,
		metric.VisitorHash, metadata, metric.OccurredAt.UTC()).Scan(&eventID)
	if errors.Is(err, pgx.ErrNoRows) {
		if err := tx.Commit(ctx); err != nil {
			return false, fmt.Errorf("commit duplicate Research file metric: %w", err)
		}
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("insert Research file metric: %w", err)
	}
	if metric.EventType == "download" {
		if _, err := tx.Exec(ctx, `UPDATE research.files SET download_count=download_count+1 WHERE id=$1::uuid`, metric.FileID); err != nil {
			return false, fmt.Errorf("increment Research file download: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit Research file metric: %w", err)
	}
	return true, nil
}
