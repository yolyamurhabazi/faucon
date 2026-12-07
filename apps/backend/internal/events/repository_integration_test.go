package events

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestEventVisibilityRelationsReportsAndBlocks(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	suffix := fmt.Sprint(time.Now().UnixNano())
	creatorID, viewerID, categoryID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	publicID, privateID, translationID, privateTranslationID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	ticketID, ticketTranslationID, speakerID, speakerTranslationID, locationID, blockID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.blocks WHERE id=$1::uuid`, blockID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM community.events WHERE id=ANY($1::uuid[])`, []string{publicID, privateID})
		_, _ = pool.Exec(context.Background(), `DELETE FROM learning.categories WHERE id=$1::uuid`, categoryID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{creatorID, viewerID})
	}()
	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,display_name,username,status,contact_verified) VALUES
($1::uuid,'Event Creator',$3,'active',true),($2::uuid,'Event Viewer',$4,'active',true)`, creatorID, viewerID, "event-creator-"+suffix, "event-viewer-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.categories(id,legacy_id,slug,enabled) VALUES($1::uuid,$2,$3,true)`, categoryID, time.Now().UnixNano(), "events-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.category_translations(category_id,legacy_id,locale,title) VALUES($1::uuid,$2,'fr',$3)`, categoryID, time.Now().UnixNano(), "Événements "+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.events(id,creator_id,category_id,slug,event_type,status,is_private,sales_count,capacity,duration_minutes,starts_at,ends_at,currency) VALUES
($1::uuid,$3::uuid,$4::uuid,$5,'in_person','published',false,12,100,90,CURRENT_TIMESTAMP+INTERVAL '2 day',CURRENT_TIMESTAMP+INTERVAL '2 day 90 minutes','USD'),
($2::uuid,$3::uuid,$4::uuid,$6,'online','published',true,99,10,30,CURRENT_TIMESTAMP+INTERVAL '3 day',CURRENT_TIMESTAMP+INTERVAL '3 day 30 minutes','USD')`, publicID, privateID, creatorID, categoryID, "public-event-"+suffix, "private-event-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.event_translations(id,event_id,locale,title,summary,description) VALUES
($1::uuid,$3::uuid,'fr',$5,'Résumé public','Description publique'),($2::uuid,$4::uuid,'fr',$6,'Résumé privé','Description privée')`, translationID, privateTranslationID, publicID, privateID, "Impact "+suffix, "Secret "+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.event_tickets(id,event_id,price_minor,currency,capacity,enabled,display_order) VALUES($1::uuid,$2::uuid,12500,'USD',50,true,1)`, ticketID, publicID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.event_ticket_translations(id,ticket_id,locale,title,description,options) VALUES($1::uuid,$2::uuid,'fr','Standard','Accès complet','["badge"]'::jsonb)`, ticketTranslationID, ticketID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.event_speakers(id,event_id,enabled,display_order) VALUES($1::uuid,$2::uuid,true,1)`, speakerID, publicID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.event_speaker_translations(id,speaker_id,locale,name,job_title) VALUES($1::uuid,$2::uuid,'fr','Aubin','Ingénieur')`, speakerTranslationID, speakerID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.event_locations(id,event_id,address,zip_code) VALUES($1::uuid,$2::uuid,'Kinshasa','00000')`, locationID, publicID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	page, err := repository.List(ctx, Query{Search: suffix, Type: "in_person", Timing: "upcoming", Category: "events-" + suffix, Sort: "popular", Locale: "fr"})
	if err != nil || page.Page.Total != 1 || len(page.Items) != 1 || page.Items[0].PublicID != publicID || page.Items[0].Price.MinimumMinor == nil || *page.Items[0].Price.MinimumMinor != 12500 {
		t.Fatalf("page=%#v err=%v", page, err)
	}
	detail, err := repository.Find(ctx, "public-event-"+suffix, "fr", "")
	if err != nil || len(detail.Tickets) != 1 || len(detail.Speakers) != 1 || detail.Location == nil || detail.Location.Address != "Kinshasa" || detail.Category == nil || detail.Category.PublicID != categoryID {
		t.Fatalf("detail=%#v err=%v", detail, err)
	}
	if _, err := repository.Find(ctx, "private-event-"+suffix, "fr", ""); err != ErrNotFound {
		t.Fatalf("private event leaked: %v", err)
	}
	categories, err := repository.Categories(ctx, "fr", "")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, category := range categories {
		if category.PublicID == categoryID {
			found = category.Events == 1
		}
	}
	if !found {
		t.Fatalf("event category missing: %#v", categories)
	}
	key := uuid.NewString()
	report, err := repository.Report(ctx, ReportCommand{EventID: publicID, ReporterID: viewerID, Reason: "other", Message: "Vérification du contenu", IdempotencyKey: key})
	if err != nil || report.Reused || report.Status != "open" {
		t.Fatalf("report=%#v err=%v", report, err)
	}
	replayed, err := repository.Report(ctx, ReportCommand{EventID: publicID, ReporterID: viewerID, Reason: "other", Message: "Vérification du contenu", IdempotencyKey: key})
	if err != nil || !replayed.Reused || replayed.PublicID != report.PublicID {
		t.Fatalf("replayed=%#v err=%v", replayed, err)
	}
	if _, err := repository.Report(ctx, ReportCommand{EventID: publicID, ReporterID: viewerID, Reason: "spam", Message: "Autre contenu", IdempotencyKey: key}); err != ErrIdempotencyConflict {
		t.Fatalf("idempotency conflict err=%v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.blocks(id,blocker_id,blocked_id,reason) VALUES($1::uuid,$2::uuid,$3::uuid,'event integration')`, blockID, viewerID, creatorID); err != nil {
		t.Fatal(err)
	}
	blocked, err := repository.List(ctx, Query{Search: suffix, Locale: "fr", ViewerID: viewerID})
	if err != nil || blocked.Page.Total != 0 {
		t.Fatalf("blocked event leaked page=%#v err=%v", blocked, err)
	}
	if _, err := repository.Find(ctx, publicID, "fr", viewerID); err != ErrNotFound {
		t.Fatalf("blocked detail err=%v", err)
	}
}
