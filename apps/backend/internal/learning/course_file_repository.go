package learning

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

func (repository *PostgresRepository) GetCourseFile(
	ctx context.Context,
	accountID string,
	privileged bool,
	courseIdentifier string,
	itemID string,
) (CourseFileDownload, error) {
	var file CourseFileDownload
	err := repository.pool.QueryRow(ctx, `
SELECT COALESCE(resource.original_name, 'course-file'),
       COALESCE(resource.storage_disk, ''), COALESCE(resource.storage_path, ''),
       COALESCE(resource.external_url, ''), COALESCE(resource.mime_type, ''),
       COALESCE(resource.size_bytes, 0)
FROM learning.courses course
JOIN learning.chapters chapter ON chapter.course_id = course.id AND chapter.status = 'active'
JOIN learning.chapter_items item ON item.chapter_id = chapter.id AND item.item_type = 'file'
JOIN learning.course_files resource ON resource.chapter_item_id = item.id
    AND resource.status = 'active' AND resource.deleted_at IS NULL
LEFT JOIN LATERAL (
    SELECT enrollment.access_granted_at
    FROM learning.enrollments enrollment
    WHERE enrollment.account_id = $1::uuid AND enrollment.course_id = course.id
      AND enrollment.status IN ('active', 'completed') AND enrollment.revoked_at IS NULL
      AND (enrollment.access_expires_at IS NULL OR enrollment.access_expires_at > CURRENT_TIMESTAMP)
    ORDER BY enrollment.access_granted_at DESC, enrollment.id DESC LIMIT 1
) enrollment ON true
WHERE course.deleted_at IS NULL AND course.status = 'active'
  AND (course.id::text = $3 OR course.slug = $3)
  AND (item.id::text = $4 OR item.legacy_id::text = $4)
  AND resource.downloadable AND resource.scan_status = 'ready'
  AND ($2::boolean OR course.creator_id = $1::uuid OR course.teacher_id = $1::uuid OR
       enrollment.access_granted_at + make_interval(days => resource.access_after_days) <= CURRENT_TIMESTAMP)
LIMIT 1`, accountID, privileged, strings.TrimSpace(courseIdentifier), strings.TrimSpace(itemID)).Scan(
		&file.OriginalName, &file.StorageDisk, &file.StoragePath,
		&file.ExternalURL, &file.MIMEType, &file.SizeBytes,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return CourseFileDownload{}, ErrCourseFileNotFound
	}
	if err != nil {
		return CourseFileDownload{}, fmt.Errorf("load course file: %w", err)
	}
	if file.ExternalURL == "" && (file.StorageDisk == "" || file.StoragePath == "") {
		return CourseFileDownload{}, ErrCourseFileUnavailable
	}
	return file, nil
}
