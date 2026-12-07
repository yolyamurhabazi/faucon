package events

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestManagedEventEditorialWorkflowIsScopedIdempotentAndAudited(t *testing.T) {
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
	creatorID, outsiderID, adminID, categoryID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	username := "qa-event-authoring-" + suffix
	var eventID string
	defer cleanupManagedEventFixture(t, pool, creatorID, outsiderID, adminID, categoryID, &eventID)

	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,display_name,username,status,contact_verified) VALUES
($1::uuid,'QA Event Creator',$4,'active',true),($2::uuid,'QA Event Outsider',$5,'active',true),($3::uuid,'QA Event Admin',$6,'active',true)`,
		creatorID, outsiderID, adminID, username, username+"-outsider", username+"-admin"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.categories(id,legacy_id,slug,enabled) VALUES($1::uuid,$2,$3,true)`, categoryID, time.Now().UnixNano(), username); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.category_translations(category_id,legacy_id,locale,title) VALUES($1::uuid,$2,'fr','Événements QA')`, categoryID, time.Now().UnixNano()); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	starts := time.Now().UTC().Add(72 * time.Hour).Truncate(time.Second)
	ends, salesEnd := starts.Add(2*time.Hour), starts.Add(-24*time.Hour)
	capacity, limit, duration, ticketCapacity, points, discount := 100, 4, 120, 80, 25, 10
	input := ManagedEventInput{
		Type: "in_person", Title: "QA Event Authoring " + suffix, Subtitle: "Atelier sécurisé", Summary: "Résumé public",
		Description: "Description privée avant publication", SEODescription: "Événement de validation", CategoryID: categoryID,
		Capacity: &capacity, PurchaseLimit: &limit, DurationMinutes: &duration, StartsAt: &starts, EndsAt: &ends, SalesEndAt: &salesEnd,
		Timezone: "UTC", Currency: "USD", Support: true, Certificate: true,
		Tickets: []ManagedTicketInput{{Title: "Standard", Description: "Accès complet", Options: []string{"Badge", "Support"}, PriceMinor: 2500,
			Currency: "USD", Capacity: &ticketCapacity, RewardPoints: &points, DiscountPercent: &discount, Enabled: true}},
		Speakers: []ManagedSpeakerInput{{Name: "Aubin QA", JobTitle: "Ingénieur", Description: "Intervenant", ExternalURL: "https://example.test/speaker", Enabled: true}},
		Location: &ManagedLocation{Address: "Centre QA, Kinshasa", ZipCode: "00000"},
	}
	createKey := uuid.NewString()
	created, err := repository.CreateManaged(ctx, ManagedCommand{ActorID: creatorID, IdempotencyKey: createKey, Locale: "fr", Input: input})
	if err != nil || created.Reused || created.Event.Status != "draft" || len(created.Event.Tickets) != 1 || len(created.Event.Speakers) != 1 || created.Event.Location == nil {
		t.Fatalf("created=%#v err=%v", created, err)
	}
	eventID = created.Event.PublicID
	replayed, err := repository.CreateManaged(ctx, ManagedCommand{ActorID: creatorID, IdempotencyKey: createKey, Locale: "fr", Input: input})
	if err != nil || !replayed.Reused || replayed.Event.PublicID != eventID {
		t.Fatalf("create replay=%#v err=%v", replayed, err)
	}
	divergent := input
	divergent.Title = "Autre titre"
	if _, err := repository.CreateManaged(ctx, ManagedCommand{ActorID: creatorID, IdempotencyKey: createKey, Locale: "fr", Input: divergent}); !errorsIs(err, ErrManagedIdempotency) {
		t.Fatalf("divergent create err=%v", err)
	}
	if _, err := repository.FindManaged(ctx, outsiderID, eventID, "fr", false); !errorsIs(err, ErrManagedNotFound) {
		t.Fatalf("outsider event leaked: %v", err)
	}
	page, err := repository.ListManaged(ctx, ManagedQuery{ActorID: creatorID, Search: suffix, Locale: "fr"})
	if err != nil || page.Page.Total != 1 || len(page.Items) != 1 || page.Items[0].PublicID != eventID ||
		len(page.Items[0].Tickets) != 1 || len(page.Items[0].Speakers) != 1 || page.Items[0].Location == nil {
		t.Fatalf("managed page=%#v err=%v", page, err)
	}

	input.Summary = "Résumé mis à jour"
	updated, err := repository.UpdateManaged(ctx, ManagedCommand{ActorID: creatorID, Identifier: eventID, IdempotencyKey: uuid.NewString(), Locale: "fr", Input: input})
	if err != nil || updated.Event.Summary != input.Summary || updated.Event.Status != "draft" || len(updated.Event.Tickets) != 1 {
		t.Fatalf("updated=%#v err=%v", updated, err)
	}
	submitted, err := repository.SubmitManaged(ctx, ManagedCommand{ActorID: creatorID, Identifier: eventID, IdempotencyKey: uuid.NewString(), Locale: "fr"})
	if err != nil || submitted.Event.Status != "pending" || submitted.Event.SubmittedAt == nil {
		t.Fatalf("submitted=%#v err=%v", submitted, err)
	}
	if _, err := repository.UpdateManaged(ctx, ManagedCommand{ActorID: creatorID, Identifier: eventID, IdempotencyKey: uuid.NewString(), Locale: "fr", Input: input}); !errorsIs(err, ErrManagedLocked) {
		t.Fatalf("pending event update err=%v", err)
	}
	queue, err := repository.ListModeration(ctx, ModerationQuery{Status: "pending", Search: suffix, Locale: "fr"})
	if err != nil || queue.Page.Total != 1 || len(queue.Items) != 1 || queue.Items[0].PublicID != eventID ||
		len(queue.Items[0].Tickets) != 1 || len(queue.Items[0].Speakers) != 1 || queue.Items[0].Location == nil {
		t.Fatalf("moderation queue=%#v err=%v", queue, err)
	}
	moderationKey := uuid.NewString()
	approved, err := repository.Moderate(ctx, ModerationCommand{ActorID: adminID, Identifier: eventID, Decision: "approve", Reason: "Dossier complet", IdempotencyKey: moderationKey, Locale: "fr"})
	if err != nil || approved.Event.Status != "published" || approved.Event.PublishedAt == nil {
		t.Fatalf("approved=%#v err=%v", approved, err)
	}
	moderationReplay, err := repository.Moderate(ctx, ModerationCommand{ActorID: adminID, Identifier: eventID, Decision: "approve", Reason: "Dossier complet", IdempotencyKey: moderationKey, Locale: "fr"})
	if err != nil || !moderationReplay.Reused || moderationReplay.Event.Status != "published" {
		t.Fatalf("moderation replay=%#v err=%v", moderationReplay, err)
	}
	if _, err := repository.Moderate(ctx, ModerationCommand{ActorID: adminID, Identifier: eventID, Decision: "reject", Reason: "Décision divergente", IdempotencyKey: moderationKey, Locale: "fr"}); !errorsIs(err, ErrManagedIdempotency) {
		t.Fatalf("moderation divergent err=%v", err)
	}
	if _, err := repository.Moderate(ctx, ModerationCommand{ActorID: adminID, Identifier: eventID, Decision: "reject", Reason: "Trop tard", IdempotencyKey: uuid.NewString(), Locale: "fr"}); !errorsIs(err, ErrModerationState) {
		t.Fatalf("second moderation err=%v", err)
	}
	public, err := repository.Find(ctx, created.Event.Slug, "fr", outsiderID)
	if err != nil || public.PublicID != eventID || len(public.Tickets) != 1 || len(public.Speakers) != 1 || public.Location == nil {
		t.Fatalf("public=%#v err=%v", public, err)
	}

	var decisions, audits, outbox, leaks int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM community.event_editorial_decisions WHERE event_id=$1::uuid`, eventID).Scan(&decisions); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.audit_events WHERE resource_type='community_event' AND resource_public_id=$1`, eventID).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='community_event' AND aggregate_id=$1`, eventID).Scan(&outbox); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM (
SELECT changes::text value FROM platform.audit_events WHERE resource_public_id=$1
UNION ALL SELECT payload::text FROM platform.outbox_events WHERE aggregate_id=$1) leak WHERE value ILIKE '%Description privée%'`, eventID).Scan(&leaks); err != nil {
		t.Fatal(err)
	}
	if decisions != 1 || audits != 4 || outbox != 4 || leaks != 0 {
		t.Fatalf("decisions=%d audits=%d outbox=%d leaks=%d", decisions, audits, outbox, leaks)
	}
}

func cleanupManagedEventFixture(t *testing.T, pool *pgxpool.Pool, creatorID, outsiderID, adminID, categoryID string, eventID *string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		t.Logf("cleanup begin: %v", err)
		return
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('lms.event_editorial_qa_cleanup','on',true)`); err != nil {
		t.Logf("cleanup flag: %v", err)
		return
	}
	if *eventID != "" {
		_, _ = tx.Exec(ctx, `DELETE FROM community.event_editorial_decisions WHERE event_id=$1::uuid`, *eventID)
		_, _ = tx.Exec(ctx, `DELETE FROM platform.audit_events WHERE resource_type='community_event' AND resource_public_id=$1`, *eventID)
		_, _ = tx.Exec(ctx, `DELETE FROM platform.outbox_events WHERE aggregate_type='community_event' AND aggregate_id=$1`, *eventID)
		_, _ = tx.Exec(ctx, `DELETE FROM community.events WHERE id=$1::uuid`, *eventID)
	}
	_, _ = tx.Exec(ctx, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=ANY($1::uuid[])`, []string{creatorID, adminID})
	_, _ = tx.Exec(ctx, `DELETE FROM learning.categories WHERE id=$1::uuid`, categoryID)
	_, _ = tx.Exec(ctx, `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{creatorID, outsiderID, adminID})
	if err := tx.Commit(ctx); err != nil {
		t.Logf("cleanup commit: %v", err)
	}
}

func errorsIs(err, target error) bool {
	return err != nil && (err == target || strings.Contains(err.Error(), target.Error()))
}
