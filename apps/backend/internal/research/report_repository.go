package research

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	platformdatabase "lms.local/platform/internal/platform/database"
)

func (repository *PostgresRepository) ReportResearch(ctx context.Context, command ReportCommand) (ReportMutation, error) {
	return platformdatabase.RetrySerializable(ctx, func() (ReportMutation, error) {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return ReportMutation{}, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()

		scope := "research." + command.TargetType + ".report"
		hash := researchInteractionHash(scope, command.TargetID, command.Reason, "", command.Details)
		var replay ReportMutation
		reused, err := reserveResearchInteraction(ctx, tx, scope, command.IdempotencyKey, hash, command.ActorID, &replay)
		if err != nil {
			return ReportMutation{}, err
		}
		if reused {
			replay.Reused = true
			if err := tx.Commit(ctx); err != nil {
				return ReportMutation{}, err
			}
			return replay, nil
		}

		recordID, targetOwnerID := command.TargetID, ""
		if command.TargetType == "comment" {
			err = tx.QueryRow(ctx, `SELECT comment.record_id::text,comment.author_id::text
FROM research.comments comment
WHERE comment.id=$1::uuid AND comment.status='published' AND comment.deleted_at IS NULL`, command.TargetID).Scan(&recordID, &targetOwnerID)
		} else {
			err = tx.QueryRow(ctx, `SELECT id::text,owner_id::text FROM research.records
WHERE id=$1::uuid AND status='published' AND access_level='public' AND deleted_at IS NULL`, command.TargetID).Scan(&recordID, &targetOwnerID)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return ReportMutation{}, ErrInteractionNotFound
		}
		if err != nil {
			return ReportMutation{}, err
		}
		if targetOwnerID == command.ActorID {
			return ReportMutation{}, ErrReportOwnContent
		}
		if err := repository.ensureResearchInteraction(ctx, tx, recordID, command.ActorID); err != nil {
			return ReportMutation{}, err
		}

		var exists bool
		targetColumn := "record_id"
		if command.TargetType == "comment" {
			targetColumn = "comment_id"
		}
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM research.reports
WHERE reporter_id=$1::uuid AND `+targetColumn+`=$2::uuid AND status IN ('open','reviewing','appealed'))`, command.ActorID, command.TargetID).Scan(&exists); err != nil {
			return ReportMutation{}, err
		}
		if exists {
			return ReportMutation{}, ErrReportExists
		}

		reportID := uuid.NewString()
		recordTarget, commentTarget := command.TargetID, ""
		if command.TargetType == "comment" {
			recordTarget, commentTarget = "", command.TargetID
		}
		result := ReportMutation{PublicID: reportID, Status: "open"}
		if _, err := tx.Exec(ctx, `INSERT INTO research.reports(
id,reporter_id,record_id,comment_id,reason,details,risk_score,status,idempotency_key,created_at,updated_at)
VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,NULLIF($4,'')::uuid,$5,NULLIF($6,''),$7,'open',$8::uuid,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`,
			reportID, command.ActorID, recordTarget, commentTarget, command.Reason, command.Details, researchReportRisk(command.Reason), command.IdempotencyKey); err != nil {
			return ReportMutation{}, fmt.Errorf("create Research report: %w", err)
		}
		if err := recordResearchInteraction(ctx, tx, command.ActorID, recordID, "ResearchReportCreated", "research.report.created", command.TargetType, command.TargetID, map[string]any{"reason": command.Reason, "status": "open"}); err != nil {
			return ReportMutation{}, err
		}
		if err := notifyResearchModerators(ctx, tx, recordID, reportID, command.ActorID); err != nil {
			return ReportMutation{}, err
		}
		if err := completeResearchInteraction(ctx, tx, scope, command.IdempotencyKey, result, httpStatusCreated); err != nil {
			return ReportMutation{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return ReportMutation{}, err
		}
		return result, nil
	})
}

func (repository *PostgresRepository) ListReports(ctx context.Context, query ReportQuery) (ReportPage, error) {
	page, perPage := normalizedManagedPage(query.Page, query.PerPage)
	status := strings.ToLower(strings.TrimSpace(query.Status))
	if status == "" {
		status = "open"
	}
	search := strings.TrimSpace(query.Search)
	rows, err := repository.pool.Query(ctx, moderationReportSelect+`
WHERE report.status=$2
  AND ($3::text='' OR translation.title ILIKE '%'||$3||'%' OR reporter.display_name ILIKE '%'||$3||'%' OR report.reason ILIKE '%'||$3||'%')
ORDER BY report.risk_score DESC,report.created_at,report.id LIMIT $4 OFFSET $5`, normalizeLocale(query.Locale), status, search, perPage, (page-1)*perPage)
	if err != nil {
		return ReportPage{}, fmt.Errorf("list Research reports: %w", err)
	}
	defer rows.Close()
	items := make([]ModerationReport, 0)
	total := 0
	for rows.Next() {
		item, rowTotal, err := scanModerationReport(rows)
		if err != nil {
			return ReportPage{}, err
		}
		total = rowTotal
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return ReportPage{}, err
	}
	return ReportPage{Items: items, Page: managedPageMeta(page, perPage, total)}, nil
}

func (repository *PostgresRepository) DecideReport(ctx context.Context, command ReportDecisionCommand) (ReportDecisionMutation, error) {
	return platformdatabase.RetrySerializable(ctx, func() (ReportDecisionMutation, error) {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return ReportDecisionMutation{}, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()

		const scope = "research.report.moderate"
		hash := researchInteractionHash(scope, command.ReportID, command.Action, "", command.Note)
		var replay struct {
			ReportID string `json:"report_public_id"`
			Action   string `json:"action"`
		}
		reused, err := reserveResearchInteraction(ctx, tx, scope, command.IdempotencyKey, hash, command.ModeratorID, &replay)
		if err != nil {
			return ReportDecisionMutation{}, err
		}
		if reused {
			if err := tx.Commit(ctx); err != nil {
				return ReportDecisionMutation{}, err
			}
			report, err := repository.loadModerationReport(ctx, replay.ReportID, command.Locale)
			return ReportDecisionMutation{Report: report, Action: replay.Action, Reused: true}, err
		}

		var status, directRecordID, commentID, recordID string
		err = tx.QueryRow(ctx, `SELECT report.status,COALESCE(report.record_id::text,''),COALESCE(report.comment_id::text,''),
COALESCE(report.record_id::text,(SELECT comment.record_id::text FROM research.comments comment WHERE comment.id=report.comment_id))
FROM research.reports report WHERE report.id=$1::uuid FOR UPDATE`, command.ReportID).Scan(&status, &directRecordID, &commentID, &recordID)
		_ = directRecordID
		if errors.Is(err, pgx.ErrNoRows) {
			return ReportDecisionMutation{}, ErrInteractionNotFound
		}
		if err != nil {
			return ReportDecisionMutation{}, err
		}
		if status == "resolved" || status == "dismissed" {
			return ReportDecisionMutation{}, ErrReportState
		}

		nextStatus := "reviewing"
		switch command.Action {
		case "review":
			if status == "reviewing" {
				return ReportDecisionMutation{}, ErrReportState
			}
		case "dismiss":
			nextStatus = "dismissed"
		case "resolve":
			nextStatus = "resolved"
		case "hide_comment":
			if commentID == "" {
				return ReportDecisionMutation{}, ErrReportState
			}
			nextStatus = "resolved"
			if _, err := tx.Exec(ctx, `UPDATE research.comments SET status='hidden',updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND status='published'`, commentID); err != nil {
				return ReportDecisionMutation{}, err
			}
		default:
			return ReportDecisionMutation{}, ErrReportState
		}
		if _, err := tx.Exec(ctx, `UPDATE research.reports SET status=$2,moderator_id=$3::uuid,resolution=NULLIF($4,''),updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.ReportID, nextStatus, command.ModeratorID, command.Note); err != nil {
			return ReportDecisionMutation{}, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO research.report_decisions(report_id,moderator_id,action,note,idempotency_key)
VALUES($1::uuid,$2::uuid,$3,NULLIF($4,''),$5::uuid)`, command.ReportID, command.ModeratorID, command.Action, command.Note, command.IdempotencyKey); err != nil {
			return ReportDecisionMutation{}, err
		}
		if err := recordResearchInteraction(ctx, tx, command.ModeratorID, recordID, "ResearchReportModerated", "research.report.moderated", "report", command.ReportID, map[string]any{"action": command.Action, "status": nextStatus}); err != nil {
			return ReportDecisionMutation{}, err
		}
		if err := notifyResearchReportDecision(ctx, tx, command.ReportID, command.ModeratorID, command.Action); err != nil {
			return ReportDecisionMutation{}, err
		}
		response := struct {
			ReportID string `json:"report_public_id"`
			Action   string `json:"action"`
		}{command.ReportID, command.Action}
		if err := completeResearchInteraction(ctx, tx, scope, command.IdempotencyKey, response, httpStatusOK); err != nil {
			return ReportDecisionMutation{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return ReportDecisionMutation{}, err
		}
		report, err := repository.loadModerationReport(ctx, command.ReportID, command.Locale)
		return ReportDecisionMutation{Report: report, Action: command.Action}, err
	})
}

func (repository *PostgresRepository) loadModerationReport(ctx context.Context, reportID, locale string) (ModerationReport, error) {
	row := repository.pool.QueryRow(ctx, moderationReportSelect+` WHERE report.id=$2::uuid`, normalizeLocale(locale), reportID)
	item, _, err := scanModerationReport(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return ModerationReport{}, ErrInteractionNotFound
	}
	return item, err
}

type researchReportScanner interface{ Scan(...any) error }

func scanModerationReport(row researchReportScanner) (ModerationReport, int, error) {
	var item ModerationReport
	var total int
	err := row.Scan(&item.PublicID, &item.TargetType, &item.TargetPublicID, &item.RecordPublicID,
		&item.RecordSlug, &item.RecordTitle, &item.TargetExcerpt, &item.ReporterName,
		&item.Reason, &item.Details, &item.RiskScore, &item.Status, &item.CreatedAt, &item.UpdatedAt, &total)
	return item, total, err
}

const moderationReportSelect = `SELECT report.id::text,
       CASE WHEN report.comment_id IS NULL THEN 'record' ELSE 'comment' END,
       COALESCE(report.comment_id::text,record.id::text),record.id::text,record.slug,
       translation.title,COALESCE(left(comment.body,300),''),reporter.display_name,
       report.reason,COALESCE(report.details,''),report.risk_score::int,report.status,
       report.created_at,report.updated_at,count(*) OVER()::int
FROM research.reports report
LEFT JOIN research.comments comment ON comment.id=report.comment_id
JOIN research.records record ON record.id=COALESCE(report.record_id,comment.record_id)
JOIN identity.accounts reporter ON reporter.id=report.reporter_id
JOIN LATERAL (
    SELECT value.title FROM research.record_translations value
    WHERE value.record_id=record.id
    ORDER BY CASE WHEN value.locale=$1 THEN 0 WHEN value.locale=record.language THEN 1 ELSE 2 END,value.id
    LIMIT 1
) translation ON true `

func researchReportRisk(reason string) int {
	switch reason {
	case "dangerous_link":
		return 120
	case "privacy":
		return 100
	case "harassment":
		return 80
	case "copyright":
		return 70
	case "misinformation":
		return 50
	case "spam":
		return 40
	default:
		return 20
	}
}
