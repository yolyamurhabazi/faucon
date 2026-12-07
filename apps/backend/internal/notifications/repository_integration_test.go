package notifications

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresRepositoryNotificationWorkflow(t *testing.T) {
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

	const ownerID = "d9000000-0000-4000-8000-000000000010"
	const outsiderID = "d9000000-0000-4000-8000-000000000011"
	const firstID = "d9000000-0000-4000-8000-000000000001"
	const secondID = "d9000000-0000-4000-8000-000000000002"
	const foreignID = "d9000000-0000-4000-8000-000000000003"
	cleanup := func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.notification_receipts WHERE notification_id IN ($1::uuid,$2::uuid,$3::uuid)`, firstID, secondID, foreignID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.notifications WHERE id IN ($1::uuid,$2::uuid,$3::uuid)`, firstID, secondID, foreignID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id IN ($1::uuid,$2::uuid)`, ownerID, outsiderID)
	}
	cleanup()
	defer cleanup()
	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,legacy_id,display_name,status,email,contact_verified)
	VALUES($1::uuid,99007101,'Notification Owner','active','notification-owner@example.test',true),
	      ($2::uuid,99007102,'Notification Outsider','active','notification-outsider@example.test',true)`, ownerID, outsiderID); err != nil {
		t.Fatal(err)
	}

	_, err = pool.Exec(ctx, `INSERT INTO platform.notifications(id,legacy_id,recipient_id,category,title_i18n,body_i18n,action_url,resource_type,resource_public_id,created_at)
	VALUES
	($1::uuid,99007111,$4::uuid,'research',jsonb_build_object('fr','Nouvelle réponse','en','New reply'),jsonb_build_object('fr','Un auteur a répondu.','en','An author replied.'),'/research/example','research_record','research-one',CURRENT_TIMESTAMP-INTERVAL '1 minute'),
	($2::uuid,99007112,$4::uuid,'career',jsonb_build_object('fr','Offre adaptée','en','Matching job'),jsonb_build_object('fr','Une opportunité correspond.','en','A matching opportunity is available.'),'/jobs/example','job','job-one',CURRENT_TIMESTAMP),
	($3::uuid,99007113,$5::uuid,'general',jsonb_build_object('fr','Privée','en','Private'),jsonb_build_object('fr','Ne doit pas fuir.','en','Must not leak.'),'/panel','account','foreign',CURRENT_TIMESTAMP)`, firstID, secondID, foreignID, ownerID, outsiderID)
	if err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	page, err := repository.List(ctx, Query{AccountID: ownerID, Locale: "en-US", Status: "all", Page: 1, PerPage: 12})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || page.Pagination.Total != 2 || page.Unread != 2 || page.Items[0].Title != "Matching job" {
		t.Fatalf("unexpected initial page: %#v", page)
	}
	for _, item := range page.Items {
		if item.PublicID == foreignID || item.Body == "Must not leak." {
			t.Fatalf("foreign notification leaked: %#v", item)
		}
	}

	read, err := repository.MarkRead(ctx, ownerID, "legacy:99007111")
	if err != nil || !read.Read || read.PublicID != firstID {
		t.Fatalf("read=%#v err=%v", read, err)
	}
	readAgain, err := repository.MarkRead(ctx, ownerID, firstID)
	if err != nil || !readAgain.Read {
		t.Fatalf("idempotent read=%#v err=%v", readAgain, err)
	}
	unread, err := repository.UnreadCount(ctx, ownerID)
	if err != nil || unread != 1 {
		t.Fatalf("unread=%d err=%v", unread, err)
	}

	readPage, err := repository.List(ctx, Query{AccountID: ownerID, Locale: "fr", Status: "read", Page: 1, PerPage: 12})
	if err != nil || len(readPage.Items) != 1 || readPage.Items[0].Title != "Nouvelle réponse" {
		t.Fatalf("read page=%#v err=%v", readPage, err)
	}
	updated, err := repository.MarkAllRead(ctx, ownerID)
	if err != nil || updated != 1 {
		t.Fatalf("mark all updated=%d err=%v", updated, err)
	}
	if err := repository.Dismiss(ctx, ownerID, secondID); err != nil {
		t.Fatal(err)
	}
	visible, err := repository.List(ctx, Query{AccountID: ownerID, Locale: "fr", Status: "all", Page: 1, PerPage: 12})
	if err != nil || len(visible.Items) != 1 || visible.Items[0].PublicID != firstID || visible.Unread != 0 {
		t.Fatalf("visible=%#v err=%v", visible, err)
	}
	if _, err := repository.MarkRead(ctx, ownerID, foreignID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign read error=%v", err)
	}
	if _, err := repository.MarkRead(ctx, ownerID, "legacy:99007113"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign legacy read error=%v", err)
	}
	if err := repository.Dismiss(ctx, outsiderID, firstID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign dismiss error=%v", err)
	}
}
