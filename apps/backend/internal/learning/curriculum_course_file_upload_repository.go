package learning

import (
	"context"

	"github.com/jackc/pgx/v5"
)

func (repository *PostgresRepository) CreateCurriculumUploadedFile(ctx context.Context, command CurriculumCommand, input CurriculumUploadedFileInput) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "file_upload.create", input, httpCreated, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		itemID, err := createCurriculumItem(ctx, tx, command, courseID, "file")
		if err != nil {
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO learning.course_files(
chapter_item_id,legacy_id,creator_id,accessibility,downloadable,source_kind,storage_disk,storage_path,
external_url,original_name,mime_type,size_bytes,checksum_sha256,file_type,online_viewer,access_after_days,
check_previous_parts,scan_status,status,created_at,updated_at)
VALUES($1::uuid,NULL,$2::uuid,$3,$4,'private_local',$5,$6,NULL,$7,$8,$9,$10,$11,$12,$13,$14,$15,'active',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`,
			itemID, command.ActorID, input.Accessibility, input.Downloadable, input.StorageDisk, input.StoragePath,
			input.OriginalName, input.MIMEType, input.SizeBytes, input.Checksum, courseFileType(input.MIMEType), input.OnlineViewer,
			input.AccessAfterDays, input.CheckPreviousParts, input.ScanStatus); err != nil {
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO learning.course_file_translations(legacy_id,chapter_item_id,locale,title,description) VALUES(NULL,$1::uuid,$2,$3,NULLIF($4,''))`, itemID, normalizeLocale(command.Locale), input.Title, input.Description); err != nil {
			return "", "", "", err
		}
		return itemID, "learning_course_file", "active", nil
	})
}

func (repository *PostgresRepository) UpdateCurriculumUploadedFile(ctx context.Context, command CurriculumCommand, input CurriculumUploadedFileMetadataInput) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "file_upload.update", input, httpOK, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		result, err := tx.Exec(ctx, `UPDATE learning.course_files resource SET accessibility=$4,downloadable=$5,online_viewer=$6,access_after_days=$7,check_previous_parts=$8,updated_at=CURRENT_TIMESTAMP
FROM learning.chapter_items item JOIN learning.chapters chapter ON chapter.id=item.chapter_id
WHERE resource.chapter_item_id=$1::uuid AND item.id=resource.chapter_item_id AND chapter.course_id=$2::uuid
  AND resource.status='active' AND resource.deleted_at IS NULL AND resource.storage_path IS NOT NULL
  AND resource.source_kind IN ('upload','upload_archive','s3','secure_host','private_local')
  AND ($9 OR resource.creator_id=$3::uuid)`, command.ResourceID, courseID, command.ActorID, input.Accessibility, input.Downloadable, input.OnlineViewer, input.AccessAfterDays, input.CheckPreviousParts, command.CanManageAll)
		if err != nil || result.RowsAffected() != 1 {
			if err == nil {
				err = ErrCurriculumResourceNotFound
			}
			return "", "", "", err
		}
		if err := upsertCurriculumTranslation(ctx, tx, "learning.course_file_translations", command.ResourceID, command.Locale, input.Title, input.Description); err != nil {
			return "", "", "", err
		}
		return command.ResourceID, "learning_course_file", "active", nil
	})
}

func courseFileType(mimeType string) string {
	for index, value := range mimeType {
		if value == '/' {
			if index > 0 {
				return mimeType[:index]
			}
			break
		}
	}
	return "document"
}
