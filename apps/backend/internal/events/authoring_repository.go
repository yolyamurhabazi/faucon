package events

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	platformdatabase "lms.local/platform/internal/platform/database"
)

const (
	eventCreateScope   = "community.event.create"
	eventUpdateScope   = "community.event.update"
	eventSubmitScope   = "community.event.submit"
	eventModerateScope = "community.event.moderate"
)

type managedQueryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (repository *PostgresRepository) AuthoringOptions(ctx context.Context, locale string) (AuthoringOptions, error) {
	rows, err := repository.pool.Query(ctx, `SELECT category.id::text,COALESCE(translation.title,category.slug)
FROM learning.categories category
LEFT JOIN LATERAL(SELECT value.title FROM learning.category_translations value WHERE value.category_id=category.id
 ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
WHERE category.enabled ORDER BY category.display_order,lower(COALESCE(translation.title,category.slug)),category.id`, normalizeLocale(locale))
	if err != nil {
		return AuthoringOptions{}, fmt.Errorf("query event authoring options: %w", err)
	}
	defer rows.Close()
	categories := make([]AuthoringCategory, 0)
	for rows.Next() {
		var category AuthoringCategory
		if err := rows.Scan(&category.PublicID, &category.Title); err != nil {
			return AuthoringOptions{}, err
		}
		categories = append(categories, category)
	}
	if err := rows.Err(); err != nil {
		return AuthoringOptions{}, err
	}
	return AuthoringOptions{
		Categories: categories,
		Currencies: []string{"USD", "EUR", "CDF"},
		Types:      []string{"online", "in_person"},
		Timezones:  []string{"UTC", "Africa/Johannesburg", "Africa/Kinshasa", "Africa/Lagos", "Africa/Nairobi", "Europe/Paris"},
	}, nil
}

func (repository *PostgresRepository) ListManaged(ctx context.Context, query ManagedQuery) (ManagedPage, error) {
	page, perPage := normalizedManagedPage(query.Page, query.PerPage)
	status := strings.TrimSpace(query.Status)
	if status != "" && status != "draft" && status != "pending" && status != "published" && status != "rejected" && status != "unpublished" && status != "canceled" {
		status = ""
	}
	search := strings.TrimSpace(query.Search)
	rows, err := repository.pool.Query(ctx, managedEventSelect+`
WHERE event.deleted_at IS NULL AND event.creator_id=$2::uuid
  AND ($3::text='' OR event.status=$3)
  AND ($4::text='' OR translation.search_document @@ websearch_to_tsquery('simple',$4) OR translation.title ILIKE '%'||$4||'%')
ORDER BY event.updated_at DESC,event.id DESC LIMIT $5 OFFSET $6`, normalizeLocale(query.Locale), query.ActorID, status, search, perPage, (page-1)*perPage)
	if err != nil {
		return ManagedPage{}, fmt.Errorf("query managed events: %w", err)
	}
	items, total, err := scanManagedEvents(rows)
	if err != nil {
		return ManagedPage{}, err
	}
	if err := hydrateManagedEvents(ctx, repository.pool, items, query.Locale); err != nil {
		return ManagedPage{}, err
	}
	return ManagedPage{Items: items, Page: pageMeta(page, perPage, total)}, nil
}

func (repository *PostgresRepository) ListModeration(ctx context.Context, query ModerationQuery) (ModerationPage, error) {
	page, perPage := normalizedManagedPage(query.Page, query.PerPage)
	status := strings.TrimSpace(query.Status)
	if status == "" {
		status = "pending"
	}
	if status != "pending" && status != "published" && status != "rejected" {
		status = "pending"
	}
	search := strings.TrimSpace(query.Search)
	rows, err := repository.pool.Query(ctx, managedEventSelect+`
WHERE event.deleted_at IS NULL AND event.status=$2
  AND ($3::text='' OR translation.search_document @@ websearch_to_tsquery('simple',$3) OR translation.title ILIKE '%'||$3||'%')
ORDER BY event.submitted_at DESC NULLS LAST,event.updated_at DESC,event.id DESC LIMIT $4 OFFSET $5`, normalizeLocale(query.Locale), status, search, perPage, (page-1)*perPage)
	if err != nil {
		return ModerationPage{}, fmt.Errorf("query event moderation queue: %w", err)
	}
	items, total, err := scanManagedEvents(rows)
	if err != nil {
		return ModerationPage{}, err
	}
	if err := hydrateManagedEvents(ctx, repository.pool, items, query.Locale); err != nil {
		return ModerationPage{}, err
	}
	return ModerationPage{Items: items, Page: pageMeta(page, perPage, total)}, nil
}

func (repository *PostgresRepository) FindManaged(ctx context.Context, actorID, identifier, locale string, canManageAll bool) (ManagedEvent, error) {
	return repository.loadManagedEvent(ctx, repository.pool, actorID, identifier, locale, canManageAll)
}

func (repository *PostgresRepository) CreateManaged(ctx context.Context, command ManagedCommand) (ManagedMutation, error) {
	return platformdatabase.RetrySerializable(ctx, func() (ManagedMutation, error) {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return ManagedMutation{}, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		hash, err := managedMutationHash("create", "", command.Input)
		if err != nil {
			return ManagedMutation{}, err
		}
		storedID, reused, err := reserveManagedMutation(ctx, tx, eventCreateScope, command.IdempotencyKey, hash, command.ActorID)
		if err != nil {
			return ManagedMutation{}, err
		}
		if reused {
			return repository.replayedManagedMutation(ctx, tx, command, storedID)
		}
		if err := validateManagedCategory(ctx, tx, command.Input.CategoryID); err != nil {
			return ManagedMutation{}, err
		}
		eventID := uuid.NewString()
		slug := managedEventSlug(command.Input.Title, eventID)
		if _, err := tx.Exec(ctx, `INSERT INTO community.events(
id,legacy_id,creator_id,category_id,slug,event_type,status,is_private,thumbnail_path,cover_path,demo_video_source,demo_video_path,
capacity,purchase_limit,duration_minutes,starts_at,ends_at,sales_end_at,countdown_enabled,countdown_reference,timezone,
support_enabled,certificate_enabled,currency,created_at,updated_at)
VALUES($1::uuid,NULL,$2::uuid,NULLIF($3,'')::uuid,$4,$5,'draft',$6,NULLIF($7,''),NULLIF($8,''),NULLIF($9,''),NULLIF($10,''),
$11,$12,$13,$14,$15,$16,$17,NULLIF($18,''),$19,$20,$21,$22,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, eventID, command.ActorID,
			command.Input.CategoryID, slug, command.Input.Type, command.Input.Private, command.Input.Thumbnail, command.Input.Cover,
			command.Input.DemoVideoSource, command.Input.DemoVideo, command.Input.Capacity, command.Input.PurchaseLimit,
			command.Input.DurationMinutes, command.Input.StartsAt, command.Input.EndsAt, command.Input.SalesEndAt,
			command.Input.CountdownEnabled, command.Input.CountdownReference, command.Input.Timezone, command.Input.Support,
			command.Input.Certificate, command.Input.Currency); err != nil {
			return ManagedMutation{}, fmt.Errorf("create event draft: %w", err)
		}
		if err := replaceManagedRelations(ctx, tx, eventID, command.Locale, command.Input); err != nil {
			return ManagedMutation{}, err
		}
		if err := recordManagedMutation(ctx, tx, command.ActorID, eventID, "CommunityEventDraftCreated", "community.event.created", "draft", command.Input.Type); err != nil {
			return ManagedMutation{}, err
		}
		if err := completeManagedMutation(ctx, tx, eventCreateScope, command.IdempotencyKey, eventID, httpCreated); err != nil {
			return ManagedMutation{}, err
		}
		item, err := repository.loadManagedEvent(ctx, tx, command.ActorID, eventID, command.Locale, command.CanManageAll)
		if err != nil {
			return ManagedMutation{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return ManagedMutation{}, err
		}
		return ManagedMutation{Event: item}, nil
	})
}

const httpCreated = 201

func (repository *PostgresRepository) UpdateManaged(ctx context.Context, command ManagedCommand) (ManagedMutation, error) {
	return platformdatabase.RetrySerializable(ctx, func() (ManagedMutation, error) {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return ManagedMutation{}, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		hash, err := managedMutationHash("update", command.Identifier, command.Input)
		if err != nil {
			return ManagedMutation{}, err
		}
		storedID, reused, err := reserveManagedMutation(ctx, tx, eventUpdateScope, command.IdempotencyKey, hash, command.ActorID)
		if err != nil {
			return ManagedMutation{}, err
		}
		if reused {
			return repository.replayedManagedMutation(ctx, tx, command, storedID)
		}
		if err := validateManagedCategory(ctx, tx, command.Input.CategoryID); err != nil {
			return ManagedMutation{}, err
		}
		var eventID, status string
		var sales int64
		var economicReferences int
		err = tx.QueryRow(ctx, `SELECT event.id::text,event.status,event.sales_count,
(SELECT count(*)::int FROM community.event_tickets ticket WHERE ticket.event_id=event.id AND
 (EXISTS(SELECT 1 FROM community.event_ticket_sales sale WHERE sale.ticket_id=ticket.id) OR
  EXISTS(SELECT 1 FROM commerce.event_ticket_reservations reservation WHERE reservation.ticket_id=ticket.id)))
FROM community.events event WHERE event.deleted_at IS NULL AND (event.id::text=$1 OR event.slug=$1)
 AND ($3 OR event.creator_id=$2::uuid) FOR UPDATE`, command.Identifier, command.ActorID, command.CanManageAll).
			Scan(&eventID, &status, &sales, &economicReferences)
		if errors.Is(err, pgx.ErrNoRows) {
			return ManagedMutation{}, ErrManagedNotFound
		}
		if err != nil {
			return ManagedMutation{}, err
		}
		if status == "pending" || status == "canceled" {
			return ManagedMutation{}, ErrManagedLocked
		}
		if sales > 0 || economicReferences > 0 {
			return ManagedMutation{}, ErrManagedEconomicLocked
		}
		if _, err := tx.Exec(ctx, `UPDATE community.events SET category_id=NULLIF($2,'')::uuid,event_type=$3,status='draft',
is_private=$4,thumbnail_path=NULLIF($5,''),cover_path=NULLIF($6,''),demo_video_source=NULLIF($7,''),demo_video_path=NULLIF($8,''),
capacity=$9,purchase_limit=$10,duration_minutes=$11,starts_at=$12,ends_at=$13,sales_end_at=$14,countdown_enabled=$15,
countdown_reference=NULLIF($16,''),timezone=$17,support_enabled=$18,certificate_enabled=$19,currency=$20,
reviewer_message=NULL,reviewed_at=NULL,reviewed_by=NULL,published_at=NULL,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,
			eventID, command.Input.CategoryID, command.Input.Type, command.Input.Private, command.Input.Thumbnail, command.Input.Cover,
			command.Input.DemoVideoSource, command.Input.DemoVideo, command.Input.Capacity, command.Input.PurchaseLimit,
			command.Input.DurationMinutes, command.Input.StartsAt, command.Input.EndsAt, command.Input.SalesEndAt,
			command.Input.CountdownEnabled, command.Input.CountdownReference, command.Input.Timezone, command.Input.Support,
			command.Input.Certificate, command.Input.Currency); err != nil {
			return ManagedMutation{}, fmt.Errorf("update event draft: %w", err)
		}
		if err := replaceManagedRelations(ctx, tx, eventID, command.Locale, command.Input); err != nil {
			return ManagedMutation{}, err
		}
		if err := recordManagedMutation(ctx, tx, command.ActorID, eventID, "CommunityEventDraftUpdated", "community.event.updated", "draft", command.Input.Type); err != nil {
			return ManagedMutation{}, err
		}
		if err := completeManagedMutation(ctx, tx, eventUpdateScope, command.IdempotencyKey, eventID, 200); err != nil {
			return ManagedMutation{}, err
		}
		item, err := repository.loadManagedEvent(ctx, tx, command.ActorID, eventID, command.Locale, command.CanManageAll)
		if err != nil {
			return ManagedMutation{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return ManagedMutation{}, err
		}
		return ManagedMutation{Event: item}, nil
	})
}

func (repository *PostgresRepository) SubmitManaged(ctx context.Context, command ManagedCommand) (ManagedMutation, error) {
	return platformdatabase.RetrySerializable(ctx, func() (ManagedMutation, error) {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return ManagedMutation{}, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		hash, _ := managedMutationHash("submit", command.Identifier, ManagedEventInput{})
		storedID, reused, err := reserveManagedMutation(ctx, tx, eventSubmitScope, command.IdempotencyKey, hash, command.ActorID)
		if err != nil {
			return ManagedMutation{}, err
		}
		if reused {
			return repository.replayedManagedMutation(ctx, tx, command, storedID)
		}
		var eventID, eventType string
		err = tx.QueryRow(ctx, `SELECT event.id::text,event.event_type FROM community.events event
WHERE event.deleted_at IS NULL AND (event.id::text=$1 OR event.slug=$1) AND ($3 OR event.creator_id=$2::uuid)
 AND event.status IN('draft','rejected','unpublished')
 AND event.starts_at IS NOT NULL AND event.ends_at IS NOT NULL AND event.ends_at>event.starts_at
 AND event.sales_end_at IS NOT NULL AND event.sales_end_at<=event.starts_at
 AND event.category_id IS NOT NULL
 AND EXISTS(SELECT 1 FROM community.event_translations translation WHERE translation.event_id=event.id AND length(trim(translation.title))>=3)
 AND EXISTS(SELECT 1 FROM community.event_tickets ticket JOIN community.event_ticket_translations translation ON translation.ticket_id=ticket.id
            WHERE ticket.event_id=event.id AND ticket.enabled AND length(trim(translation.title))>=2)
 AND (event.event_type='online' OR EXISTS(SELECT 1 FROM community.event_locations location WHERE location.event_id=event.id AND length(trim(location.address))>=3))
FOR UPDATE`, command.Identifier, command.ActorID, command.CanManageAll).Scan(&eventID, &eventType)
		if errors.Is(err, pgx.ErrNoRows) {
			return ManagedMutation{}, ErrManagedIncomplete
		}
		if err != nil {
			return ManagedMutation{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE community.events SET status='pending',submitted_at=CURRENT_TIMESTAMP,
reviewer_message=NULL,reviewed_at=NULL,reviewed_by=NULL,published_at=NULL,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, eventID); err != nil {
			return ManagedMutation{}, err
		}
		if err := recordManagedMutation(ctx, tx, command.ActorID, eventID, "CommunityEventSubmitted", "community.event.submitted", "pending", eventType); err != nil {
			return ManagedMutation{}, err
		}
		if err := completeManagedMutation(ctx, tx, eventSubmitScope, command.IdempotencyKey, eventID, 200); err != nil {
			return ManagedMutation{}, err
		}
		item, err := repository.loadManagedEvent(ctx, tx, command.ActorID, eventID, command.Locale, command.CanManageAll)
		if err != nil {
			return ManagedMutation{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return ManagedMutation{}, err
		}
		return ManagedMutation{Event: item}, nil
	})
}

func (repository *PostgresRepository) Moderate(ctx context.Context, command ModerationCommand) (ManagedMutation, error) {
	return platformdatabase.RetrySerializable(ctx, func() (ManagedMutation, error) {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return ManagedMutation{}, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		hashPayload := ManagedEventInput{Title: command.Decision, Summary: command.Reason}
		hash, _ := managedMutationHash("moderate", command.Identifier, hashPayload)
		storedID, reused, err := reserveManagedMutation(ctx, tx, eventModerateScope, command.IdempotencyKey, hash, command.ActorID)
		if err != nil {
			return ManagedMutation{}, err
		}
		if reused {
			return repository.replayedManagedMutation(ctx, tx, ManagedCommand{ActorID: command.ActorID, Locale: command.Locale, CanManageAll: true}, storedID)
		}
		var eventID, eventType string
		err = tx.QueryRow(ctx, `SELECT id::text,event_type FROM community.events WHERE deleted_at IS NULL
AND (id::text=$1 OR slug=$1) AND status='pending' FOR UPDATE`, command.Identifier).Scan(&eventID, &eventType)
		if errors.Is(err, pgx.ErrNoRows) {
			return ManagedMutation{}, ErrModerationState
		}
		if err != nil {
			return ManagedMutation{}, err
		}
		status, decision := "rejected", "rejected"
		if command.Decision == "approve" {
			status, decision = "published", "approved"
		}
		if _, err := tx.Exec(ctx, `UPDATE community.events SET status=$2::varchar,reviewer_message=NULLIF($3::text,''),reviewed_at=CURRENT_TIMESTAMP,
reviewed_by=$4::uuid,published_at=CASE WHEN $2::text='published' THEN CURRENT_TIMESTAMP ELSE NULL END,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,
			eventID, status, command.Reason, command.ActorID); err != nil {
			return ManagedMutation{}, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO community.event_editorial_decisions(event_id,reviewer_id,decision,reason,idempotency_key)
VALUES($1::uuid,$2::uuid,$3,NULLIF($4,''),$5::uuid)`, eventID, command.ActorID, decision, command.Reason, command.IdempotencyKey); err != nil {
			return ManagedMutation{}, err
		}
		if err := recordManagedMutation(ctx, tx, command.ActorID, eventID, "CommunityEventModerated", "community.event.moderated", status, eventType); err != nil {
			return ManagedMutation{}, err
		}
		if err := completeManagedMutation(ctx, tx, eventModerateScope, command.IdempotencyKey, eventID, 200); err != nil {
			return ManagedMutation{}, err
		}
		item, err := repository.loadManagedEvent(ctx, tx, command.ActorID, eventID, command.Locale, true)
		if err != nil {
			return ManagedMutation{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return ManagedMutation{}, err
		}
		return ManagedMutation{Event: item}, nil
	})
}

func (repository *PostgresRepository) replayedManagedMutation(ctx context.Context, tx pgx.Tx, command ManagedCommand, storedID string) (ManagedMutation, error) {
	item, err := repository.loadManagedEvent(ctx, tx, command.ActorID, storedID, command.Locale, command.CanManageAll)
	if err != nil {
		return ManagedMutation{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ManagedMutation{}, err
	}
	return ManagedMutation{Event: item, Reused: true}, nil
}

func (repository *PostgresRepository) loadManagedEvent(ctx context.Context, querier managedQueryer, actorID, identifier, locale string, canManageAll bool) (ManagedEvent, error) {
	rows, err := querier.Query(ctx, managedEventSelect+` WHERE event.deleted_at IS NULL AND (event.id::text=$2 OR event.slug=$2)
AND ($4 OR event.creator_id=$3::uuid)`, normalizeLocale(locale), strings.TrimSpace(identifier), actorID, canManageAll)
	if err != nil {
		return ManagedEvent{}, err
	}
	items, _, err := scanManagedEvents(rows)
	if err != nil {
		return ManagedEvent{}, err
	}
	if len(items) == 0 {
		return ManagedEvent{}, ErrManagedNotFound
	}
	item := items[0]
	item.Tickets, err = managedTickets(ctx, querier, item.PublicID, locale)
	if err != nil {
		return ManagedEvent{}, err
	}
	item.Speakers, err = managedSpeakers(ctx, querier, item.PublicID, locale)
	if err != nil {
		return ManagedEvent{}, err
	}
	item.Location, err = managedLocation(ctx, querier, item.PublicID)
	if err != nil {
		return ManagedEvent{}, err
	}
	return item, nil
}

const managedEventSelect = `SELECT event.id::text,event.slug,event.status,event.event_type,
COALESCE(translation.title,''),COALESCE(translation.subtitle,''),COALESCE(translation.summary,''),
COALESCE(translation.description,''),COALESCE(translation.seo_description,''),
category.id::text,category_translation.title,COALESCE(event.thumbnail_path,''),COALESCE(event.cover_path,''),
COALESCE(event.demo_video_path,''),COALESCE(event.demo_video_source,''),event.capacity,event.purchase_limit,event.duration_minutes,
event.starts_at,event.ends_at,event.sales_end_at,event.timezone,event.is_private,event.countdown_enabled,
COALESCE(event.countdown_reference,''),event.support_enabled,event.certificate_enabled,event.currency,
COALESCE(event.reviewer_message,''),event.sales_count,event.submitted_at,event.published_at,event.created_at,event.updated_at,count(*) OVER()
FROM community.events event
LEFT JOIN LATERAL(SELECT value.title,value.subtitle,value.summary,value.description,value.seo_description,value.search_document
 FROM community.event_translations value WHERE value.event_id=event.id
 ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
LEFT JOIN learning.categories category ON category.id=event.category_id
LEFT JOIN LATERAL(SELECT value.title FROM learning.category_translations value WHERE value.category_id=category.id
 ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) category_translation ON true`

func scanManagedEvents(rows pgx.Rows) ([]ManagedEvent, int, error) {
	defer rows.Close()
	items, total := make([]ManagedEvent, 0), 0
	for rows.Next() {
		var item ManagedEvent
		var categoryID, categoryTitle *string
		if err := rows.Scan(&item.PublicID, &item.Slug, &item.Status, &item.Type, &item.Title, &item.Subtitle, &item.Summary,
			&item.Description, &item.SEODescription, &categoryID, &categoryTitle, &item.Thumbnail, &item.Cover, &item.DemoVideo,
			&item.DemoVideoSource, &item.Capacity, &item.PurchaseLimit, &item.DurationMinutes, &item.StartsAt, &item.EndsAt,
			&item.SalesEndAt, &item.Timezone, &item.Private, &item.CountdownEnabled, &item.CountdownReference,
			&item.Support, &item.Certificate, &item.Currency, &item.ReviewerMessage, &item.SalesCount, &item.SubmittedAt,
			&item.PublishedAt, &item.CreatedAt, &item.UpdatedAt, &total); err != nil {
			return nil, 0, fmt.Errorf("scan managed event: %w", err)
		}
		if categoryID != nil {
			item.Category = &AuthoringCategory{PublicID: *categoryID}
			if categoryTitle != nil {
				item.Category.Title = *categoryTitle
			}
		}
		item.Tickets, item.Speakers = []ManagedTicket{}, []ManagedSpeaker{}
		item.CanEdit = item.Status != "pending" && item.Status != "canceled" && item.SalesCount == 0
		item.CanSubmit = item.Status == "draft" || item.Status == "rejected" || item.Status == "unpublished"
		item.EditorPath = "/panel/events/" + item.PublicID + "/edit"
		item.PublicPath = "/events/" + item.Slug
		items = append(items, item)
	}
	return items, total, rows.Err()
}

// hydrateManagedEvents loads list relations in three bounded queries, regardless
// of the number of events on the page. Detail reads deliberately keep their
// simpler single-event loaders below.
func hydrateManagedEvents(ctx context.Context, querier managedQueryer, items []ManagedEvent, locale string) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(items))
	positions := make(map[string]int, len(items))
	for index := range items {
		parsed, err := uuid.Parse(items[index].PublicID)
		if err != nil {
			return fmt.Errorf("parse managed event id: %w", err)
		}
		ids = append(ids, parsed)
		positions[parsed.String()] = index
	}

	ticketRows, err := querier.Query(ctx, `SELECT ticket.event_id::text,ticket.id::text,COALESCE(translation.title,''),COALESCE(translation.description,''),
COALESCE(translation.options,'[]'::jsonb),COALESCE(ticket.icon,''),ticket.price_minor,ticket.currency,ticket.capacity,
ticket.reward_points,ticket.discount_percent,ticket.discount_starts_at,ticket.discount_ends_at,ticket.enabled,ticket.display_order
FROM community.event_tickets ticket LEFT JOIN LATERAL(SELECT value.title,value.description,value.options
 FROM community.event_ticket_translations value WHERE value.ticket_id=ticket.id
 ORDER BY (value.locale=$2) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
WHERE ticket.event_id=ANY($1::uuid[]) ORDER BY ticket.event_id,ticket.display_order,ticket.id`, ids, normalizeLocale(locale))
	if err != nil {
		return fmt.Errorf("hydrate managed event tickets: %w", err)
	}
	for ticketRows.Next() {
		var eventID string
		var item ManagedTicket
		var options []byte
		if err := ticketRows.Scan(&eventID, &item.PublicID, &item.Title, &item.Description, &options, &item.Icon, &item.PriceMinor,
			&item.Currency, &item.Capacity, &item.RewardPoints, &item.DiscountPercent, &item.DiscountStarts, &item.DiscountEnds,
			&item.Enabled, &item.DisplayOrder); err != nil {
			ticketRows.Close()
			return err
		}
		if json.Unmarshal(options, &item.Options) != nil {
			item.Options = []string{}
		}
		if index, ok := positions[eventID]; ok {
			items[index].Tickets = append(items[index].Tickets, item)
		}
	}
	if err := ticketRows.Err(); err != nil {
		ticketRows.Close()
		return err
	}
	ticketRows.Close()

	speakerRows, err := querier.Query(ctx, `SELECT speaker.event_id::text,speaker.id::text,COALESCE(translation.name,''),COALESCE(translation.job_title,''),
COALESCE(translation.description,''),COALESCE(speaker.image_path,''),COALESCE(speaker.external_url,''),speaker.enabled,speaker.display_order
FROM community.event_speakers speaker LEFT JOIN LATERAL(SELECT value.name,value.job_title,value.description
 FROM community.event_speaker_translations value WHERE value.speaker_id=speaker.id
 ORDER BY (value.locale=$2) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
WHERE speaker.event_id=ANY($1::uuid[]) ORDER BY speaker.event_id,speaker.display_order,speaker.id`, ids, normalizeLocale(locale))
	if err != nil {
		return fmt.Errorf("hydrate managed event speakers: %w", err)
	}
	for speakerRows.Next() {
		var eventID string
		var item ManagedSpeaker
		if err := speakerRows.Scan(&eventID, &item.PublicID, &item.Name, &item.JobTitle, &item.Description, &item.Image,
			&item.ExternalURL, &item.Enabled, &item.DisplayOrder); err != nil {
			speakerRows.Close()
			return err
		}
		if index, ok := positions[eventID]; ok {
			items[index].Speakers = append(items[index].Speakers, item)
		}
	}
	if err := speakerRows.Err(); err != nil {
		speakerRows.Close()
		return err
	}
	speakerRows.Close()

	locationRows, err := querier.Query(ctx, `SELECT event_id::text,COALESCE(address,''),COALESCE(zip_code,'')
FROM community.event_locations WHERE event_id=ANY($1::uuid[])`, ids)
	if err != nil {
		return fmt.Errorf("hydrate managed event locations: %w", err)
	}
	for locationRows.Next() {
		var eventID string
		var item ManagedLocation
		if err := locationRows.Scan(&eventID, &item.Address, &item.ZipCode); err != nil {
			locationRows.Close()
			return err
		}
		if index, ok := positions[eventID]; ok {
			items[index].Location = &item
		}
	}
	if err := locationRows.Err(); err != nil {
		locationRows.Close()
		return err
	}
	locationRows.Close()
	return nil
}

func managedTickets(ctx context.Context, querier managedQueryer, eventID, locale string) ([]ManagedTicket, error) {
	rows, err := querier.Query(ctx, `SELECT ticket.id::text,COALESCE(translation.title,''),COALESCE(translation.description,''),
COALESCE(translation.options,'[]'::jsonb),COALESCE(ticket.icon,''),ticket.price_minor,ticket.currency,ticket.capacity,
ticket.reward_points,ticket.discount_percent,ticket.discount_starts_at,ticket.discount_ends_at,ticket.enabled,ticket.display_order
FROM community.event_tickets ticket LEFT JOIN LATERAL(SELECT value.title,value.description,value.options
 FROM community.event_ticket_translations value WHERE value.ticket_id=ticket.id
 ORDER BY (value.locale=$2) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
WHERE ticket.event_id=$1::uuid ORDER BY ticket.display_order,ticket.id`, eventID, normalizeLocale(locale))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]ManagedTicket, 0)
	for rows.Next() {
		var item ManagedTicket
		var options []byte
		if err := rows.Scan(&item.PublicID, &item.Title, &item.Description, &options, &item.Icon, &item.PriceMinor, &item.Currency,
			&item.Capacity, &item.RewardPoints, &item.DiscountPercent, &item.DiscountStarts, &item.DiscountEnds, &item.Enabled, &item.DisplayOrder); err != nil {
			return nil, err
		}
		if json.Unmarshal(options, &item.Options) != nil {
			item.Options = []string{}
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func managedSpeakers(ctx context.Context, querier managedQueryer, eventID, locale string) ([]ManagedSpeaker, error) {
	rows, err := querier.Query(ctx, `SELECT speaker.id::text,COALESCE(translation.name,''),COALESCE(translation.job_title,''),
COALESCE(translation.description,''),COALESCE(speaker.image_path,''),COALESCE(speaker.external_url,''),speaker.enabled,speaker.display_order
FROM community.event_speakers speaker LEFT JOIN LATERAL(SELECT value.name,value.job_title,value.description
 FROM community.event_speaker_translations value WHERE value.speaker_id=speaker.id
 ORDER BY (value.locale=$2) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
WHERE speaker.event_id=$1::uuid ORDER BY speaker.display_order,speaker.id`, eventID, normalizeLocale(locale))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]ManagedSpeaker, 0)
	for rows.Next() {
		var item ManagedSpeaker
		if err := rows.Scan(&item.PublicID, &item.Name, &item.JobTitle, &item.Description, &item.Image, &item.ExternalURL, &item.Enabled, &item.DisplayOrder); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func managedLocation(ctx context.Context, querier managedQueryer, eventID string) (*ManagedLocation, error) {
	var item ManagedLocation
	err := querier.QueryRow(ctx, `SELECT COALESCE(address,''),COALESCE(zip_code,'') FROM community.event_locations WHERE event_id=$1::uuid`, eventID).Scan(&item.Address, &item.ZipCode)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &item, err
}

func replaceManagedRelations(ctx context.Context, tx pgx.Tx, eventID, locale string, input ManagedEventInput) error {
	if _, err := tx.Exec(ctx, `INSERT INTO community.event_translations(legacy_id,event_id,locale,title,subtitle,summary,description,seo_description)
VALUES(NULL,$1::uuid,$2,$3,NULLIF($4,''),NULLIF($5,''),NULLIF($6,''),NULLIF($7,''))
ON CONFLICT(event_id,locale) DO UPDATE SET title=EXCLUDED.title,subtitle=EXCLUDED.subtitle,summary=EXCLUDED.summary,
description=EXCLUDED.description,seo_description=EXCLUDED.seo_description`, eventID, normalizeLocale(locale), input.Title,
		input.Subtitle, input.Summary, input.Description, input.SEODescription); err != nil {
		return fmt.Errorf("store event translation: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM community.event_tickets WHERE event_id=$1::uuid`, eventID); err != nil {
		return fmt.Errorf("replace event tickets: %w", err)
	}
	for index, ticket := range input.Tickets {
		ticketID := uuid.NewString()
		options, _ := json.Marshal(ticket.Options)
		if _, err := tx.Exec(ctx, `INSERT INTO community.event_tickets(id,legacy_id,event_id,price_minor,currency,icon,capacity,reward_points,
discount_percent,discount_starts_at,discount_ends_at,display_order,enabled) VALUES($1::uuid,NULL,$2::uuid,$3,$4,NULLIF($5,''),$6,$7,$8,$9,$10,$11,$12)`,
			ticketID, eventID, ticket.PriceMinor, ticket.Currency, ticket.Icon, ticket.Capacity, ticket.RewardPoints,
			ticket.DiscountPercent, ticket.DiscountStarts, ticket.DiscountEnds, index, ticket.Enabled); err != nil {
			return fmt.Errorf("store event ticket: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO community.event_ticket_translations(legacy_id,ticket_id,locale,title,description,options)
VALUES(NULL,$1::uuid,$2,$3,NULLIF($4,''),$5::jsonb)`, ticketID, normalizeLocale(locale), ticket.Title, ticket.Description, options); err != nil {
			return fmt.Errorf("store event ticket translation: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM community.event_speakers WHERE event_id=$1::uuid`, eventID); err != nil {
		return fmt.Errorf("replace event speakers: %w", err)
	}
	for index, speaker := range input.Speakers {
		speakerID := uuid.NewString()
		if _, err := tx.Exec(ctx, `INSERT INTO community.event_speakers(id,legacy_id,event_id,image_path,external_url,display_order,enabled)
VALUES($1::uuid,NULL,$2::uuid,NULLIF($3,''),NULLIF($4,''),$5,$6)`, speakerID, eventID, speaker.Image, speaker.ExternalURL, index, speaker.Enabled); err != nil {
			return fmt.Errorf("store event speaker: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO community.event_speaker_translations(legacy_id,speaker_id,locale,name,job_title,description)
VALUES(NULL,$1::uuid,$2,$3,NULLIF($4,''),NULLIF($5,''))`, speakerID, normalizeLocale(locale), speaker.Name, speaker.JobTitle, speaker.Description); err != nil {
			return fmt.Errorf("store event speaker translation: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM community.event_locations WHERE event_id=$1::uuid`, eventID); err != nil {
		return err
	}
	if input.Location != nil && (input.Location.Address != "" || input.Location.ZipCode != "") {
		if _, err := tx.Exec(ctx, `INSERT INTO community.event_locations(legacy_id,event_id,address,zip_code)
VALUES(NULL,$1::uuid,NULLIF($2,''),NULLIF($3,''))`, eventID, input.Location.Address, input.Location.ZipCode); err != nil {
			return fmt.Errorf("store event location: %w", err)
		}
	}
	return nil
}

func validateManagedCategory(ctx context.Context, tx pgx.Tx, categoryID string) error {
	if categoryID == "" {
		return nil
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM learning.categories WHERE id=$1::uuid AND enabled)`, categoryID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrManagedCategory
	}
	return nil
}

func reserveManagedMutation(ctx context.Context, tx pgx.Tx, scope, key, hash, actorID string) (string, bool, error) {
	result, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at)
VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, scope, key, hash, actorID)
	if err != nil {
		return "", false, err
	}
	if result.RowsAffected() == 1 {
		return "", false, nil
	}
	var storedHash, storedOwner string
	var body []byte
	var completedAt *time.Time
	if err := tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),response_body,completed_at
FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, key).
		Scan(&storedHash, &storedOwner, &body, &completedAt); err != nil {
		return "", false, err
	}
	var response struct {
		EventID string `json:"event_public_id"`
	}
	if storedHash != hash || storedOwner != actorID || completedAt == nil || json.Unmarshal(body, &response) != nil || response.EventID == "" {
		return "", false, ErrManagedIdempotency
	}
	return response.EventID, true, nil
}

func completeManagedMutation(ctx context.Context, tx pgx.Tx, scope, key, eventID string, status int) error {
	body, _ := json.Marshal(map[string]string{"event_public_id": eventID})
	_, err := tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=$3,response_body=$4::jsonb,completed_at=CURRENT_TIMESTAMP
WHERE scope=$1 AND idempotency_key=$2`, scope, key, status, body)
	return err
}

func recordManagedMutation(ctx context.Context, tx pgx.Tx, actorID, eventID, eventType, action, status, kind string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
VALUES('community_event',$1::text,$2::text,jsonb_build_object('event_public_id',$1::text,'status',$3::text),'{"contains_private_data":false}'::jsonb)`, eventID, eventType, status); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes)
VALUES($1::uuid,$2::text,'community_event',$3::text,jsonb_build_object('status',$4::text,'type',$5::text))`, actorID, action, eventID, status, kind)
	return err
}

func managedMutationHash(operation, identifier string, input ManagedEventInput) (string, error) {
	payload, err := json.Marshal(struct {
		Operation  string            `json:"operation"`
		Identifier string            `json:"identifier"`
		Input      ManagedEventInput `json:"input"`
	}{operation, identifier, input})
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
}

func normalizedManagedPage(page, perPage int) (int, int) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 12
	}
	if perPage > 48 {
		perPage = 48
	}
	return page, perPage
}

var nonEventSlug = regexp.MustCompile(`[^a-z0-9]+`)

func managedEventSlug(title, eventID string) string {
	base := strings.Trim(nonEventSlug.ReplaceAllString(strings.ToLower(title), "-"), "-")
	if base == "" {
		base = "event"
	}
	if len(base) > 145 {
		base = strings.Trim(base[:145], "-")
	}
	return base + "-" + eventID[:8]
}
