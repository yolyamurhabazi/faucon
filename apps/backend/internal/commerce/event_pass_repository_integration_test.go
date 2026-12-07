package commerce

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestEventPassWalletAndCheckInAreOwnerScopedAndIdempotent(t *testing.T) {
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
	t.Cleanup(pool.Close)

	suffix := fmt.Sprint(time.Now().UnixNano())
	organizerID, buyerID, outsiderID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	eventID, ticketID, saleID, refundedSaleID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	checkInKey, replayKey, refundedKey := uuid.NewString(), uuid.NewString(), uuid.NewString()
	actors := []string{organizerID, buyerID, outsiderID}
	keys := []string{checkInKey, replayKey, refundedKey}

	t.Cleanup(func() {
		cleanup := context.Background()
		steps := []struct {
			query string
			args  []any
		}{
			{`DELETE FROM community.event_ticket_check_in_events WHERE ticket_sale_id=ANY($1::uuid[])`, []any{[]string{saleID, refundedSaleID}}},
			{`DELETE FROM platform.audit_events WHERE actor_public_id=ANY($1::uuid[])`, []any{actors}},
			{`DELETE FROM platform.outbox_events WHERE aggregate_type='event_ticket_sale' AND aggregate_id=ANY($1::text[])`, []any{[]string{saleID, refundedSaleID}}},
			{`DELETE FROM platform.idempotency_keys WHERE idempotency_key=ANY($1::text[])`, []any{keys}},
			{`DELETE FROM community.event_ticket_sales WHERE id=ANY($1::uuid[])`, []any{[]string{saleID, refundedSaleID}}},
			{`DELETE FROM community.event_ticket_translations WHERE ticket_id=$1::uuid`, []any{ticketID}},
			{`DELETE FROM community.event_tickets WHERE id=$1::uuid`, []any{ticketID}},
			{`DELETE FROM community.event_translations WHERE event_id=$1::uuid`, []any{eventID}},
			{`DELETE FROM community.events WHERE id=$1::uuid`, []any{eventID}},
			{`DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []any{actors}},
		}
		for _, step := range steps {
			if _, cleanupErr := pool.Exec(cleanup, step.query, step.args...); cleanupErr != nil {
				t.Errorf("cleanup: %v", cleanupErr)
			}
		}
	})

	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
($1::uuid,$2,'Organisateur contrôle QA','active',true),
($3::uuid,$4,'Acheteur contrôle QA','active',true),
($5::uuid,$6,'Tiers contrôle QA','active',true)`, organizerID, "pass-organizer-"+suffix+"@example.test", buyerID, "pass-buyer-"+suffix+"@example.test", outsiderID, "pass-outsider-"+suffix+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.events(id,creator_id,slug,event_type,status,starts_at,ends_at,timezone,currency) VALUES($1::uuid,$2::uuid,$3,'in_person','published',CURRENT_TIMESTAMP+INTERVAL '1 day',CURRENT_TIMESTAMP+INTERVAL '1 day 2 hours','Africa/Johannesburg','USD')`, eventID, organizerID, "qa-event-pass-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.event_translations(event_id,locale,title) VALUES($1::uuid,'fr','Contrôle entrée QA')`, eventID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.event_tickets(id,event_id,price_minor,currency,enabled) VALUES($1::uuid,$2::uuid,2500,'USD',true)`, ticketID, eventID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.event_ticket_translations(ticket_id,locale,title) VALUES($1::uuid,'fr','Accès QA')`, ticketID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.event_ticket_sales(id,buyer_id,ticket_id,code,paid_amount_minor,currency,paid_at,status,refunded_at) VALUES
	($1::uuid,$2::uuid,$3::uuid,$4,2500,'USD',CURRENT_TIMESTAMP,'active',NULL),
	($5::uuid,$2::uuid,$3::uuid,$6,2500,'USD',CURRENT_TIMESTAMP,'refunded',CURRENT_TIMESTAMP)`, saleID, buyerID, ticketID, "EV-QA-"+suffix, refundedSaleID, "EV-QA-REF-"+suffix); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool, "qa-event-pass-signing-secret-at-least-32-bytes")
	passes, err := repository.ListEventPasses(ctx, EventPassQuery{AccountID: buyerID, Locale: "fr", Page: 1, PerPage: 12})
	if err != nil || passes.Total != 2 || len(passes.Items) != 2 {
		t.Fatalf("passes=%#v err=%v", passes, err)
	}
	var active EventPass
	for _, pass := range passes.Items {
		if pass.PublicID == saleID {
			active = pass
		}
	}
	if active.QRValue == "" || active.EventID != eventID || active.CheckedIn {
		t.Fatalf("active pass=%#v", active)
	}
	parsed, err := url.Parse(active.QRValue)
	if err != nil {
		t.Fatal(err)
	}
	fragment, err := url.ParseQuery(parsed.Fragment)
	if err != nil {
		t.Fatal(err)
	}
	token := fragment.Get("token")
	if fragment.Get("event") != eventID || fragment.Get("ticket") != saleID || !eventPassQRTokenShape(token) {
		t.Fatalf("QR value=%q", active.QRValue)
	}
	if _, err := repository.GetEventPass(ctx, outsiderID, saleID, "fr"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("third-party pass access=%v", err)
	}
	if _, err := repository.ListEventAttendees(ctx, EventAttendeeQuery{ActorID: outsiderID, EventIdentifier: eventID, Locale: "fr", Page: 1, PerPage: 30}); !errors.Is(err, ErrEventOrganizer) {
		t.Fatalf("third-party attendees access=%v", err)
	}
	attendees, err := repository.ListEventAttendees(ctx, EventAttendeeQuery{ActorID: organizerID, EventIdentifier: eventID, Status: "pending", Locale: "fr", Page: 1, PerPage: 30})
	if err != nil || attendees.Total != 1 || len(attendees.Items) != 1 || attendees.Items[0].BuyerName != "Acheteur contrôle QA" {
		t.Fatalf("attendees=%#v err=%v", attendees, err)
	}
	if _, err := repository.CheckInEventTicket(ctx, EventCheckInCommand{ActorID: organizerID, EventIdentifier: eventID, TicketPublicID: saleID, Token: token + "x", RequestID: uuid.NewString()}); !errors.Is(err, ErrEventTicketToken) {
		t.Fatalf("forged token=%v", err)
	}
	if _, err := repository.CheckInEventTicket(ctx, EventCheckInCommand{ActorID: outsiderID, EventIdentifier: eventID, TicketPublicID: saleID, Token: token, RequestID: uuid.NewString()}); !errors.Is(err, ErrEventOrganizer) {
		t.Fatalf("outsider check-in=%v", err)
	}
	checked, err := repository.CheckInEventTicket(ctx, EventCheckInCommand{ActorID: organizerID, EventIdentifier: eventID, TicketPublicID: saleID, Token: token, RequestID: checkInKey})
	if err != nil || !checked.Ticket.CheckedIn || checked.Ticket.CheckedInAt == nil {
		t.Fatalf("check-in=%#v err=%v", checked, err)
	}
	replayed, err := repository.CheckInEventTicket(ctx, EventCheckInCommand{ActorID: organizerID, EventIdentifier: eventID, TicketPublicID: saleID, Token: token, RequestID: checkInKey})
	if err != nil || !replayed.Ticket.CheckedIn {
		t.Fatalf("replay=%#v err=%v", replayed, err)
	}
	if _, err := repository.CheckInEventTicket(ctx, EventCheckInCommand{ActorID: organizerID, EventIdentifier: eventID, TicketPublicID: saleID, Token: token, RequestID: replayKey}); !errors.Is(err, ErrEventTicketChecked) {
		t.Fatalf("second check-in=%v", err)
	}
	refundedToken, err := repository.eventPassToken(refundedSaleID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repository.CheckInEventTicket(ctx, EventCheckInCommand{ActorID: organizerID, EventIdentifier: eventID, TicketPublicID: refundedSaleID, Token: refundedToken, RequestID: refundedKey}); !errors.Is(err, ErrEventTicketState) {
		t.Fatalf("refunded check-in=%v", err)
	}
	var history, audit int
	if err := pool.QueryRow(ctx, `SELECT
 (SELECT count(*)::int FROM community.event_ticket_check_in_events WHERE ticket_sale_id=$1::uuid),
	 (SELECT count(*)::int FROM platform.audit_events WHERE resource_type='event_ticket_sale' AND resource_public_id=$1::text)`, saleID).Scan(&history, &audit); err != nil {
		t.Fatal(err)
	}
	if history != 1 || audit != 1 {
		t.Fatalf("history=%d audit=%d", history, audit)
	}
}
