package meetingpackages

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestMeetingPackageLifecycleIsScopedIdempotentAndProtectsSales(t *testing.T) {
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
	teacherID, otherTeacherID, learnerID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	legacyBase := time.Now().UnixNano()
	for index, account := range []struct{ id, name, username string }{
		{teacherID, "Package Teacher", "package-teacher-" + suffix},
		{otherTeacherID, "Other Package Teacher", "other-package-teacher-" + suffix},
		{learnerID, "Package Learner", "package-learner-" + suffix},
	} {
		if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,legacy_id,display_name,username,status,contact_verified,banned)
VALUES($1::uuid,$2,$3,$4,'active',true,false)`, account.id, legacyBase+int64(index), account.name, account.username); err != nil {
			t.Fatal(err)
		}
	}
	var packageID, saleID string
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.blocks WHERE blocker_id=$1::uuid OR blocked_id=$1::uuid`, learnerID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM learning.meeting_package_sales WHERE id=$1::uuid`, nullUUID(saleID))
		_, _ = pool.Exec(context.Background(), `DELETE FROM learning.meeting_packages WHERE creator_id IN ($1::uuid,$2::uuid)`, teacherID, otherTeacherID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ($1::uuid,$2::uuid)`, teacherID, otherTeacherID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE actor_public_id IN ($1::uuid,$2::uuid)`, teacherID, otherTeacherID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE payload->>'actor_public_id' IN ($1,$2)`, teacherID, otherTeacherID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id IN ($1::uuid,$2::uuid,$3::uuid)`, teacherID, otherTeacherID, learnerID)
	}()

	repository := NewPostgresRepository(pool, "http://lms.test", "meeting-package-test-encryption-key-with-at-least-32-characters")
	empty, err := repository.List(ctx, teacherID, "fr")
	if err != nil || empty.Summary.Total != 0 || len(empty.Items) != 0 {
		t.Fatalf("unexpected empty package workspace %#v error=%v", empty, err)
	}

	price := int64(12000)
	discount := 25
	createCommand := UpsertCommand{ActorID: teacherID, IdempotencyKey: uuid.NewString(), Locale: "fr", Title: "Accompagnement carrière " + suffix,
		IconPath: "/store/package.svg", DurationQuantity: 6, DurationUnit: "week", SessionCount: 4,
		SessionDurationMinutes: 60, Currency: "USD", PriceMinor: &price, DiscountPercent: &discount, Enabled: true}
	created, err := repository.Create(ctx, createCommand)
	if err != nil || created.Package == nil {
		t.Fatalf("create package result=%#v error=%v", created, err)
	}
	packageID = created.Package.PublicID
	if created.Package.DiscountedPriceMinor == nil || *created.Package.DiscountedPriceMinor != 9000 || created.Package.Title != createCommand.Title {
		t.Fatalf("unexpected created package %#v", created.Package)
	}
	catalog, err := repository.Catalog(ctx, CatalogQuery{Locale: "fr", Search: suffix, Pricing: "paid", Sort: "price_asc", Page: 1, PerPage: 12})
	if err != nil || catalog.Total != 1 || len(catalog.Items) != 1 || catalog.Items[0].PublicID != packageID || catalog.Items[0].PriceMinor != 9000 || catalog.Items[0].Creator.PublicID != teacherID {
		t.Fatalf("unexpected public catalog %#v error=%v", catalog, err)
	}
	blockID := uuid.NewString()
	if _, err = pool.Exec(ctx, `INSERT INTO professional.blocks(id,blocker_id,blocked_id,reason) VALUES($1::uuid,$2::uuid,$3::uuid,'meeting package catalog integration')`, blockID, learnerID, teacherID); err != nil {
		t.Fatal(err)
	}
	blockedCatalog, err := repository.Catalog(ctx, CatalogQuery{Locale: "fr", Search: suffix, ViewerID: learnerID, Page: 1, PerPage: 12})
	if err != nil || blockedCatalog.Total != 0 || len(blockedCatalog.Items) != 0 {
		t.Fatalf("blocked meeting package leaked %#v error=%v", blockedCatalog, err)
	}
	if _, err = pool.Exec(ctx, `DELETE FROM professional.blocks WHERE id=$1::uuid`, blockID); err != nil {
		t.Fatal(err)
	}
	replayed, err := repository.Create(ctx, createCommand)
	if err != nil || !replayed.Reused || replayed.Package == nil || replayed.Package.PublicID != packageID {
		t.Fatalf("create replay result=%#v error=%v", replayed, err)
	}
	changedCreate := createCommand
	changedCreate.Title = "Autre titre"
	if _, err = repository.Create(ctx, changedCreate); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected create idempotency conflict, got %v", err)
	}

	otherWorkspace, err := repository.List(ctx, otherTeacherID, "fr")
	if err != nil || otherWorkspace.Summary.Total != 0 {
		t.Fatalf("cross-account package data leaked %#v error=%v", otherWorkspace, err)
	}
	updateCommand := createCommand
	updateCommand.PackageID, updateCommand.IdempotencyKey, updateCommand.Title, updateCommand.Enabled = packageID, uuid.NewString(), "Coaching professionnel", false
	updated, err := repository.Update(ctx, updateCommand)
	if err != nil || updated.Package == nil || updated.Package.Title != "Coaching professionnel" || updated.Package.Enabled {
		t.Fatalf("update package result=%#v error=%v", updated, err)
	}
	hiddenCatalog, err := repository.Catalog(ctx, CatalogQuery{Locale: "fr", Search: "Coaching", Page: 1, PerPage: 12})
	if err != nil || hiddenCatalog.Total != 0 || len(hiddenCatalog.Items) != 0 {
		t.Fatalf("disabled package leaked in catalog %#v error=%v", hiddenCatalog, err)
	}
	updateCommand.ActorID, updateCommand.IdempotencyKey = otherTeacherID, uuid.NewString()
	if _, err = repository.Update(ctx, updateCommand); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-account update did not fail safely: %v", err)
	}

	saleID = uuid.NewString()
	if _, err = pool.Exec(ctx, `INSERT INTO learning.meeting_package_sales(id,meeting_package_id,learner_id,session_duration_minutes,currency,paid_amount_minor,paid_at,expires_at)
VALUES($1::uuid,$2::uuid,$3::uuid,60,'USD',9000,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP+INTERVAL '6 weeks')`, saleID, packageID, learnerID); err != nil {
		t.Fatal(err)
	}
	sessionIDs := make([]string, 0, 4)
	for index := 1; index <= 4; index++ {
		status, scheduled, finishedAt := "draft", any(nil), any(nil)
		if index == 1 {
			status, scheduled = "active", time.Now().UTC().Add(24*time.Hour)
		}
		if index == 2 {
			status, scheduled, finishedAt = "finished", time.Now().UTC().Add(-24*time.Hour), time.Now().UTC()
		}
		sessionID := uuid.NewString()
		sessionIDs = append(sessionIDs, sessionID)
		if _, err = pool.Exec(ctx, `INSERT INTO learning.meeting_package_sessions(id,meeting_package_sale_id,creator_id,sequence_number,scheduled_at,duration_minutes,status,finished_at,finished_by)
VALUES($1::uuid,$2::uuid,$3::uuid,$4,$5,60,$6::varchar,$7,CASE WHEN $6::varchar='finished' THEN $3::uuid ELSE NULL END)`,
			sessionID, saleID, teacherID, index, scheduled, status, finishedAt); err != nil {
			t.Fatal(err)
		}
	}
	sold, err := repository.ListSales(ctx, SalesQuery{AccountID: teacherID, View: SoldView, Locale: "fr", Search: "Package Learner", Status: "open", Page: 1, PerPage: 12})
	if err != nil || sold.Summary.Total != 1 || sold.Summary.Open != 1 || sold.Summary.PaidTotalMinor != 9000 || len(sold.Items) != 1 || sold.Items[0].Counterpart.PublicID != learnerID || sold.Items[0].FinishedSessions != 1 || sold.Items[0].ScheduledSessions != 1 || sold.Items[0].UnscheduledSessions != 2 {
		t.Fatalf("unexpected sold packages workspace %#v error=%v", sold, err)
	}
	purchased, err := repository.ListSales(ctx, SalesQuery{AccountID: learnerID, View: PurchasedView, Locale: "fr", Page: 1, PerPage: 12})
	if err != nil || purchased.Summary.Total != 1 || purchased.Summary.TotalDurationMinutes != 240 || len(purchased.Items) != 1 || purchased.Items[0].Counterpart.PublicID != teacherID || purchased.Items[0].SessionsURL != "/panel/meetings/purchased-packages/"+saleID+"/sessions" {
		t.Fatalf("unexpected purchased packages workspace %#v error=%v", purchased, err)
	}
	outsiderPurchases, err := repository.ListSales(ctx, SalesQuery{AccountID: otherTeacherID, View: PurchasedView, Locale: "fr", Page: 1, PerPage: 12})
	if err != nil || outsiderPurchases.Summary.Total != 0 || len(outsiderPurchases.Items) != 0 {
		t.Fatalf("cross-account sales leaked %#v error=%v", outsiderPurchases, err)
	}
	sessions, err := repository.ListSessions(ctx, teacherID, saleID, SoldView, "fr")
	if err != nil || len(sessions.Sessions) != 4 || sessions.Sale.Counterpart.PublicID != learnerID || !sessions.Sessions[2].Capabilities.CanSchedule {
		t.Fatalf("unexpected sold session workspace %#v error=%v", sessions, err)
	}
	if _, err = repository.ListSessions(ctx, otherTeacherID, saleID, SoldView, "fr"); !errors.Is(err, ErrSaleNotFound) {
		t.Fatalf("outsider could inspect sold sessions: %v", err)
	}
	scheduleKey := uuid.NewString()
	scheduledAt := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Second)
	scheduled, err := repository.ScheduleSession(ctx, ScheduleSessionCommand{ActorID: teacherID, SaleID: saleID, SessionID: sessionIDs[2], IdempotencyKey: scheduleKey, ScheduledAt: scheduledAt})
	if err != nil || scheduled.Reused || scheduled.Session.ScheduledAt == "" || !scheduled.Session.Capabilities.CanConfigureAccess {
		t.Fatalf("schedule session result=%#v error=%v", scheduled, err)
	}
	scheduleReplay, err := repository.ScheduleSession(ctx, ScheduleSessionCommand{ActorID: teacherID, SaleID: saleID, SessionID: sessionIDs[2], IdempotencyKey: scheduleKey, ScheduledAt: scheduledAt})
	if err != nil || !scheduleReplay.Reused {
		t.Fatalf("schedule replay result=%#v error=%v", scheduleReplay, err)
	}
	if _, err = repository.ScheduleSession(ctx, ScheduleSessionCommand{ActorID: otherTeacherID, SaleID: saleID, SessionID: sessionIDs[3], IdempotencyKey: uuid.NewString(), ScheduledAt: scheduledAt}); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("outsider scheduled a package session: %v", err)
	}
	accessKey := uuid.NewString()
	configured, err := repository.ConfigureSessionAccess(ctx, ConfigureSessionAccessCommand{ActorID: teacherID, SaleID: saleID, SessionID: sessionIDs[2], IdempotencyKey: accessKey, Link: "https://meet.example.test/package-room", Password: "secret-room-code"})
	if err != nil || configured.Reused || !configured.Session.AccessConfigured || !configured.Session.Capabilities.CanJoin || configured.Session.Status != "active" {
		t.Fatalf("configure access result=%#v error=%v", configured, err)
	}
	access, err := repository.SessionAccess(ctx, learnerID, saleID, sessionIDs[2], PurchasedView)
	if err != nil || access.Link != "https://meet.example.test/package-room" || access.Password != "secret-room-code" {
		t.Fatalf("learner access result=%#v error=%v", access, err)
	}
	if _, err = repository.SessionAccess(ctx, otherTeacherID, saleID, sessionIDs[2], PurchasedView); !errors.Is(err, ErrAccessUnavailable) {
		t.Fatalf("outsider read encrypted access: %v", err)
	}
	var storedCipher []byte
	if err = pool.QueryRow(ctx, `SELECT access_details_encrypted FROM learning.meeting_package_sessions WHERE id=$1::uuid`, sessionIDs[2]).Scan(&storedCipher); err != nil || strings.Contains(string(storedCipher), "secret-room-code") {
		t.Fatalf("meeting access was not safely encrypted: %v", err)
	}
	if _, err = pool.Exec(ctx, `UPDATE learning.meeting_package_sales SET paid_at=CURRENT_TIMESTAMP-INTERVAL '2 days',expires_at=CURRENT_TIMESTAMP-INTERVAL '1 day' WHERE id=$1::uuid`, saleID); err != nil {
		t.Fatal(err)
	}
	expired, err := repository.ListSessions(ctx, learnerID, saleID, PurchasedView, "fr")
	if err != nil || expired.Sessions[2].Capabilities.CanJoin || expired.Sessions[2].Capabilities.CanFinish {
		t.Fatalf("expired package exposed session capabilities %#v error=%v", expired.Sessions[2], err)
	}
	if _, err = repository.SessionAccess(ctx, learnerID, saleID, sessionIDs[2], PurchasedView); !errors.Is(err, ErrAccessUnavailable) {
		t.Fatalf("expired package exposed encrypted access: %v", err)
	}
	if _, err = pool.Exec(ctx, `UPDATE learning.meeting_package_sales SET paid_at=CURRENT_TIMESTAMP,expires_at=CURRENT_TIMESTAMP+INTERVAL '6 weeks' WHERE id=$1::uuid`, saleID); err != nil {
		t.Fatal(err)
	}
	finishKey := uuid.NewString()
	finished, err := repository.FinishSession(ctx, FinishSessionCommand{ActorID: learnerID, View: PurchasedView, SaleID: saleID, SessionID: sessionIDs[2], IdempotencyKey: finishKey})
	if err != nil || finished.Reused || finished.Session.Status != "finished" || finished.Session.FinishedAt == "" {
		t.Fatalf("finish session result=%#v error=%v", finished, err)
	}
	finishReplay, err := repository.FinishSession(ctx, FinishSessionCommand{ActorID: learnerID, View: PurchasedView, SaleID: saleID, SessionID: sessionIDs[2], IdempotencyKey: finishKey})
	if err != nil || !finishReplay.Reused || finishReplay.Session.Status != "finished" {
		t.Fatalf("finish replay result=%#v error=%v", finishReplay, err)
	}
	deleteCommand := DeleteCommand{ActorID: teacherID, IdempotencyKey: uuid.NewString(), PackageID: packageID}
	if _, err = repository.Delete(ctx, deleteCommand); !errors.Is(err, ErrAlreadySold) {
		t.Fatalf("sold package deletion was not protected: %v", err)
	}
	if _, err = pool.Exec(ctx, `DELETE FROM learning.meeting_package_sales WHERE id=$1::uuid`, saleID); err != nil {
		t.Fatal(err)
	}
	saleID = ""
	deleted, err := repository.Delete(ctx, deleteCommand)
	if err != nil || !deleted.Deleted || deleted.Reused {
		t.Fatalf("delete package result=%#v error=%v", deleted, err)
	}
	deleteReplay, err := repository.Delete(ctx, deleteCommand)
	if err != nil || !deleteReplay.Reused {
		t.Fatalf("delete replay result=%#v error=%v", deleteReplay, err)
	}
}

func nullUUID(value string) any {
	if value == "" {
		return nil
	}
	return value
}
