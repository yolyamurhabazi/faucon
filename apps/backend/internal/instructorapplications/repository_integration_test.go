package instructorapplications

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestInstructorApplicationWorkflowIsPrivateIdempotentAndAudited(t *testing.T) {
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

	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	ownerID, outsiderID, categoryID, packageID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	legacy := time.Now().UnixNano()
	for index, account := range []struct{ id, username string }{{ownerID, "candidate-" + suffix}, {outsiderID, "outsider-" + suffix}} {
		if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,legacy_id,display_name,username,status,contact_verified,banned) VALUES($1::uuid,$2,$3,$4,'active',true,false)`, account.id, legacy+int64(index), "QA "+account.username, account.username); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.categories(id,legacy_id,slug,enabled) VALUES($1::uuid,$2,$3,true)`, categoryID, legacy+10, "qa-domain-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.category_translations(legacy_id,category_id,locale,title) VALUES($1,$2::uuid,'fr',$3)`, legacy+11, categoryID, "Ingénierie QA "+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO identity.instructor_registration_packages(id,legacy_id,audience,duration_days,price_minor,currency,status,limits) VALUES($1::uuid,$2,'instructors',30,12500,'USD','active','{"courses_count":5}'::jsonb)`, packageID, legacy+12); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO identity.instructor_registration_package_translations(package_id,legacy_id,locale,title,description) VALUES($1::uuid,$2,'fr','Formateur Pro','Preuve QA')`, packageID, legacy+13); err != nil {
		t.Fatal(err)
	}
	defer func() {
		background := context.Background()
		_, _ = pool.Exec(background, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=ANY($1::uuid[])`, []string{ownerID, outsiderID})
		_, _ = pool.Exec(background, `DELETE FROM platform.audit_events WHERE actor_public_id=ANY($1::uuid[])`, []string{ownerID, outsiderID})
		_, _ = pool.Exec(background, `DELETE FROM platform.outbox_events WHERE payload->>'actor_public_id'=ANY($1::text[])`, []string{ownerID, outsiderID})
		_, _ = pool.Exec(background, `DELETE FROM identity.instructor_applications WHERE account_id=ANY($1::uuid[])`, []string{ownerID, outsiderID})
		_, _ = pool.Exec(background, `DELETE FROM identity.instructor_registration_packages WHERE id=$1::uuid`, packageID)
		_, _ = pool.Exec(background, `DELETE FROM learning.categories WHERE id=$1::uuid`, categoryID)
		_, _ = pool.Exec(background, `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{ownerID, outsiderID})
	}()

	repository := NewPostgresRepository(pool)
	workspace, err := repository.Workspace(ctx, ownerID, "fr", FilePolicy{MaximumBytes: 10})
	if err != nil || workspace.Application != nil || len(workspace.Categories) < 1 || len(workspace.Packages) != 1 || !workspace.PackagesEnabled || workspace.Packages[0].Title != "Formateur Pro" {
		t.Fatalf("unexpected empty workspace %#v error=%v", workspace, err)
	}
	if _, err := repository.Submit(ctx, SubmitCommand{ActorID: ownerID, IdempotencyKey: uuid.NewString()}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("submission without a draft should fail, got %v", err)
	}

	draftCommand := DraftCommand{ActorID: ownerID, IdempotencyKey: uuid.NewString(), Input: DraftInput{RequestedRole: "teacher", Description: "Expérience confidentielle", CategoryIDs: []string{categoryID}}}
	created, err := repository.SaveDraft(ctx, draftCommand)
	if err != nil {
		t.Fatal(err)
	}
	if created.Application.Status != "draft" || len(created.Application.CategoryIDs) != 1 {
		t.Fatalf("unexpected draft %#v", created)
	}
	replayed, err := repository.SaveDraft(ctx, draftCommand)
	if err != nil || !replayed.Reused || replayed.Application.PublicID != created.Application.PublicID {
		t.Fatalf("draft replay failed %#v error=%v", replayed, err)
	}
	changed := draftCommand
	changed.Input.Description = "different"
	if _, err := repository.SaveDraft(ctx, changed); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected idempotency conflict, got %v", err)
	}
	outsider, err := repository.Workspace(ctx, outsiderID, "fr", FilePolicy{})
	if err != nil || outsider.Application != nil {
		t.Fatalf("another account received the application %#v error=%v", outsider, err)
	}

	fileID := uuid.NewString()
	fileCommand := FileCommand{ActorID: ownerID, IdempotencyKey: uuid.NewString(), Input: StoredFileInput{PublicID: fileID, Purpose: "identity_scan", StorageDisk: "instructor_private", StoragePath: created.Application.PublicID + "/" + fileID + ".pdf", OriginalName: "identity-private.pdf", MIMEType: "application/pdf", Extension: "pdf", SizeBytes: 512, Checksum: strings.Repeat("a", 64), ScanStatus: "clean"}}
	withFile, err := repository.AddFile(ctx, fileCommand)
	if err != nil || len(withFile.Application.Files) != 1 || withFile.Application.Files[0].Purpose != "identity_scan" {
		t.Fatalf("document registration failed %#v error=%v", withFile, err)
	}
	fileReplay, err := repository.AddFile(ctx, fileCommand)
	if err != nil || !fileReplay.Reused || len(fileReplay.Application.Files) != 1 {
		t.Fatalf("document replay failed %#v error=%v", fileReplay, err)
	}

	submitted, err := repository.Submit(ctx, SubmitCommand{ActorID: ownerID, IdempotencyKey: uuid.NewString()})
	if err != nil || submitted.Application.Status != "pending" || submitted.Application.SubmittedAt == nil {
		t.Fatalf("submission failed %#v error=%v", submitted, err)
	}
	if _, err := repository.SaveDraft(ctx, DraftCommand{ActorID: ownerID, IdempotencyKey: uuid.NewString(), Input: draftCommand.Input}); !errors.Is(err, ErrStateConflict) {
		t.Fatalf("submitted application remained editable: %v", err)
	}
	if _, err := repository.DeleteFile(ctx, DeleteFileCommand{ActorID: outsiderID, FileID: fileID, IdempotencyKey: uuid.NewString()}); !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("cross-account document deletion did not fail safely: %v", err)
	}

	var audits, events, leaks int
	if err := pool.QueryRow(ctx, `SELECT
(SELECT count(*)::int FROM platform.audit_events WHERE resource_type='instructor_application' AND resource_public_id=$1),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='instructor_application' AND aggregate_id=$1),
(SELECT count(*)::int FROM (SELECT changes::text value FROM platform.audit_events WHERE resource_public_id=$1 UNION ALL SELECT payload::text FROM platform.outbox_events WHERE aggregate_id=$1 UNION ALL SELECT metadata::text FROM platform.outbox_events WHERE aggregate_id=$1) values WHERE value ILIKE '%identity-private.pdf%' OR value ILIKE '%Expérience confidentielle%')`, created.Application.PublicID).Scan(&audits, &events, &leaks); err != nil {
		t.Fatal(err)
	}
	if audits != 3 || events != 3 || leaks != 0 {
		t.Fatalf("unexpected governance proof audits=%d events=%d private_leaks=%d", audits, events, leaks)
	}
}

func TestInstructorApplicationAdministrationIsVersionedAuditedAndGrantsRole(t *testing.T) {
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

	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	applicantID, reviewerID, categoryID, sessionID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	legacy := time.Now().UnixNano()
	batch := &pgx.Batch{}
	batch.Queue(`INSERT INTO identity.accounts(id,legacy_id,display_name,username,email,status,contact_verified,banned) VALUES($1::uuid,$2,$3,$4,$5,'active',true,false)`, applicantID, legacy, "Candidate "+suffix, "candidate-admin-"+suffix, "candidate-"+suffix+"@example.test")
	batch.Queue(`INSERT INTO identity.accounts(id,legacy_id,display_name,username,email,status,contact_verified,banned) VALUES($1::uuid,$2,$3,$4,$5,'active',true,false)`, reviewerID, legacy+1, "Reviewer "+suffix, "reviewer-admin-"+suffix, "reviewer-"+suffix+"@example.test")
	batch.Queue(`INSERT INTO identity.account_credentials(account_id,password_hash,password_algorithm) VALUES($1::uuid,'test','unknown')`, applicantID)
	batch.Queue(`INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES($1::uuid,$2::uuid,decode(repeat('41',32),'hex'),decode(repeat('42',32),'hex'),1,CURRENT_TIMESTAMP+INTERVAL '1 hour')`, sessionID, applicantID)
	batch.Queue(`INSERT INTO learning.categories(id,legacy_id,slug,enabled) VALUES($1::uuid,$2,$3,true)`, categoryID, legacy+2, "qa-review-"+suffix)
	batch.Queue(`INSERT INTO learning.category_translations(legacy_id,category_id,locale,title) VALUES($1,$2::uuid,'fr',$3)`, legacy+3, categoryID, "Domaine modération "+suffix)
	results := pool.SendBatch(ctx, batch)
	for range 6 {
		if _, err = results.Exec(); err != nil {
			_ = results.Close()
			t.Fatal(err)
		}
	}
	if err = results.Close(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		background := context.Background()
		_, _ = pool.Exec(background, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=ANY($1::uuid[])`, []string{applicantID, reviewerID})
		_, _ = pool.Exec(background, `DELETE FROM platform.audit_events WHERE actor_public_id=ANY($1::uuid[])`, []string{applicantID, reviewerID})
		_, _ = pool.Exec(background, `DELETE FROM platform.outbox_events WHERE payload->>'actor_public_id'=ANY($1::text[])`, []string{applicantID, reviewerID})
		_, _ = pool.Exec(background, `DELETE FROM identity.instructor_applications WHERE account_id=$1::uuid`, applicantID)
		_, _ = pool.Exec(background, `DELETE FROM learning.categories WHERE id=$1::uuid`, categoryID)
		_, _ = pool.Exec(background, `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{applicantID, reviewerID})
	}()

	repository := NewPostgresRepository(pool)
	draft, err := repository.SaveDraft(ctx, DraftCommand{ActorID: applicantID, IdempotencyKey: uuid.NewString(), Input: DraftInput{RequestedRole: "teacher", Description: "Dossier privé de modération", CategoryIDs: []string{categoryID}}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = repository.AddFile(ctx, FileCommand{ActorID: applicantID, IdempotencyKey: uuid.NewString(), Input: StoredFileInput{PublicID: uuid.NewString(), Purpose: "identity_scan", StorageDisk: "instructor_private", StoragePath: draft.Application.PublicID + "/identity.pdf", OriginalName: "identity.pdf", MIMEType: "application/pdf", Extension: "pdf", SizeBytes: 512, Checksum: strings.Repeat("b", 64), ScanStatus: "clean"}})
	if err != nil {
		t.Fatal(err)
	}
	submitted, err := repository.Submit(ctx, SubmitCommand{ActorID: applicantID, IdempotencyKey: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}

	page, err := repository.ListForReview(ctx, ReviewQuery{Search: suffix, Status: "pending", RequestedRole: "teacher", Page: 1, PerPage: 12}, "fr")
	if err != nil || len(page.Items) != 1 || page.Items[0].PublicID != submitted.Application.PublicID || len(page.Items[0].CategoryTitles) != 1 || page.Items[0].Version != 3 {
		t.Fatalf("unexpected moderation page %#v error=%v", page, err)
	}
	if _, err = repository.Decide(ctx, ReviewCommand{ActorID: applicantID, ApplicationID: submitted.Application.PublicID, IdempotencyKey: uuid.NewString(), Decision: "accept", ExpectedVersion: 3}, "fr"); !errors.Is(err, ErrSelfReview) {
		t.Fatalf("self review should fail, got %v", err)
	}
	changesKey := uuid.NewString()
	changes, err := repository.Decide(ctx, ReviewCommand{ActorID: reviewerID, ApplicationID: submitted.Application.PublicID, IdempotencyKey: changesKey, Decision: "request_changes", Note: "Ajoutez une preuve plus lisible.", ExpectedVersion: 3}, "fr")
	if err != nil || changes.Application.Status != "changes_requested" || changes.Application.SubmittedAt != nil || changes.Application.Version != 4 {
		t.Fatalf("request changes failed %#v error=%v", changes, err)
	}
	replay, err := repository.Decide(ctx, ReviewCommand{ActorID: reviewerID, ApplicationID: submitted.Application.PublicID, IdempotencyKey: changesKey, Decision: "request_changes", Note: "Ajoutez une preuve plus lisible.", ExpectedVersion: 3}, "fr")
	if err != nil || !replay.Reused || replay.Application.Version != 4 {
		t.Fatalf("review replay failed %#v error=%v", replay, err)
	}
	_, err = repository.Decide(ctx, ReviewCommand{ActorID: reviewerID, ApplicationID: submitted.Application.PublicID, IdempotencyKey: changesKey, Decision: "reject", Note: "Autre décision", ExpectedVersion: 3}, "fr")
	if !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected review idempotency conflict, got %v", err)
	}

	_, err = repository.SaveDraft(ctx, DraftCommand{ActorID: applicantID, IdempotencyKey: uuid.NewString(), Input: DraftInput{RequestedRole: "teacher", Description: "Dossier corrigé", CategoryIDs: []string{categoryID}}})
	if err != nil {
		t.Fatal(err)
	}
	resubmitted, err := repository.Submit(ctx, SubmitCommand{ActorID: applicantID, IdempotencyKey: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	accepted, err := repository.Decide(ctx, ReviewCommand{ActorID: reviewerID, ApplicationID: resubmitted.Application.PublicID, IdempotencyKey: uuid.NewString(), Decision: "accept", ExpectedVersion: 6}, "fr")
	if err != nil || accepted.Application.Status != "accepted" || accepted.Application.Version != 7 || accepted.RevokedSessions != 1 {
		t.Fatalf("acceptance failed %#v error=%v", accepted, err)
	}
	_, err = repository.Decide(ctx, ReviewCommand{ActorID: reviewerID, ApplicationID: resubmitted.Application.PublicID, IdempotencyKey: uuid.NewString(), Decision: "reject", Note: "Trop tard", ExpectedVersion: 7}, "fr")
	if !errors.Is(err, ErrStateConflict) {
		t.Fatalf("accepted application changed again: %v", err)
	}

	var primaryRole string
	var authVersion, activeSessions, notifications, reviews, leaks int
	err = pool.QueryRow(ctx, `SELECT
		COALESCE((SELECT role.code::text FROM identity.account_roles link JOIN identity.roles role ON role.id=link.role_id WHERE link.account_id=$1::uuid AND link.is_primary),''),
		(SELECT auth_version FROM identity.account_credentials WHERE account_id=$1::uuid),
		(SELECT count(*)::int FROM identity.sessions WHERE account_id=$1::uuid AND revoked_at IS NULL),
		(SELECT count(*)::int FROM platform.notifications WHERE recipient_id=$1::uuid AND template_code='instructor_application.reviewed'),
		(SELECT count(*)::int FROM platform.audit_events WHERE resource_type='instructor_application' AND resource_public_id=$2 AND action IN ('identity.instructor_application.changes_requested','identity.instructor_application.accepted')),
		(SELECT count(*)::int FROM (SELECT changes::text value FROM platform.audit_events WHERE resource_public_id=$2 UNION ALL SELECT payload::text FROM platform.outbox_events WHERE aggregate_id=$2) entries WHERE value ILIKE '%Dossier privé%' OR value ILIKE '%preuve plus lisible%')`, applicantID, submitted.Application.PublicID).Scan(&primaryRole, &authVersion, &activeSessions, &notifications, &reviews, &leaks)
	if err != nil {
		t.Fatal(err)
	}
	if primaryRole != "teacher" || authVersion != 2 || activeSessions != 0 || notifications != 2 || reviews != 2 || leaks != 0 {
		t.Fatalf("unexpected review effects role=%s auth_version=%d sessions=%d notifications=%d reviews=%d leaks=%d", primaryRole, authVersion, activeSessions, notifications, reviews, leaks)
	}
}
