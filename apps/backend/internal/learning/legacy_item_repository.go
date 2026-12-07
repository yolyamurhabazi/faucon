package learning

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// ResolveLegacyLearningItem authorizes the caller before translating an old
// numeric chapter-item id. Only active, canonical learning resources are
// returned; storage details and unpublished resource data never cross this
// compatibility boundary.
func (repository *PostgresRepository) ResolveLegacyLearningItem(
	ctx context.Context,
	accountID string,
	privileged bool,
	courseIdentifier string,
	legacyItemID string,
) (LegacyLearningItemReference, error) {
	var reference LegacyLearningItemReference
	err := repository.pool.QueryRow(ctx, `
SELECT course.id::text, course.slug, item.id::text, item.item_type
FROM learning.courses course
JOIN learning.chapters chapter
  ON chapter.course_id = course.id AND chapter.status = 'active'
JOIN learning.chapter_items item ON item.chapter_id = chapter.id
LEFT JOIN LATERAL (
    SELECT enrollment.id
    FROM learning.enrollments enrollment
    WHERE enrollment.account_id = $1::uuid AND enrollment.course_id = course.id
      AND enrollment.status IN ('active', 'completed') AND enrollment.revoked_at IS NULL
      AND (enrollment.access_expires_at IS NULL OR enrollment.access_expires_at > CURRENT_TIMESTAMP)
    ORDER BY enrollment.access_granted_at DESC, enrollment.id DESC
    LIMIT 1
) enrollment ON true
WHERE course.deleted_at IS NULL AND course.status = 'active'
  AND (course.id::text = $3 OR course.slug = $3)
  AND item.legacy_id::text = $4
  AND item.item_type IN ('file', 'text_lesson', 'session', 'quiz', 'assignment')
  AND ($2::boolean OR course.creator_id = $1::uuid OR course.teacher_id = $1::uuid OR enrollment.id IS NOT NULL)
  AND (
      (item.item_type = 'file' AND EXISTS (
          SELECT 1 FROM learning.course_files resource
          WHERE resource.chapter_item_id = item.id
            AND resource.status = 'active' AND resource.deleted_at IS NULL
      ))
      OR
      (item.item_type = 'text_lesson' AND EXISTS (
          SELECT 1 FROM learning.text_lessons lesson
          WHERE lesson.chapter_item_id = item.id AND lesson.status = 'active'
      ))
      OR
      (item.item_type = 'session' AND EXISTS (
          SELECT 1 FROM learning.live_sessions session
          WHERE session.chapter_item_id = item.id
            AND session.status = 'active' AND session.deleted_at IS NULL
      ))
      OR
      (item.item_type = 'quiz' AND EXISTS (
          SELECT 1 FROM learning.quizzes quiz
          WHERE quiz.chapter_item_id = item.id AND quiz.status = 'active'
      ))
      OR
      (item.item_type = 'assignment' AND EXISTS (
          SELECT 1 FROM learning.assignments assignment
          WHERE assignment.chapter_item_id = item.id AND assignment.status = 'active'
      ))
  )
LIMIT 1`, accountID, privileged, strings.TrimSpace(courseIdentifier), strings.TrimSpace(legacyItemID)).Scan(
		&reference.CoursePublicID, &reference.CourseSlug, &reference.ItemPublicID, &reference.ItemType,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return LegacyLearningItemReference{}, ErrLegacyItemNotFound
	}
	if err != nil {
		return LegacyLearningItemReference{}, fmt.Errorf("resolve legacy learning item: %w", err)
	}
	return reference, nil
}
