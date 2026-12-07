package learning

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

type personalNoteQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (repository *PostgresRepository) GetPersonalNote(ctx context.Context, accountID, courseIdentifier, itemID string) (PersonalNote, error) {
	if err := repository.authorizePersonalNoteItem(ctx, repository.pool, accountID, courseIdentifier, itemID); err != nil {
		return PersonalNote{}, err
	}
	return loadPersonalNote(ctx, repository.pool, accountID, itemID)
}

func (repository *PostgresRepository) SavePersonalNote(
	ctx context.Context,
	accountID string,
	courseIdentifier string,
	itemID string,
	input PersonalNoteInput,
) (PersonalNoteMutationResult, error) {
	input.Body = strings.TrimSpace(input.Body)
	if len([]rune(input.Body)) < 1 || len([]rune(input.Body)) > 10000 || (input.Attachment != nil && input.RemoveAttachment) {
		return PersonalNoteMutationResult{}, ErrPersonalNoteInvalid
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return PersonalNoteMutationResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	courseID, err := repository.resolvePersonalNoteItem(ctx, tx, accountID, courseIdentifier, itemID)
	if err != nil {
		return PersonalNoteMutationResult{}, err
	}

	previous, err := personalNotePreviousAttachment(ctx, tx, accountID, itemID)
	if err != nil {
		return PersonalNoteMutationResult{}, err
	}
	hasAttachment := input.Attachment != nil
	attachment := AssignmentAttachmentInput{}
	if hasAttachment {
		attachment = *input.Attachment
		if attachment.ScanStatus == "" {
			attachment.ScanStatus = "ready"
		}
	}
	var noteID string
	err = tx.QueryRow(ctx, `
INSERT INTO learning.personal_notes (
    account_id, course_id, chapter_item_id, body,
    attachment_original_name, attachment_storage_disk, attachment_storage_path,
    attachment_mime_type, attachment_size_bytes, attachment_checksum_sha256,
    attachment_scan_status, created_at, updated_at
) VALUES (
    $1::uuid, $2::uuid, $3::uuid, $4,
    NULLIF($5, ''), NULLIF($6, ''), NULLIF($7, ''), NULLIF($8, ''),
    CASE WHEN $9::boolean THEN $10::bigint ELSE NULL END,
    NULLIF($11, ''), NULLIF($12, ''), CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
)
ON CONFLICT (account_id, chapter_item_id) DO UPDATE SET
    course_id = EXCLUDED.course_id,
    body = EXCLUDED.body,
    attachment_original_name = CASE WHEN $13::boolean THEN NULL WHEN $9::boolean THEN EXCLUDED.attachment_original_name ELSE learning.personal_notes.attachment_original_name END,
    attachment_storage_disk = CASE WHEN $13::boolean THEN NULL WHEN $9::boolean THEN EXCLUDED.attachment_storage_disk ELSE learning.personal_notes.attachment_storage_disk END,
    attachment_storage_path = CASE WHEN $13::boolean THEN NULL WHEN $9::boolean THEN EXCLUDED.attachment_storage_path ELSE learning.personal_notes.attachment_storage_path END,
    attachment_mime_type = CASE WHEN $13::boolean THEN NULL WHEN $9::boolean THEN EXCLUDED.attachment_mime_type ELSE learning.personal_notes.attachment_mime_type END,
    attachment_size_bytes = CASE WHEN $13::boolean THEN NULL WHEN $9::boolean THEN EXCLUDED.attachment_size_bytes ELSE learning.personal_notes.attachment_size_bytes END,
    attachment_checksum_sha256 = CASE WHEN $13::boolean THEN NULL WHEN $9::boolean THEN EXCLUDED.attachment_checksum_sha256 ELSE learning.personal_notes.attachment_checksum_sha256 END,
    attachment_scan_status = CASE WHEN $13::boolean THEN NULL WHEN $9::boolean THEN EXCLUDED.attachment_scan_status ELSE learning.personal_notes.attachment_scan_status END,
    updated_at = CURRENT_TIMESTAMP
RETURNING id::text`, accountID, courseID, itemID, input.Body,
		attachment.OriginalName, attachment.StorageDisk, attachment.StoragePath, attachment.MIMEType,
		hasAttachment, attachment.SizeBytes, attachment.Checksum, attachment.ScanStatus, input.RemoveAttachment).Scan(&noteID)
	if err != nil {
		return PersonalNoteMutationResult{}, fmt.Errorf("save personal note: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO platform.outbox_events (aggregate_type, aggregate_id, event_type, payload, metadata)
VALUES ('personal_note', $1, 'PersonalNoteSaved', jsonb_build_object(
    'account_public_id', $2::text, 'course_public_id', $3::text,
    'item_public_id', $4::text, 'attachment_changed', $5::boolean
), '{"contains_private_data":false}'::jsonb)`, noteID, accountID, courseID, itemID, hasAttachment || input.RemoveAttachment); err != nil {
		return PersonalNoteMutationResult{}, fmt.Errorf("record personal note event: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO platform.audit_events (actor_public_id, action, resource_type, resource_public_id, changes, context)
VALUES ($1::uuid, 'learning.personal_note.saved', 'personal_note', $2,
        jsonb_build_object('attachment_changed', $3::boolean),
        jsonb_build_object('course_public_id', $4::text, 'item_public_id', $5::text))`,
		accountID, noteID, hasAttachment || input.RemoveAttachment, courseID, itemID); err != nil {
		return PersonalNoteMutationResult{}, fmt.Errorf("audit personal note save: %w", err)
	}
	note, err := loadPersonalNote(ctx, tx, accountID, itemID)
	if err != nil {
		return PersonalNoteMutationResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return PersonalNoteMutationResult{}, err
	}
	if input.Attachment != nil {
		input.Attachment.Persisted = true
	}
	result := PersonalNoteMutationResult{Note: note}
	if previous != nil && (hasAttachment || input.RemoveAttachment) {
		result.PreviousAttachment = previous
	}
	return result, nil
}

func (repository *PostgresRepository) DeletePersonalNote(ctx context.Context, accountID, courseIdentifier, itemID string) (*AssignmentAttachmentInput, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := repository.resolvePersonalNoteItem(ctx, tx, accountID, courseIdentifier, itemID); err != nil {
		return nil, err
	}
	previous, err := personalNotePreviousAttachment(ctx, tx, accountID, itemID)
	if err != nil {
		return nil, err
	}
	var noteID string
	if err := tx.QueryRow(ctx, `DELETE FROM learning.personal_notes WHERE account_id = $1::uuid AND chapter_item_id = $2::uuid RETURNING id::text`, accountID, itemID).Scan(&noteID); errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrPersonalNoteNotFound
	} else if err != nil {
		return nil, fmt.Errorf("delete personal note: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO platform.outbox_events (aggregate_type, aggregate_id, event_type, payload, metadata)
VALUES ('personal_note', $1, 'PersonalNoteDeleted', jsonb_build_object(
    'account_public_id', $2::text, 'item_public_id', $3::text
), '{"contains_private_data":false}'::jsonb)`, noteID, accountID, itemID); err != nil {
		return nil, fmt.Errorf("record personal note deletion: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO platform.audit_events (actor_public_id, action, resource_type, resource_public_id, changes, context)
VALUES ($1::uuid, 'learning.personal_note.deleted', 'personal_note', $2,
        '{"deleted":true}'::jsonb, jsonb_build_object('item_public_id', $3::text))`, accountID, noteID, itemID); err != nil {
		return nil, fmt.Errorf("audit personal note deletion: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return previous, nil
}

func (repository *PostgresRepository) GetPersonalNoteAttachment(ctx context.Context, accountID, courseIdentifier, noteID string) (AssignmentAttachmentDownload, error) {
	var attachment AssignmentAttachmentDownload
	err := repository.pool.QueryRow(ctx, `
SELECT COALESCE(note.attachment_original_name, ''), COALESCE(note.attachment_storage_disk, ''),
       COALESCE(note.attachment_storage_path, ''), COALESCE(note.attachment_mime_type, ''),
       COALESCE(note.attachment_size_bytes, 0)
FROM learning.personal_notes note
JOIN learning.courses course ON course.id = note.course_id AND course.deleted_at IS NULL
WHERE note.id = $2::uuid AND note.account_id = $1::uuid
  AND (course.id::text = $3 OR course.slug = $3)
  AND note.attachment_scan_status = 'ready'`, accountID, noteID, strings.TrimSpace(courseIdentifier)).Scan(
		&attachment.OriginalName, &attachment.StorageDisk, &attachment.StoragePath,
		&attachment.MIMEType, &attachment.SizeBytes,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return AssignmentAttachmentDownload{}, ErrPersonalNoteNotFound
	}
	if err != nil {
		return AssignmentAttachmentDownload{}, fmt.Errorf("load personal note attachment: %w", err)
	}
	return attachment, nil
}

func (repository *PostgresRepository) authorizePersonalNoteItem(ctx context.Context, query personalNoteQuerier, accountID, courseIdentifier, itemID string) error {
	_, err := repository.resolvePersonalNoteItem(ctx, query, accountID, courseIdentifier, itemID)
	return err
}

func (repository *PostgresRepository) resolvePersonalNoteItem(ctx context.Context, query personalNoteQuerier, accountID, courseIdentifier, itemID string) (string, error) {
	var courseID string
	err := query.QueryRow(ctx, `
SELECT course.id::text
FROM learning.courses course
JOIN learning.chapters chapter ON chapter.course_id = course.id AND chapter.status = 'active'
JOIN learning.chapter_items item ON item.chapter_id = chapter.id
WHERE course.deleted_at IS NULL AND course.status = 'active'
  AND (course.id::text = $2 OR course.slug = $2) AND item.id = $3::uuid
  AND EXISTS (
      SELECT 1 FROM learning.enrollments enrollment
      WHERE enrollment.course_id = course.id AND enrollment.account_id = $1::uuid
        AND enrollment.status IN ('active', 'completed') AND enrollment.revoked_at IS NULL
        AND (enrollment.access_expires_at IS NULL OR enrollment.access_expires_at > CURRENT_TIMESTAMP)
  )
LIMIT 1`, accountID, strings.TrimSpace(courseIdentifier), strings.TrimSpace(itemID)).Scan(&courseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrPersonalNoteNotFound
	}
	if err != nil {
		return "", fmt.Errorf("authorize personal note item: %w", err)
	}
	return courseID, nil
}

func loadPersonalNote(ctx context.Context, query personalNoteQuerier, accountID, itemID string) (PersonalNote, error) {
	var note PersonalNote
	err := query.QueryRow(ctx, `
SELECT note.id::text, note.course_id::text, note.chapter_item_id::text, note.body,
       COALESCE(note.attachment_original_name, ''), COALESCE(note.attachment_mime_type, ''),
       COALESCE(note.attachment_size_bytes, 0), note.attachment_scan_status = 'ready',
       CASE WHEN note.attachment_scan_status = 'ready'
            THEN '/api/v3/learning/course/' || note.course_id::text || '/notes/' || note.id::text || '/attachment' ELSE '' END,
       note.created_at, note.updated_at
FROM learning.personal_notes note
WHERE note.account_id = $1::uuid AND note.chapter_item_id = $2::uuid
LIMIT 1`, accountID, itemID).Scan(
		&note.PublicID, &note.CoursePublicID, &note.ItemPublicID, &note.Body,
		&note.AttachmentName, &note.AttachmentMIME, &note.AttachmentSizeBytes,
		&note.AttachmentReady, &note.AttachmentDownloadPath, &note.CreatedAt, &note.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return PersonalNote{}, ErrPersonalNoteNotFound
	}
	if err != nil {
		return PersonalNote{}, fmt.Errorf("load personal note: %w", err)
	}
	return note, nil
}

func personalNotePreviousAttachment(ctx context.Context, query personalNoteQuerier, accountID, itemID string) (*AssignmentAttachmentInput, error) {
	var value AssignmentAttachmentInput
	err := query.QueryRow(ctx, `
SELECT COALESCE(attachment_original_name, ''), COALESCE(attachment_storage_disk, ''),
       COALESCE(attachment_storage_path, ''), COALESCE(attachment_mime_type, ''),
       COALESCE(attachment_size_bytes, 0), COALESCE(attachment_checksum_sha256, ''),
       COALESCE(attachment_scan_status, '')
FROM learning.personal_notes
WHERE account_id = $1::uuid AND chapter_item_id = $2::uuid
FOR UPDATE`, accountID, itemID).Scan(
		&value.OriginalName, &value.StorageDisk, &value.StoragePath, &value.MIMEType,
		&value.SizeBytes, &value.Checksum, &value.ScanStatus,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load previous personal note attachment: %w", err)
	}
	if value.StoragePath == "" {
		return nil, nil
	}
	return &value, nil
}
