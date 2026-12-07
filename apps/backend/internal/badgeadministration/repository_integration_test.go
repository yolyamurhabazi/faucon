package badgeadministration

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestBadgeAdministrationLifecycle(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	actorID, recipientID, marker := uuid.NewString(), uuid.NewString(), uuid.NewString()[:8]
	badgeID := ""
	for id, account := range map[string][2]string{actorID: {"badge-admin-" + marker + "@example.test", "QA Badge Administrator"}, recipientID: {"badge-recipient-" + marker + "@example.test", "QA Badge Recipient"}} {
		if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,$3,'active',true)`, id, account[0], account[1]); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1)`, id); err != nil {
			t.Fatal(err)
		}
	}
	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.account_badges WHERE badge_id=$1::uuid`, badgeID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.notifications WHERE recipient_id=$1::uuid AND template_code='account.badge_awarded'`, recipientID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid`, actorID)
		if badgeID != "" {
			_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type='badge_definition' AND aggregate_id=$1`, badgeID)
			_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type='account_badge' AND payload->>'account_public_id'=$1`, recipientID)
			_, _ = pool.Exec(cleanup, `DELETE FROM identity.badge_definitions WHERE id=$1::uuid`, badgeID)
		}
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{actorID, recipientID})
	}()

	repository := NewPostgresRepository(pool)
	score := 25
	createKey := uuid.NewString()
	created, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Type: "course_count", Title: "Pionnier " + marker, Description: "Premier palier de cours", ImagePath: "/store/badges/pioneer.svg", Locale: "fr", ConditionFrom: 5, ConditionTo: 9, RewardScore: &score})
	if err != nil {
		t.Fatal(err)
	}
	badgeID = created.Badge.PublicID
	if created.Badge.Version != 1 || created.Badge.Type != "course_count" || created.Badge.ConditionFrom != 5 || created.Badge.RewardScore == nil || *created.Badge.RewardScore != 25 {
		t.Fatalf("unexpected created badge: %#v", created.Badge)
	}
	replay, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Type: "course_count", Title: "Pionnier " + marker, Description: "Premier palier de cours", ImagePath: "/store/badges/pioneer.svg", Locale: "fr", ConditionFrom: 5, ConditionTo: 9, RewardScore: &score})
	if err != nil || !replay.Reused || replay.Badge.PublicID != badgeID {
		t.Fatalf("expected exact create replay: %#v %v", replay, err)
	}
	page, err := repository.List(ctx, Query{Search: marker, Type: "course_count", Locale: "fr", Page: 1, PerPage: 12})
	if err != nil || len(page.Items) != 1 || page.Items[0].Title != "Pionnier "+marker {
		t.Fatalf("unexpected badge list: %#v %v", page, err)
	}
	updateKey := uuid.NewString()
	updated, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, BadgeID: badgeID, IdempotencyKey: updateKey, ExpectedVersion: 1, Title: "Expert " + marker, Description: "Palier avancé", ImagePath: "https://cdn.example.test/badges/expert.svg", Locale: "fr", ConditionFrom: 10, ConditionTo: 20, RewardScore: nil})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Badge.Version != 2 || updated.Badge.Title != "Expert "+marker || updated.Badge.ConditionFrom != 10 || updated.Badge.RewardScore != nil {
		t.Fatalf("unexpected updated badge: %#v", updated.Badge)
	}
	_, err = repository.Update(ctx, UpdateCommand{ActorID: actorID, BadgeID: badgeID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 1, Title: "Périmé", Description: "Modification périmée", ImagePath: "/badge.svg", Locale: "fr", ConditionFrom: 11, ConditionTo: 20})
	if !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected version conflict, got %v", err)
	}
	accountBadges, err := repository.ListAccountBadges(ctx, recipientID, "fr")
	if err != nil || len(accountBadges.Awards) != 0 || len(accountBadges.Available) != 1 || accountBadges.Available[0].PublicID != badgeID {
		t.Fatalf("unexpected initial account badges: %#v %v", accountBadges, err)
	}
	awardKey := uuid.NewString()
	awarded, err := repository.Award(ctx, AwardCommand{ActorID: actorID, AccountID: recipientID, BadgeID: badgeID, IdempotencyKey: awardKey})
	if err != nil || awarded.Award.AccountID != recipientID || awarded.Award.Badge.PublicID != badgeID || awarded.Award.Source != "manual" {
		t.Fatalf("unexpected badge award: %#v %v", awarded, err)
	}
	awardReplay, err := repository.Award(ctx, AwardCommand{ActorID: actorID, AccountID: recipientID, BadgeID: badgeID, IdempotencyKey: awardKey})
	if err != nil || !awardReplay.Reused || awardReplay.Award.PublicID != awarded.Award.PublicID {
		t.Fatalf("expected exact award replay: %#v %v", awardReplay, err)
	}
	if _, err := repository.Award(ctx, AwardCommand{ActorID: actorID, AccountID: recipientID, BadgeID: badgeID, IdempotencyKey: uuid.NewString()}); !errors.Is(err, ErrAlreadyAwarded) {
		t.Fatalf("expected duplicate award rejection, got %v", err)
	}
	accountBadges, err = repository.ListAccountBadges(ctx, recipientID, "fr")
	if err != nil || len(accountBadges.Awards) != 1 || len(accountBadges.Available) != 0 || accountBadges.Awards[0].PublicID != awarded.Award.PublicID {
		t.Fatalf("unexpected awarded account badges: %#v %v", accountBadges, err)
	}
	_, err = repository.Delete(ctx, DeleteCommand{ActorID: actorID, BadgeID: badgeID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 2})
	if !errors.Is(err, ErrBadgeInUse) {
		t.Fatalf("expected badge in use, got %v", err)
	}
	revokeKey := uuid.NewString()
	revoked, err := repository.RevokeAward(ctx, RevokeAwardCommand{ActorID: actorID, AccountID: recipientID, AwardID: awarded.Award.PublicID, IdempotencyKey: revokeKey})
	if err != nil || revoked.AwardID != awarded.Award.PublicID || revoked.AccountID != recipientID {
		t.Fatalf("unexpected badge revocation: %#v %v", revoked, err)
	}
	revokeReplay, err := repository.RevokeAward(ctx, RevokeAwardCommand{ActorID: actorID, AccountID: recipientID, AwardID: awarded.Award.PublicID, IdempotencyKey: revokeKey})
	if err != nil || !revokeReplay.Reused || revokeReplay.AwardID != awarded.Award.PublicID {
		t.Fatalf("expected exact revoke replay: %#v %v", revokeReplay, err)
	}
	deleteKey := uuid.NewString()
	deleted, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, BadgeID: badgeID, IdempotencyKey: deleteKey, ExpectedVersion: 2})
	if err != nil || deleted.Type != "course_count" {
		t.Fatalf("unexpected deletion: %#v %v", deleted, err)
	}
	deletedReplay, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, BadgeID: badgeID, IdempotencyKey: deleteKey, ExpectedVersion: 2})
	if err != nil || !deletedReplay.Reused || deletedReplay.BadgeID != badgeID {
		t.Fatalf("expected exact delete replay: %#v %v", deletedReplay, err)
	}
	var audits, events int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='badge_definition'),(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='badge_definition' AND aggregate_id=$2)`, actorID, badgeID).Scan(&audits, &events); err != nil {
		t.Fatal(err)
	}
	if audits != 3 || events != 3 {
		t.Fatalf("unexpected governance counts: %d/%d", audits, events)
	}
	var awardAudits, awardEvents, notifications int
	if err := pool.QueryRow(ctx, `SELECT
(SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='account_badge'),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='account_badge' AND payload->>'account_public_id'=$2),
(SELECT count(*)::int FROM platform.notifications WHERE recipient_id=$2::uuid AND template_code='account.badge_awarded')`, actorID, recipientID).Scan(&awardAudits, &awardEvents, &notifications); err != nil {
		t.Fatal(err)
	}
	if awardAudits != 2 || awardEvents != 2 || notifications != 1 {
		t.Fatalf("unexpected award governance counts: %d/%d/%d", awardAudits, awardEvents, notifications)
	}
}
