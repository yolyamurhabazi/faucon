package research

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestResearchReportsAreIdempotentModeratedAndRedacted(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	ownerID, reporterID, moderatorID, moderatorRoleID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	recordID, commentID := uuid.NewString(), uuid.NewString()
	suffix := fmt.Sprint(time.Now().UnixNano())
	cleanup := func() {
		cleanupCtx := context.Background()
		tx, err := pool.Begin(cleanupCtx)
		if err != nil {
			return
		}
		defer func() { _ = tx.Rollback(cleanupCtx) }()
		_, _ = tx.Exec(cleanupCtx, `SELECT set_config('lms.research_report_qa_cleanup','on',true)`)
		_, _ = tx.Exec(cleanupCtx, `DELETE FROM research.report_decisions WHERE report_id IN (SELECT id FROM research.reports WHERE record_id=$1::uuid OR comment_id IN (SELECT id FROM research.comments WHERE record_id=$1::uuid))`, recordID)
		_, _ = tx.Exec(cleanupCtx, `DELETE FROM platform.audit_events WHERE resource_type='research_record' AND resource_public_id=$1`, recordID)
		_, _ = tx.Exec(cleanupCtx, `DELETE FROM platform.outbox_events WHERE aggregate_type='research_record' AND aggregate_id=$1`, recordID)
		_, _ = tx.Exec(cleanupCtx, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=ANY($1::uuid[])`, []string{ownerID, reporterID, moderatorID})
		_, _ = tx.Exec(cleanupCtx, `DELETE FROM research.records WHERE id=$1::uuid`, recordID)
		_, _ = tx.Exec(cleanupCtx, `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{ownerID, reporterID, moderatorID})
		_, _ = tx.Exec(cleanupCtx, `DELETE FROM identity.roles WHERE id=$1::uuid`, moderatorRoleID)
		_ = tx.Commit(cleanupCtx)
	}
	cleanup()
	t.Cleanup(cleanup)

	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,username,display_name,status,contact_verified) VALUES
($1::uuid,$4,'QA Report Owner','active',true),
($2::uuid,$5,'QA Report Reporter','active',true),
($3::uuid,$6,'QA Report Moderator','active',true)`, ownerID, reporterID, moderatorID, "qa-report-owner-"+suffix, "qa-report-reporter-"+suffix, "qa-report-moderator-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES($1::uuid,$2,$3,true)`, moderatorRoleID, -time.Now().UnixNano(), "qa-report-admin-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES($1::uuid,$2::uuid,true)`, moderatorID, moderatorRoleID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO research.records(id,owner_id,slug,type,language,status,publication_claim,access_level,rights_confirmed,published_at,created_at,updated_at)
VALUES($1::uuid,$2::uuid,$3,'journal_article','fr','published','community_deposit','public',true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, recordID, ownerID, "qa-report-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO research.record_translations(record_id,locale,title,abstract) VALUES($1::uuid,'fr',$2,'Résumé public')`, recordID, "QA signalements "+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO research.comments(id,record_id,author_id,body,status,created_at,updated_at) VALUES($1::uuid,$2::uuid,$3::uuid,'Lien de commentaire à modérer','published',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, commentID, recordID, ownerID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool, "https://lms.example")
	recordKey := uuid.NewString()
	recordReport, err := repository.ReportResearch(ctx, ReportCommand{ActorID: reporterID, TargetID: recordID, TargetType: "record", Reason: "spam", Details: "Détail privé du signalement", IdempotencyKey: recordKey})
	if err != nil || recordReport.Status != "open" || recordReport.Reused {
		t.Fatalf("record report=%#v err=%v", recordReport, err)
	}
	replay, err := repository.ReportResearch(ctx, ReportCommand{ActorID: reporterID, TargetID: recordID, TargetType: "record", Reason: "spam", Details: "Détail privé du signalement", IdempotencyKey: recordKey})
	if err != nil || !replay.Reused || replay.PublicID != recordReport.PublicID {
		t.Fatalf("record report replay=%#v err=%v", replay, err)
	}
	if _, err := repository.ReportResearch(ctx, ReportCommand{ActorID: reporterID, TargetID: recordID, TargetType: "record", Reason: "privacy", Details: "Autre", IdempotencyKey: recordKey}); !errors.Is(err, ErrInteractionIdempotency) {
		t.Fatalf("divergent report replay err=%v", err)
	}
	if _, err := repository.ReportResearch(ctx, ReportCommand{ActorID: reporterID, TargetID: recordID, TargetType: "record", Reason: "privacy", IdempotencyKey: uuid.NewString()}); !errors.Is(err, ErrReportExists) {
		t.Fatalf("duplicate active report err=%v", err)
	}
	if _, err := repository.ReportResearch(ctx, ReportCommand{ActorID: ownerID, TargetID: recordID, TargetType: "record", Reason: "other", IdempotencyKey: uuid.NewString()}); !errors.Is(err, ErrReportOwnContent) {
		t.Fatalf("own content report err=%v", err)
	}

	commentReport, err := repository.ReportResearch(ctx, ReportCommand{ActorID: reporterID, TargetID: commentID, TargetType: "comment", Reason: "dangerous_link", Details: "URL potentiellement dangereuse", IdempotencyKey: uuid.NewString()})
	if err != nil || commentReport.Status != "open" {
		t.Fatalf("comment report=%#v err=%v", commentReport, err)
	}
	page, err := repository.ListReports(ctx, ReportQuery{Status: "open", Search: suffix, Locale: "fr", Page: 1, PerPage: 12})
	if err != nil || page.Page.Total != 2 || len(page.Items) != 2 || page.Items[0].PublicID != commentReport.PublicID || page.Items[0].RiskScore != 120 || page.Items[0].TargetType != "comment" {
		t.Fatalf("report queue=%#v err=%v", page, err)
	}

	decisionKey := uuid.NewString()
	decision, err := repository.DecideReport(ctx, ReportDecisionCommand{ModeratorID: moderatorID, ReportID: commentReport.PublicID, Action: "hide_comment", Note: "Lien confirmé dangereux, note privée", Locale: "fr", IdempotencyKey: decisionKey})
	if err != nil || decision.Reused || decision.Report.Status != "resolved" || decision.Action != "hide_comment" {
		t.Fatalf("decision=%#v err=%v", decision, err)
	}
	decisionReplay, err := repository.DecideReport(ctx, ReportDecisionCommand{ModeratorID: moderatorID, ReportID: commentReport.PublicID, Action: "hide_comment", Note: "Lien confirmé dangereux, note privée", Locale: "fr", IdempotencyKey: decisionKey})
	if err != nil || !decisionReplay.Reused || decisionReplay.Report.Status != "resolved" {
		t.Fatalf("decision replay=%#v err=%v", decisionReplay, err)
	}
	if _, err := repository.DecideReport(ctx, ReportDecisionCommand{ModeratorID: moderatorID, ReportID: commentReport.PublicID, Action: "dismiss", Note: "Décision opposée", Locale: "fr", IdempotencyKey: uuid.NewString()}); !errors.Is(err, ErrReportState) {
		t.Fatalf("second terminal decision err=%v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE research.report_decisions SET note='altérée' WHERE report_id=$1::uuid`, commentReport.PublicID); err == nil || !strings.Contains(err.Error(), "append-only") {
		t.Fatalf("report decision update should be refused, err=%v", err)
	}
	if _, err := repository.ToggleCommentReaction(ctx, InteractionCommand{ActorID: reporterID, TargetID: commentID, Type: "like", IdempotencyKey: uuid.NewString()}); !errors.Is(err, ErrInteractionNotFound) {
		t.Fatalf("hidden comment reaction err=%v", err)
	}

	var reports, decisions, audits, outbox, leaks, notifications, notificationLeaks int
	err = pool.QueryRow(ctx, `SELECT
(SELECT count(*) FROM research.reports WHERE record_id=$1::uuid OR comment_id=$2::uuid),
(SELECT count(*) FROM research.report_decisions decision JOIN research.reports report ON report.id=decision.report_id WHERE report.record_id=$1::uuid OR report.comment_id=$2::uuid),
(SELECT count(*) FROM platform.audit_events WHERE resource_type='research_record' AND resource_public_id=$1::text),
(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='research_record' AND aggregate_id=$1::text),
(SELECT count(*) FROM (SELECT changes::text value FROM platform.audit_events WHERE resource_public_id=$1::text UNION ALL SELECT payload::text FROM platform.outbox_events WHERE aggregate_id=$1::text) entry WHERE value ILIKE '%Détail privé%' OR value ILIKE '%note privée%')`, recordID, commentID).Scan(&reports, &decisions, &audits, &outbox, &leaks)
	if err != nil || reports != 2 || decisions != 1 || audits != 3 || outbox != 3 || leaks != 0 {
		t.Fatalf("persistence reports=%d decisions=%d audits=%d outbox=%d leaks=%d err=%v", reports, decisions, audits, outbox, leaks, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int,count(*) FILTER (WHERE title_i18n::text ILIKE '%Détail privé%' OR body_i18n::text ILIKE '%Détail privé%' OR data::text ILIKE '%Détail privé%' OR title_i18n::text ILIKE '%note privée%' OR body_i18n::text ILIKE '%note privée%' OR data::text ILIKE '%note privée%')::int
FROM platform.notifications WHERE (recipient_id=$1::uuid AND template_code='research.report.created') OR (recipient_id=$2::uuid AND template_code='research.report.decided')`, moderatorID, reporterID).Scan(&notifications, &notificationLeaks); err != nil {
		t.Fatal(err)
	}
	if notifications != 3 || notificationLeaks != 0 {
		t.Fatalf("notifications=%d notification_leaks=%d", notifications, notificationLeaks)
	}
}
