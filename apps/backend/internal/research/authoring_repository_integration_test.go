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
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestManagedResearchEditorialWorkflowIsScopedIdempotentAndAudited(t *testing.T) {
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
	defer pool.Close()
	suffix := fmt.Sprint(time.Now().UnixNano())
	creatorID, outsiderID, adminID, subjectID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	username := "qa-research-authoring-" + suffix
	var recordID string
	defer cleanupManagedResearchFixture(t, pool, creatorID, outsiderID, adminID, subjectID, &recordID)
	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,display_name,username,status,contact_verified) VALUES
($1::uuid,'QA Research Creator',$4,'active',true),($2::uuid,'QA Research Outsider',$5,'active',true),($3::uuid,'QA Research Admin',$6,'active',true)`, creatorID, outsiderID, adminID, username, username+"-outsider", username+"-admin"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO research.subjects(id,legacy_id,slug,active,created_at,updated_at) VALUES($1::uuid,$2,$3,true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, subjectID, time.Now().UnixNano(), username); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO research.subject_translations(legacy_id,subject_id,locale,title) VALUES($1,$2::uuid,'fr','Ingénierie QA')`, time.Now().UnixNano(), subjectID); err != nil {
		t.Fatal(err)
	}
	repository := NewPostgresRepository(pool, "https://lms.example")
	input := ManagedRecordInput{Type: "journal_article", Language: "fr", Locale: "fr", Title: "QA Research Authoring " + suffix,
		Abstract: "Résumé public", Description: "Contenu privé avant publication", Methodology: "Méthode reproductible", Results: "Résultats vérifiés",
		PublicationClaim: "community_deposit", AccessLevel: "public", RightsConfirmed: true, LicenseCode: "CC-BY-4.0",
		LicenseURL: "https://creativecommons.org/licenses/by/4.0/", PublicationDate: "2026-10-08", JournalTitle: "Revue QA",
		Volume: "1", Issue: "1", PageRange: "1-12", Country: "CD", ExternalURL: "https://example.test/research",
		SubjectIDs: []string{subjectID}, Keywords: []string{"qualité", "migration"}, Contributors: []ManagedContributorInput{{DisplayName: "Aubin QA", Role: "author", ORCID: "0000-0002-1825-0097", IsCorresponding: true,
			Affiliations: []ManagedAffiliationInput{{Name: "Université QA", Country: "CD", RORID: "05x8v3a52"}}}}, Identifiers: []ManagedIdentifierInput{{Scheme: "doi", Value: "10.1234/qa." + suffix}}}
	createKey := uuid.NewString()
	created, err := repository.CreateManaged(ctx, ManagedCommand{ActorID: creatorID, IdempotencyKey: createKey, Locale: "fr", Input: input})
	if err != nil || created.Reused || created.Record.Status != "draft" || len(created.Record.Subjects) != 1 || len(created.Record.Contributors) != 1 || len(created.Record.Identifiers) != 1 {
		t.Fatalf("created=%#v err=%v", created, err)
	}
	recordID = created.Record.PublicID
	replayed, err := repository.CreateManaged(ctx, ManagedCommand{ActorID: creatorID, IdempotencyKey: createKey, Locale: "fr", Input: input})
	if err != nil || !replayed.Reused || replayed.Record.PublicID != recordID {
		t.Fatalf("replayed=%#v err=%v", replayed, err)
	}
	divergent := input
	divergent.Title = "Titre divergent"
	if _, err := repository.CreateManaged(ctx, ManagedCommand{ActorID: creatorID, IdempotencyKey: createKey, Locale: "fr", Input: divergent}); !errors.Is(err, ErrManagedIdempotency) {
		t.Fatalf("divergent create err=%v", err)
	}
	if _, err := repository.FindManaged(ctx, outsiderID, recordID, "fr", false); !errors.Is(err, ErrManagedNotFound) {
		t.Fatalf("outsider record leaked: %v", err)
	}
	page, err := repository.ListManaged(ctx, ManagedQuery{ActorID: creatorID, Search: suffix, Locale: "fr"})
	if err != nil || page.Page.Total != 1 || len(page.Items) != 1 || len(page.Items[0].Contributors) != 1 {
		t.Fatalf("managed page=%#v err=%v", page, err)
	}
	input.Abstract = "Résumé mis à jour"
	updated, err := repository.UpdateManaged(ctx, ManagedCommand{ActorID: creatorID, Identifier: recordID, IdempotencyKey: uuid.NewString(), Locale: "fr", Input: input})
	if err != nil || updated.Record.Abstract != input.Abstract || updated.Record.Status != "draft" {
		t.Fatalf("updated=%#v err=%v", updated, err)
	}
	fileInput := ManagedFileInput{PublicID: uuid.NewString(), StorageDisk: "research_private", StoragePath: recordID + "/preuve.pdf",
		OriginalName: "preuve.pdf", MIMEType: "application/pdf", Extension: "pdf", SizeBytes: 42,
		Checksum: strings.Repeat("a", 64), Role: "primary", AccessLevel: "inherit", ScanStatus: "not_configured"}
	fileKey := uuid.NewString()
	uploaded, err := repository.CreateManagedFile(ctx, ManagedFileCommand{ActorID: creatorID, Identifier: recordID, IdempotencyKey: fileKey, MaximumFiles: 10, Input: fileInput})
	if err != nil || uploaded.Reused || uploaded.File.PublicID != fileInput.PublicID || uploaded.File.ScanStatus != "not_configured" {
		t.Fatalf("uploaded=%#v err=%v", uploaded, err)
	}
	replayInput := fileInput
	replayInput.PublicID = uuid.NewString()
	replayInput.StoragePath = recordID + "/replayed.pdf"
	uploadReplay, err := repository.CreateManagedFile(ctx, ManagedFileCommand{ActorID: creatorID, Identifier: recordID, IdempotencyKey: fileKey, MaximumFiles: 10, Input: replayInput})
	if err != nil || !uploadReplay.Reused || uploadReplay.File.PublicID != fileInput.PublicID {
		t.Fatalf("upload replay=%#v err=%v", uploadReplay, err)
	}
	if _, err := repository.CreateManagedFile(ctx, ManagedFileCommand{ActorID: creatorID, Identifier: recordID, IdempotencyKey: uuid.NewString(), MaximumFiles: 10, Input: replayInput}); !errors.Is(err, ErrManagedFileExists) {
		t.Fatalf("duplicate file err=%v", err)
	}
	withFile, err := repository.FindManaged(ctx, creatorID, recordID, "fr", false)
	if err != nil || len(withFile.Files) != 1 || withFile.Files[0].PublicID != fileInput.PublicID {
		t.Fatalf("managed file hydration=%#v err=%v", withFile.Files, err)
	}
	deleteKey := uuid.NewString()
	removed, err := repository.DeleteManagedFile(ctx, ManagedFileDeleteCommand{ActorID: creatorID, Identifier: recordID, FileID: fileInput.PublicID, IdempotencyKey: deleteKey})
	if err != nil || removed.Reused || removed.File.PublicID != fileInput.PublicID {
		t.Fatalf("removed=%#v err=%v", removed, err)
	}
	removeReplay, err := repository.DeleteManagedFile(ctx, ManagedFileDeleteCommand{ActorID: creatorID, Identifier: recordID, FileID: fileInput.PublicID, IdempotencyKey: deleteKey})
	if err != nil || !removeReplay.Reused {
		t.Fatalf("remove replay=%#v err=%v", removeReplay, err)
	}
	submitted, err := repository.SubmitManaged(ctx, ManagedCommand{ActorID: creatorID, Identifier: recordID, IdempotencyKey: uuid.NewString(), Locale: "fr"})
	if err != nil || submitted.Record.Status != "submitted" || submitted.Record.SubmittedAt == nil {
		t.Fatalf("submitted=%#v err=%v", submitted, err)
	}
	if _, err := repository.UpdateManaged(ctx, ManagedCommand{ActorID: creatorID, Identifier: recordID, IdempotencyKey: uuid.NewString(), Locale: "fr", Input: input}); !errors.Is(err, ErrManagedLocked) {
		t.Fatalf("submitted update err=%v", err)
	}
	if _, err := repository.CreateManagedFile(ctx, ManagedFileCommand{ActorID: creatorID, Identifier: recordID, IdempotencyKey: uuid.NewString(), MaximumFiles: 10, Input: replayInput}); !errors.Is(err, ErrManagedLocked) {
		t.Fatalf("submitted file upload err=%v", err)
	}
	queue, err := repository.ListModeration(ctx, ModerationQuery{Status: "submitted", Search: suffix, Locale: "fr"})
	if err != nil || queue.Page.Total != 1 || len(queue.Items) != 1 || queue.Items[0].PublicID != recordID || len(queue.Items[0].Subjects) != 1 {
		t.Fatalf("queue=%#v err=%v", queue, err)
	}
	moderationKey := uuid.NewString()
	approved, err := repository.Moderate(ctx, ModerationCommand{ActorID: adminID, Identifier: recordID, Decision: "approve", Reason: "Métadonnées complètes", IdempotencyKey: moderationKey, Locale: "fr"})
	if err != nil || approved.Record.Status != "published" || approved.Record.PublishedAt == nil {
		t.Fatalf("approved=%#v err=%v", approved, err)
	}
	moderationReplay, err := repository.Moderate(ctx, ModerationCommand{ActorID: adminID, Identifier: recordID, Decision: "approve", Reason: "Métadonnées complètes", IdempotencyKey: moderationKey, Locale: "fr"})
	if err != nil || !moderationReplay.Reused {
		t.Fatalf("moderation replay=%#v err=%v", moderationReplay, err)
	}
	if _, err := repository.Moderate(ctx, ModerationCommand{ActorID: adminID, Identifier: recordID, Decision: "reject", Reason: "Divergent", IdempotencyKey: moderationKey, Locale: "fr"}); !errors.Is(err, ErrManagedIdempotency) {
		t.Fatalf("divergent moderation err=%v", err)
	}
	public, err := repository.FindPublic(ctx, recordID, "fr")
	if err != nil || public.PublicID != recordID || len(public.Contributors) != 1 || public.Description != "Contenu privé avant publication" {
		t.Fatalf("public=%#v err=%v", public, err)
	}
	var decisions, audits, outbox, leaks, versions int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM research.editorial_decisions WHERE record_id=$1::uuid`, recordID).Scan(&decisions); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.audit_events WHERE resource_type='research_record' AND resource_public_id=$1`, recordID).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='research_record' AND aggregate_id=$1`, recordID).Scan(&outbox); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM research.versions WHERE record_id=$1::uuid`, recordID).Scan(&versions); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM (SELECT changes::text value FROM platform.audit_events WHERE resource_public_id=$1 UNION ALL SELECT payload::text FROM platform.outbox_events WHERE aggregate_id=$1) leak WHERE value ILIKE '%Contenu privé%'`, recordID).Scan(&leaks); err != nil {
		t.Fatal(err)
	}
	if decisions != 2 || audits != 6 || outbox != 6 || versions != 1 || leaks != 0 {
		t.Fatalf("decisions=%d audits=%d outbox=%d versions=%d leaks=%d", decisions, audits, outbox, versions, leaks)
	}
}

func cleanupManagedResearchFixture(t *testing.T, pool *pgxpool.Pool, creatorID, outsiderID, adminID, subjectID string, recordID *string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		t.Logf("cleanup begin: %v", err)
		return
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('lms.research_editorial_qa_cleanup','on',true)`); err != nil {
		t.Logf("cleanup flag: %v", err)
		return
	}
	if *recordID != "" {
		_, _ = tx.Exec(ctx, `DELETE FROM research.editorial_decisions WHERE record_id=$1::uuid`, *recordID)
		_, _ = tx.Exec(ctx, `DELETE FROM platform.audit_events WHERE resource_type='research_record' AND resource_public_id=$1`, *recordID)
		_, _ = tx.Exec(ctx, `DELETE FROM platform.outbox_events WHERE aggregate_type='research_record' AND aggregate_id=$1`, *recordID)
		_, _ = tx.Exec(ctx, `DELETE FROM research.records WHERE id=$1::uuid`, *recordID)
	}
	_, _ = tx.Exec(ctx, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=ANY($1::uuid[])`, []string{creatorID, adminID})
	_, _ = tx.Exec(ctx, `DELETE FROM research.subjects WHERE id=$1::uuid`, subjectID)
	_, _ = tx.Exec(ctx, `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{creatorID, outsiderID, adminID})
	if err := tx.Commit(ctx); err != nil {
		t.Logf("cleanup commit: %v", err)
	}
}
