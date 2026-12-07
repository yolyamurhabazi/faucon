package commerce

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const eventPassSelect = `
SELECT sale.id::text,sale.code,sale.status,
       COALESCE(ticket_translation.title,ticket_fallback.title,'Billet'),
       event_value.id::text,event_value.slug,
       COALESCE(event_translation.title,event_fallback.title,event_value.slug),
       event_value.event_type,COALESCE(event_value.thumbnail_path,''),
       COALESCE(location.address,''),event_value.timezone,event_value.starts_at,event_value.ends_at,
       sale.paid_amount_minor,sale.currency,sale.paid_at,sale.checked_in_at
FROM community.event_ticket_sales sale
JOIN community.event_tickets ticket ON ticket.id=sale.ticket_id
JOIN community.events event_value ON event_value.id=ticket.event_id
LEFT JOIN community.event_locations location ON location.event_id=event_value.id
LEFT JOIN LATERAL (SELECT title FROM community.event_ticket_translations WHERE ticket_id=ticket.id AND locale=$1 LIMIT 1) ticket_translation ON true
LEFT JOIN LATERAL (SELECT title FROM community.event_ticket_translations WHERE ticket_id=ticket.id ORDER BY (locale='en') DESC,locale LIMIT 1) ticket_fallback ON true
LEFT JOIN LATERAL (SELECT title FROM community.event_translations WHERE event_id=event_value.id AND locale=$1 LIMIT 1) event_translation ON true
LEFT JOIN LATERAL (SELECT title FROM community.event_translations WHERE event_id=event_value.id ORDER BY (locale='en') DESC,locale LIMIT 1) event_fallback ON true`

func (repository *PostgresRepository) ListEventPasses(ctx context.Context, query EventPassQuery) (EventPassPage, error) {
	if len(repository.ticketSigningKey) == 0 {
		return EventPassPage{}, ErrTicketProtection
	}
	query.Locale = normalizeLocale(query.Locale)
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 || query.PerPage > 50 {
		query.PerPage = 12
	}
	offset := (query.Page - 1) * query.PerPage
	rows, err := repository.pool.Query(ctx, eventPassSelect+`
WHERE sale.buyer_id=$2::uuid AND ($3='' OR sale.status=$3)
ORDER BY sale.paid_at DESC,sale.id DESC LIMIT $4 OFFSET $5`, query.Locale, query.AccountID, query.Status, query.PerPage, offset)
	if err != nil {
		return EventPassPage{}, err
	}
	defer rows.Close()
	items := make([]EventPass, 0, query.PerPage)
	for rows.Next() {
		item, err := repository.scanEventPass(rows)
		if err != nil {
			return EventPassPage{}, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return EventPassPage{}, err
	}
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int FROM community.event_ticket_sales WHERE buyer_id=$1::uuid AND ($2='' OR status=$2)`, query.AccountID, query.Status).Scan(&total); err != nil {
		return EventPassPage{}, err
	}
	pages := int(math.Ceil(float64(total) / float64(query.PerPage)))
	if pages < 1 {
		pages = 1
	}
	return EventPassPage{Items: items, Page: query.Page, Pages: pages, Total: total}, nil
}

func (repository *PostgresRepository) GetEventPass(ctx context.Context, accountID, identifier, locale string) (EventPass, error) {
	if len(repository.ticketSigningKey) == 0 {
		return EventPass{}, ErrTicketProtection
	}
	item, err := repository.scanEventPass(repository.pool.QueryRow(ctx, eventPassSelect+` WHERE sale.id=$2::uuid AND sale.buyer_id=$3::uuid`, normalizeLocale(locale), identifier, accountID))
	if errors.Is(err, pgx.ErrNoRows) {
		return EventPass{}, ErrNotFound
	}
	return item, err
}

type eventPassScanner interface{ Scan(...any) error }

func (repository *PostgresRepository) scanEventPass(row eventPassScanner) (EventPass, error) {
	var item EventPass
	var startsAt, endsAt, checkedInAt *time.Time
	var paidAt time.Time
	if err := row.Scan(&item.PublicID, &item.Code, &item.Status, &item.TicketTitle, &item.EventID, &item.EventSlug, &item.EventTitle,
		&item.EventType, &item.Thumbnail, &item.Location, &item.Timezone, &startsAt, &endsAt, &item.PaidAmountMinor,
		&item.Currency, &paidAt, &checkedInAt); err != nil {
		return EventPass{}, err
	}
	item.PaidAt = paidAt.UTC().Format(time.RFC3339Nano)
	item.StartsAt = optionalCommerceTime(startsAt)
	item.EndsAt = optionalCommerceTime(endsAt)
	item.CheckedInAt = optionalCommerceTime(checkedInAt)
	item.CheckedIn = checkedInAt != nil
	item.EventPath = "/events/" + item.EventSlug
	token, err := repository.eventPassToken(item.PublicID)
	if err != nil {
		return EventPass{}, err
	}
	item.QRValue = "/panel/events/check-in#event=" + item.EventID + "&ticket=" + item.PublicID + "&token=" + token
	return item, nil
}

func (repository *PostgresRepository) ListEventAttendees(ctx context.Context, query EventAttendeeQuery) (EventAttendeePage, error) {
	query.Locale = normalizeLocale(query.Locale)
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 || query.PerPage > 100 {
		query.PerPage = 30
	}
	var eventID, eventSlug, eventTitle string
	err := repository.pool.QueryRow(ctx, `
SELECT event_value.id::text,event_value.slug,COALESCE(translation.title,fallback.title,event_value.slug)
FROM community.events event_value
LEFT JOIN LATERAL (SELECT title FROM community.event_translations WHERE event_id=event_value.id AND locale=$1 LIMIT 1) translation ON true
LEFT JOIN LATERAL (SELECT title FROM community.event_translations WHERE event_id=event_value.id ORDER BY (locale='en') DESC,locale LIMIT 1) fallback ON true
WHERE event_value.deleted_at IS NULL AND (event_value.id::text=$2 OR event_value.slug=$2)
  AND (event_value.creator_id=$3::uuid OR $4::boolean)`, query.Locale, query.EventIdentifier, query.ActorID, query.AllowAdministrator).Scan(&eventID, &eventSlug, &eventTitle)
	if errors.Is(err, pgx.ErrNoRows) {
		return EventAttendeePage{}, ErrEventOrganizer
	}
	if err != nil {
		return EventAttendeePage{}, err
	}
	offset := (query.Page - 1) * query.PerPage
	rows, err := repository.pool.Query(ctx, `
SELECT sale.id::text,sale.code,sale.status,buyer.display_name,
       COALESCE(ticket_translation.title,ticket_fallback.title,'Billet'),sale.paid_at,sale.checked_in_at
FROM community.event_ticket_sales sale
JOIN identity.accounts buyer ON buyer.id=sale.buyer_id
JOIN community.event_tickets ticket ON ticket.id=sale.ticket_id
LEFT JOIN LATERAL (SELECT title FROM community.event_ticket_translations WHERE ticket_id=ticket.id AND locale=$1 LIMIT 1) ticket_translation ON true
LEFT JOIN LATERAL (SELECT title FROM community.event_ticket_translations WHERE ticket_id=ticket.id ORDER BY (locale='en') DESC,locale LIMIT 1) ticket_fallback ON true
WHERE ticket.event_id=$2::uuid
  AND ($3='' OR ($3='checked_in' AND sale.checked_in_at IS NOT NULL) OR ($3='pending' AND sale.status='active' AND sale.checked_in_at IS NULL) OR sale.status=$3)
  AND ($4='' OR buyer.display_name ILIKE '%'||$4||'%' OR sale.code ILIKE '%'||$4||'%')
ORDER BY sale.checked_in_at DESC NULLS LAST,sale.paid_at DESC,sale.id DESC
LIMIT $5 OFFSET $6`, query.Locale, eventID, query.Status, query.Search, query.PerPage, offset)
	if err != nil {
		return EventAttendeePage{}, err
	}
	defer rows.Close()
	items := make([]EventAttendee, 0, query.PerPage)
	for rows.Next() {
		var item EventAttendee
		var paidAt time.Time
		var checkedInAt *time.Time
		if err := rows.Scan(&item.TicketPublicID, &item.Code, &item.Status, &item.BuyerName, &item.TicketTitle, &paidAt, &checkedInAt); err != nil {
			return EventAttendeePage{}, err
		}
		item.PaidAt = paidAt.UTC().Format(time.RFC3339Nano)
		item.CheckedInAt = optionalCommerceTime(checkedInAt)
		item.CheckedIn = checkedInAt != nil
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return EventAttendeePage{}, err
	}
	var total int
	if err := repository.pool.QueryRow(ctx, `
SELECT count(*)::int
FROM community.event_ticket_sales sale
JOIN identity.accounts buyer ON buyer.id=sale.buyer_id
JOIN community.event_tickets ticket ON ticket.id=sale.ticket_id
WHERE ticket.event_id=$1::uuid
  AND ($2='' OR ($2='checked_in' AND sale.checked_in_at IS NOT NULL) OR ($2='pending' AND sale.status='active' AND sale.checked_in_at IS NULL) OR sale.status=$2)
  AND ($3='' OR buyer.display_name ILIKE '%'||$3||'%' OR sale.code ILIKE '%'||$3||'%')`, eventID, query.Status, query.Search).Scan(&total); err != nil {
		return EventAttendeePage{}, err
	}
	pages := int(math.Ceil(float64(total) / float64(query.PerPage)))
	if pages < 1 {
		pages = 1
	}
	return EventAttendeePage{EventID: eventID, EventSlug: eventSlug, EventTitle: eventTitle, Items: items, Page: query.Page, Pages: pages, Total: total}, nil
}

func (repository *PostgresRepository) CheckInEventTicket(ctx context.Context, command EventCheckInCommand) (EventCheckInResult, error) {
	if len(repository.ticketSigningKey) == 0 {
		return EventCheckInResult{}, ErrTicketProtection
	}
	if !repository.verifyEventPassToken(command.TicketPublicID, command.Token) {
		return EventCheckInResult{}, ErrEventTicketToken
	}
	tokenDigest := sha256.Sum256([]byte(command.Token))
	payload := map[string]any{"event_identifier": command.EventIdentifier, "ticket_public_id": command.TicketPublicID, "token_digest": hex.EncodeToString(tokenDigest[:])}
	return offlineMutation(ctx, repository.pool, "community.event_ticket.check_in", command.ActorID, command.RequestID, payload, func(tx pgx.Tx) (EventCheckInResult, error) {
		var attendee EventAttendee
		var eventID, creatorID string
		var paidAt time.Time
		var checkedInAt *time.Time
		err := tx.QueryRow(ctx, `
SELECT sale.id::text,sale.code,sale.status,buyer.display_name,
       COALESCE(ticket_translation.title,ticket_fallback.title,'Billet'),sale.paid_at,sale.checked_in_at,
       event_value.id::text,event_value.creator_id::text
FROM community.event_ticket_sales sale
JOIN identity.accounts buyer ON buyer.id=sale.buyer_id
JOIN community.event_tickets ticket ON ticket.id=sale.ticket_id
JOIN community.events event_value ON event_value.id=ticket.event_id
LEFT JOIN LATERAL (SELECT title FROM community.event_ticket_translations WHERE ticket_id=ticket.id ORDER BY (locale='fr') DESC,(locale='en') DESC,locale LIMIT 1) ticket_translation ON true
LEFT JOIN LATERAL (SELECT title FROM community.event_ticket_translations WHERE ticket_id=ticket.id ORDER BY (locale='en') DESC,locale LIMIT 1) ticket_fallback ON true
WHERE sale.id=$1::uuid AND event_value.deleted_at IS NULL
  AND (event_value.id::text=$2 OR event_value.slug=$2)
FOR UPDATE OF sale`, command.TicketPublicID, command.EventIdentifier).Scan(&attendee.TicketPublicID, &attendee.Code, &attendee.Status, &attendee.BuyerName, &attendee.TicketTitle, &paidAt, &checkedInAt, &eventID, &creatorID)
		if errors.Is(err, pgx.ErrNoRows) {
			return EventCheckInResult{}, ErrNotFound
		}
		if err != nil {
			return EventCheckInResult{}, err
		}
		if creatorID != command.ActorID && !command.AllowAdministrator {
			return EventCheckInResult{}, ErrEventOrganizer
		}
		if attendee.Status != "active" {
			return EventCheckInResult{}, ErrEventTicketState
		}
		if checkedInAt != nil {
			return EventCheckInResult{}, ErrEventTicketChecked
		}
		checkedAt := time.Now().UTC()
		if _, err := tx.Exec(ctx, `UPDATE community.event_ticket_sales SET checked_in_at=$2,checked_in_by=$3::uuid WHERE id=$1::uuid`, command.TicketPublicID, checkedAt, command.ActorID); err != nil {
			return EventCheckInResult{}, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO community.event_ticket_check_in_events(ticket_sale_id,event_id,actor_id,action,idempotency_key) VALUES($1::uuid,$2::uuid,$3::uuid,'check_in',$4::uuid)`, command.TicketPublicID, eventID, command.ActorID, command.RequestID); err != nil {
			return EventCheckInResult{}, err
		}
		if err := recordOfflineMutation(ctx, tx, command.ActorID, "event_ticket_sale", command.TicketPublicID, "event_ticket.checked_in", "EventTicketCheckedIn", map[string]any{"event_public_id": eventID, "checked_in_at": checkedAt.Format(time.RFC3339Nano)}); err != nil {
			return EventCheckInResult{}, err
		}
		attendee.PaidAt = paidAt.UTC().Format(time.RFC3339Nano)
		attendee.CheckedIn, attendee.CheckedInAt = true, optionalCommerceTime(&checkedAt)
		return EventCheckInResult{Ticket: attendee, EventID: eventID}, nil
	})
}

func (repository *PostgresRepository) eventPassToken(ticketPublicID string) (string, error) {
	if len(repository.ticketSigningKey) == 0 {
		return "", ErrTicketProtection
	}
	mac := hmac.New(sha256.New, repository.ticketSigningKey)
	_, _ = fmt.Fprintf(mac, "event-ticket-pass:v1:%s", ticketPublicID)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

func (repository *PostgresRepository) verifyEventPassToken(ticketPublicID, token string) bool {
	expected, err := repository.eventPassToken(ticketPublicID)
	if err != nil {
		return false
	}
	provided, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return false
	}
	wanted, _ := base64.RawURLEncoding.DecodeString(expected)
	return hmac.Equal(wanted, provided)
}

func optionalCommerceTime(value *time.Time) *string {
	if value == nil {
		return nil
	}
	formatted := value.UTC().Format(time.RFC3339Nano)
	return &formatted
}

func eventPassQRTokenShape(value string) bool {
	if len(value) != 43 || strings.ContainsAny(value, "=+/\r\n\x00") {
		return false
	}
	_, err := base64.RawURLEncoding.DecodeString(value)
	return err == nil
}
