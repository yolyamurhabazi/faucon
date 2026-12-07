package learning

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (repository *PostgresRepository) CreateCurriculumAssignmentResource(ctx context.Context, command CurriculumCommand, input CurriculumAssignmentResourceInput) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "assignment_resource.create", input, httpCreated, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		if err := authorizeCurriculumAssignment(ctx, tx, command, courseID); err != nil {
			return "", "", "", err
		}
		var order int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(max(display_order),0)+10 FROM learning.assignment_resources WHERE assignment_item_id=$1::uuid AND status='active' AND deleted_at IS NULL`, command.ResourceID).Scan(&order); err != nil {
			return "", "", "", err
		}
		resourceID := uuid.NewString()
		if _, err := tx.Exec(ctx, `INSERT INTO learning.assignment_resources(
id,legacy_id,assignment_item_id,creator_id,title,storage_disk,storage_path,original_name,mime_type,size_bytes,checksum_sha256,scan_status,status,display_order,created_at,updated_at)
VALUES($1::uuid,NULL,$2::uuid,$3::uuid,$4,$5,$6,$7,NULLIF($8,''),$9,NULLIF($10,''),$11,'active',$12,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`,
			resourceID, command.ResourceID, command.ActorID, input.Title, input.StorageDisk, input.StoragePath, input.OriginalName,
			input.MIMEType, input.SizeBytes, input.Checksum, input.ScanStatus, order); err != nil {
			return "", "", "", err
		}
		return resourceID, "learning_assignment_resource", "active", nil
	})
}

func (repository *PostgresRepository) UpdateCurriculumAssignmentResource(ctx context.Context, command CurriculumCommand, input CurriculumAssignmentResourceMetadataInput) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "assignment_resource.update", input, httpOK, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		result, err := tx.Exec(ctx, `UPDATE learning.assignment_resources resource SET title=$5,updated_at=CURRENT_TIMESTAMP
FROM learning.assignments assignment JOIN learning.chapter_items item ON item.id=assignment.chapter_item_id JOIN learning.chapters chapter ON chapter.id=item.chapter_id
WHERE resource.id=$1::uuid AND resource.assignment_item_id=$2::uuid AND assignment.chapter_item_id=resource.assignment_item_id
  AND chapter.course_id=$3::uuid AND assignment.status='active' AND resource.status='active' AND resource.deleted_at IS NULL
  AND ($6 OR assignment.creator_id=$4::uuid)`, command.SubresourceID, command.ResourceID, courseID, command.ActorID, input.Title, command.CanManageAll)
		if err != nil || result.RowsAffected() != 1 {
			if err == nil {
				err = ErrCurriculumResourceNotFound
			}
			return "", "", "", err
		}
		return command.SubresourceID, "learning_assignment_resource", "active", nil
	})
}

func (repository *PostgresRepository) ArchiveCurriculumAssignmentResource(ctx context.Context, command CurriculumCommand) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "assignment_resource.archive", struct{}{}, httpOK, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		result, err := tx.Exec(ctx, `UPDATE learning.assignment_resources resource SET status='inactive',deleted_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP
FROM learning.assignments assignment JOIN learning.chapter_items item ON item.id=assignment.chapter_item_id JOIN learning.chapters chapter ON chapter.id=item.chapter_id
WHERE resource.id=$1::uuid AND resource.assignment_item_id=$2::uuid AND assignment.chapter_item_id=resource.assignment_item_id
  AND chapter.course_id=$3::uuid AND assignment.status='active' AND resource.status='active' AND resource.deleted_at IS NULL
  AND ($5 OR assignment.creator_id=$4::uuid)`, command.SubresourceID, command.ResourceID, courseID, command.ActorID, command.CanManageAll)
		if err != nil || result.RowsAffected() != 1 {
			if err == nil {
				err = ErrCurriculumResourceNotFound
			}
			return "", "", "", err
		}
		return command.SubresourceID, "learning_assignment_resource", "inactive", nil
	})
}

func (repository *PostgresRepository) ReorderCurriculumAssignmentResource(ctx context.Context, command CurriculumCommand, input CurriculumAssignmentResourceMoveInput) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "assignment_resource.reorder", input, httpOK, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		if err := authorizeCurriculumAssignment(ctx, tx, command, courseID); err != nil {
			return "", "", "", err
		}
		var currentOrder int
		if err := tx.QueryRow(ctx, `SELECT display_order FROM learning.assignment_resources WHERE id=$1::uuid AND assignment_item_id=$2::uuid AND status='active' AND deleted_at IS NULL FOR UPDATE`, command.SubresourceID, command.ResourceID).Scan(&currentOrder); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return "", "", "", ErrCurriculumResourceNotFound
			}
			return "", "", "", err
		}
		comparison, ordering := "<", "DESC"
		if input.Direction == "down" {
			comparison, ordering = ">", "ASC"
		}
		var neighborID string
		var neighborOrder int
		query := fmt.Sprintf(`SELECT id::text,display_order FROM learning.assignment_resources WHERE assignment_item_id=$1::uuid AND status='active' AND deleted_at IS NULL AND (display_order,id) %s ($2,$3::uuid) ORDER BY display_order %s,id %s LIMIT 1 FOR UPDATE`, comparison, ordering, ordering)
		if err := tx.QueryRow(ctx, query, command.ResourceID, currentOrder, command.SubresourceID).Scan(&neighborID, &neighborOrder); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return "", "", "", ErrCurriculumResourceNotFound
			}
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `UPDATE learning.assignment_resources SET display_order=CASE id WHEN $1::uuid THEN $4::integer ELSE $3::integer END,updated_at=CURRENT_TIMESTAMP WHERE id IN ($1::uuid,$2::uuid)`, command.SubresourceID, neighborID, currentOrder, neighborOrder); err != nil {
			return "", "", "", err
		}
		return command.SubresourceID, "learning_assignment_resource", "active", nil
	})
}

func authorizeCurriculumAssignment(ctx context.Context, tx pgx.Tx, command CurriculumCommand, courseID string) error {
	var allowed bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(
SELECT 1 FROM learning.assignments assignment
JOIN learning.chapter_items item ON item.id=assignment.chapter_item_id
JOIN learning.chapters chapter ON chapter.id=item.chapter_id
WHERE assignment.chapter_item_id=$1::uuid AND chapter.course_id=$2::uuid AND assignment.status='active'
  AND ($4 OR assignment.creator_id=$3::uuid))`, command.ResourceID, courseID, command.ActorID, command.CanManageAll).Scan(&allowed); err != nil {
		return err
	}
	if !allowed {
		return ErrCurriculumResourceNotFound
	}
	return nil
}

func (repository *PostgresRepository) loadCurriculumAssignmentResources(ctx context.Context, querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, courseID string, curriculum *CourseCurriculum) error {
	targets := make(map[string][2]int)
	for chapterIndex := range curriculum.Chapters {
		for itemIndex := range curriculum.Chapters[chapterIndex].Items {
			item := &curriculum.Chapters[chapterIndex].Items[itemIndex]
			if item.Type == "assignment" {
				item.AssignmentResources = []CurriculumAssignmentResource{}
				targets[item.PublicID] = [2]int{chapterIndex, itemIndex}
			}
		}
	}
	if len(targets) == 0 {
		return nil
	}
	rows, err := querier.Query(ctx, `SELECT resource.assignment_item_id::text,resource.id::text,resource.title,resource.original_name,
COALESCE(resource.mime_type,''),COALESCE(resource.size_bytes,0),resource.scan_status,resource.display_order,resource.created_at
FROM learning.assignment_resources resource
JOIN learning.assignments assignment ON assignment.chapter_item_id=resource.assignment_item_id
JOIN learning.chapter_items item ON item.id=assignment.chapter_item_id
JOIN learning.chapters chapter ON chapter.id=item.chapter_id
WHERE chapter.course_id=$1::uuid AND assignment.status='active' AND resource.status='active' AND resource.deleted_at IS NULL
ORDER BY resource.assignment_item_id,resource.display_order,resource.id`, courseID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var assignmentID string
		var resource CurriculumAssignmentResource
		if err := rows.Scan(&assignmentID, &resource.PublicID, &resource.Title, &resource.OriginalName, &resource.MIMEType, &resource.SizeBytes, &resource.ScanStatus, &resource.DisplayOrder, &resource.CreatedAt); err != nil {
			return err
		}
		if resource.ScanStatus == "ready" {
			resource.DownloadPath = "/api/v3/assignments/resources/" + resource.PublicID + "/attachment"
		}
		if indexes, ok := targets[assignmentID]; ok {
			item := &curriculum.Chapters[indexes[0]].Items[indexes[1]]
			item.AssignmentResources = append(item.AssignmentResources, resource)
		}
	}
	return rows.Err()
}

func normalizeAssignmentResourceInput(input *CurriculumAssignmentResourceInput) bool {
	input.Title = strings.TrimSpace(input.Title)
	return len(input.Title) >= 1 && len(input.Title) <= 255 && input.OriginalName != "" && input.StorageDisk != "" && input.StoragePath != "" && input.SizeBytes > 0 && input.ScanStatus == "ready"
}
