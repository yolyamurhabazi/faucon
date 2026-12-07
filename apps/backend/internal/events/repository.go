package events

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (repository *PostgresRepository) List(ctx context.Context, query Query) (Page, error) {
	query = normalizeQuery(query)
	where, arguments := buildWhere(query)
	order := "event.created_at DESC,event.id DESC"
	switch query.Sort {
	case "upcoming":
		order = "event.starts_at ASC NULLS LAST,event.id"
	case "title":
		order = "translation.title,event.id"
	case "popular":
		order = "event.sales_count DESC,event.created_at DESC,event.id DESC"
	}
	offset := (query.Page - 1) * query.PerPage
	arguments = append(arguments, query.PerPage, offset)
	rows, err := repository.pool.Query(ctx, eventSelect+" WHERE "+where+" ORDER BY "+order+" LIMIT $"+strconv.Itoa(len(arguments)-1)+" OFFSET $"+strconv.Itoa(len(arguments)), arguments...)
	if err != nil {
		return Page{}, fmt.Errorf("query events: %w", err)
	}
	items, total, err := scanEvents(rows)
	if err != nil {
		return Page{}, err
	}
	return Page{Items: items, Page: pageMeta(query.Page, query.PerPage, total)}, nil
}

func (repository *PostgresRepository) Find(ctx context.Context, identifier, locale, viewerID string) (Event, error) {
	rows, err := repository.pool.Query(ctx, eventSelect+` WHERE (event.id::text=$3 OR event.slug=$3) AND `+publicVisibility("event", "creator", "$2"), normalizeLocale(locale), strings.TrimSpace(viewerID), identifier)
	if err != nil {
		return Event{}, fmt.Errorf("query event: %w", err)
	}
	items, _, err := scanEvents(rows)
	if err != nil {
		return Event{}, err
	}
	if len(items) == 0 {
		return Event{}, ErrNotFound
	}
	event := items[0]
	if event.Tickets, err = repository.tickets(ctx, event.internalID, locale); err != nil {
		return Event{}, err
	}
	if event.Speakers, err = repository.speakers(ctx, event.internalID, locale); err != nil {
		return Event{}, err
	}
	event.Location, err = repository.location(ctx, event.internalID)
	if err != nil {
		return Event{}, err
	}
	return event, nil
}

func (repository *PostgresRepository) Categories(ctx context.Context, locale, viewerID string) ([]Category, error) {
	rows, err := repository.pool.Query(ctx, `SELECT category.id::text,category.slug,COALESCE(translation.title,''),count(event.id)::int
FROM learning.categories category
LEFT JOIN LATERAL(SELECT value.title FROM learning.category_translations value WHERE value.category_id=category.id
    ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
JOIN community.events event ON event.category_id=category.id AND event.status='published' AND NOT event.is_private AND event.deleted_at IS NULL
JOIN identity.accounts creator ON creator.id=event.creator_id AND creator.status='active' AND creator.deleted_at IS NULL
    AND (NOT creator.banned OR creator.banned_from IS NOT NULL AND creator.banned_from>CURRENT_TIMESTAMP OR creator.banned_until IS NOT NULL AND creator.banned_until<=CURRENT_TIMESTAMP)
WHERE category.enabled AND ($2::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE
    (block.blocker_id=NULLIF($2,'')::uuid AND block.blocked_id=event.creator_id) OR
    (block.blocked_id=NULLIF($2,'')::uuid AND block.blocker_id=event.creator_id)))
GROUP BY category.id,translation.title ORDER BY translation.title,category.id`, normalizeLocale(locale), strings.TrimSpace(viewerID))
	if err != nil {
		return nil, fmt.Errorf("query event categories: %w", err)
	}
	defer rows.Close()
	items := make([]Category, 0)
	for rows.Next() {
		var item Category
		if err := rows.Scan(&item.PublicID, &item.Slug, &item.Title, &item.Events); err != nil {
			return nil, fmt.Errorf("scan event category: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) tickets(ctx context.Context, eventID, locale string) ([]Ticket, error) {
	rows, err := repository.pool.Query(ctx, `SELECT ticket.id::text,COALESCE(translation.title,''),COALESCE(translation.description,''),
	       COALESCE(translation.options,'[]'::jsonb),COALESCE(ticket.icon,''),ticket.price_minor,
	       (ticket.price_minor*(100-CASE WHEN ticket.discount_percent IS NOT NULL
	          AND (ticket.discount_starts_at IS NULL OR ticket.discount_starts_at<=CURRENT_TIMESTAMP)
	          AND (ticket.discount_ends_at IS NULL OR ticket.discount_ends_at>CURRENT_TIMESTAMP)
	          THEN ticket.discount_percent ELSE 0 END)/100)::bigint,
	       ticket.currency,ticket.capacity,
	       CASE WHEN ticket.capacity IS NULL THEN NULL ELSE GREATEST(0,ticket.capacity-count(sold.id)::int-COALESCE(reserved.quantity,0)) END,
       ticket.reward_points,ticket.discount_percent,ticket.discount_starts_at,ticket.discount_ends_at
FROM community.event_tickets ticket
LEFT JOIN community.event_ticket_sales sold ON sold.ticket_id=ticket.id AND sold.status='active'
LEFT JOIN LATERAL(SELECT COALESCE(sum(value.quantity),0)::int quantity FROM commerce.event_ticket_reservations value
    WHERE value.ticket_id=ticket.id AND (value.status='held' OR value.status='active' AND value.expires_at>CURRENT_TIMESTAMP)) reserved ON true
LEFT JOIN LATERAL(SELECT value.title,value.description,value.options FROM community.event_ticket_translations value WHERE value.ticket_id=ticket.id
    ORDER BY (value.locale=$2) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
WHERE ticket.event_id=$1::uuid AND ticket.enabled
GROUP BY ticket.id,translation.title,translation.description,translation.options,reserved.quantity
ORDER BY ticket.display_order,ticket.id`, eventID, normalizeLocale(locale))
	if err != nil {
		return nil, fmt.Errorf("query event tickets: %w", err)
	}
	defer rows.Close()
	items := make([]Ticket, 0)
	for rows.Next() {
		var item Ticket
		var raw []byte
		if err := rows.Scan(&item.PublicID, &item.Title, &item.Description, &raw, &item.Icon, &item.PriceMinor, &item.EffectivePriceMinor, &item.Currency,
			&item.Capacity, &item.Available, &item.RewardPoints, &item.DiscountPercent, &item.DiscountStarts, &item.DiscountEnds); err != nil {
			return nil, fmt.Errorf("scan event ticket: %w", err)
		}
		if err := json.Unmarshal(raw, &item.Options); err != nil {
			item.Options = []any{}
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) speakers(ctx context.Context, eventID, locale string) ([]Speaker, error) {
	rows, err := repository.pool.Query(ctx, `SELECT speaker.id::text,COALESCE(translation.name,''),COALESCE(translation.job_title,''),
       COALESCE(translation.description,''),COALESCE(speaker.image_path,''),COALESCE(speaker.external_url,'')
FROM community.event_speakers speaker
LEFT JOIN LATERAL(SELECT value.name,value.job_title,value.description FROM community.event_speaker_translations value WHERE value.speaker_id=speaker.id
    ORDER BY (value.locale=$2) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
WHERE speaker.event_id=$1::uuid AND speaker.enabled ORDER BY speaker.display_order,speaker.id`, eventID, normalizeLocale(locale))
	if err != nil {
		return nil, fmt.Errorf("query event speakers: %w", err)
	}
	defer rows.Close()
	items := make([]Speaker, 0)
	for rows.Next() {
		var item Speaker
		if err := rows.Scan(&item.PublicID, &item.Name, &item.JobTitle, &item.Description, &item.Image, &item.ExternalURL); err != nil {
			return nil, fmt.Errorf("scan event speaker: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) location(ctx context.Context, eventID string) (*Location, error) {
	var item Location
	err := repository.pool.QueryRow(ctx, `SELECT COALESCE(address,''),COALESCE(zip_code,'') FROM community.event_locations WHERE event_id=$1::uuid`, eventID).Scan(&item.Address, &item.ZipCode)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query event location: %w", err)
	}
	return &item, nil
}

func (repository *PostgresRepository) Report(ctx context.Context, command ReportCommand) (ReportResult, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return ReportResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var eventID, ownerID string
	err = tx.QueryRow(ctx, `SELECT event.id::text,event.creator_id::text FROM community.events event JOIN identity.accounts creator ON creator.id=event.creator_id
WHERE (event.id::text=$1 OR event.slug=$1) AND `+publicVisibility("event", "creator", "$2")+` FOR SHARE OF event`, command.EventID, command.ReporterID).Scan(&eventID, &ownerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ReportResult{}, ErrNotFound
	}
	if err != nil {
		return ReportResult{}, err
	}
	if ownerID == command.ReporterID {
		return ReportResult{}, ErrBlocked
	}
	var existing ReportResult
	var existingEvent, reason, message string
	err = tx.QueryRow(ctx, `SELECT id::text,event_id::text,reason,COALESCE(message,''),status FROM community.event_reports WHERE reporter_id=$1::uuid AND idempotency_key=$2::uuid`, command.ReporterID, command.IdempotencyKey).
		Scan(&existing.PublicID, &existingEvent, &reason, &message, &existing.Status)
	if err == nil {
		if existingEvent != eventID || reason != command.Reason || message != command.Message {
			return ReportResult{}, ErrIdempotencyConflict
		}
		existing.Reused = true
		if err := tx.Commit(ctx); err != nil {
			return ReportResult{}, err
		}
		return existing, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return ReportResult{}, err
	}
	reportID := uuid.NewString()
	if _, err := tx.Exec(ctx, `INSERT INTO community.event_reports(id,reporter_id,event_id,reason,message,idempotency_key) VALUES($1::uuid,$2::uuid,$3::uuid,$4,NULLIF($5,''),$6::uuid)`, reportID, command.ReporterID, eventID, command.Reason, command.Message, command.IdempotencyKey); err != nil {
		return ReportResult{}, fmt.Errorf("insert event report: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context)
VALUES($1::uuid,'event.report.created','event_report',$2,'{"created":true}'::jsonb,jsonb_build_object('event_public_id',$3::text,'reason',$4::text))`, command.ReporterID, reportID, eventID, command.Reason); err != nil {
		return ReportResult{}, fmt.Errorf("insert event report audit: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
VALUES('event_report',$1,'EventReported',jsonb_build_object('event_public_id',$2::text,'report_public_id',$1::text),'{"contains_private_data":false}'::jsonb)`, reportID, eventID); err != nil {
		return ReportResult{}, fmt.Errorf("insert event report outbox: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return ReportResult{}, err
	}
	return ReportResult{PublicID: reportID, Status: "open"}, nil
}

const eventSelect = `SELECT event.id::text,event.slug,event.event_type,COALESCE(translation.title,''),COALESCE(translation.subtitle,''),
       COALESCE(translation.summary,''),COALESCE(translation.description,''),COALESCE(translation.seo_description,''),
       COALESCE(event.thumbnail_path,''),COALESCE(event.cover_path,''),COALESCE(event.icon_path,''),COALESCE(event.demo_video_path,''),
       COALESCE(event.demo_video_source,''),event.duration_minutes,event.starts_at,event.ends_at,event.sales_end_at,event.timezone,
       event.support_enabled,event.certificate_enabled,event.sales_count,event.capacity,COALESCE(ticket_stats.tickets,0),ticket_stats.minimum_minor,
       ticket_stats.maximum_minor,event.currency,creator.id::text,COALESCE(creator.username::text,''),creator.display_name,
       COALESCE(profile.avatar_path,''),COALESCE(profile.headline,''),creator.contact_verified,
       COALESCE(category.id::text,''),COALESCE(category.slug,''),COALESCE(category_translation.title,''),event.created_at,event.updated_at,count(*) OVER()
FROM community.events event
JOIN identity.accounts creator ON creator.id=event.creator_id
LEFT JOIN identity.account_profiles profile ON profile.account_id=creator.id
LEFT JOIN learning.categories category ON category.id=event.category_id
LEFT JOIN LATERAL(SELECT value.title,value.subtitle,value.summary,value.description,value.seo_description FROM community.event_translations value
    WHERE value.event_id=event.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
LEFT JOIN LATERAL(SELECT value.title FROM learning.category_translations value WHERE value.category_id=category.id
    ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) category_translation ON true
LEFT JOIN LATERAL(SELECT count(*)::int tickets,
    min((ticket.price_minor*(100-CASE WHEN ticket.discount_percent IS NOT NULL
        AND (ticket.discount_starts_at IS NULL OR ticket.discount_starts_at<=CURRENT_TIMESTAMP)
        AND (ticket.discount_ends_at IS NULL OR ticket.discount_ends_at>CURRENT_TIMESTAMP)
        THEN ticket.discount_percent ELSE 0 END)/100)::bigint)::bigint minimum_minor,
    max((ticket.price_minor*(100-CASE WHEN ticket.discount_percent IS NOT NULL
        AND (ticket.discount_starts_at IS NULL OR ticket.discount_starts_at<=CURRENT_TIMESTAMP)
        AND (ticket.discount_ends_at IS NULL OR ticket.discount_ends_at>CURRENT_TIMESTAMP)
        THEN ticket.discount_percent ELSE 0 END)/100)::bigint)::bigint maximum_minor
    FROM community.event_tickets ticket WHERE ticket.event_id=event.id AND ticket.enabled) ticket_stats ON true`

func scanEvents(rows pgx.Rows) ([]Event, int, error) {
	defer rows.Close()
	items, total := make([]Event, 0), 0
	for rows.Next() {
		var item Event
		var categoryID, categorySlug, categoryTitle string
		if err := rows.Scan(&item.internalID, &item.Slug, &item.Type, &item.Title, &item.Subtitle, &item.Summary, &item.Description,
			&item.SEODescription, &item.Thumbnail, &item.Cover, &item.Icon, &item.DemoVideo, &item.DemoVideoSource,
			&item.DurationMinutes, &item.StartsAt, &item.EndsAt, &item.SalesEndAt, &item.Timezone, &item.SupportEnabled,
			&item.CertificateEnabled, &item.Metrics.Sales, &item.Metrics.Capacity, &item.Metrics.Tickets, &item.Price.MinimumMinor,
			&item.Price.MaximumMinor, &item.Price.Currency, &item.Creator.PublicID, &item.Creator.Username, &item.Creator.DisplayName,
			&item.Creator.Avatar, &item.Creator.Headline, &item.Creator.Verified, &categoryID, &categorySlug, &categoryTitle,
			&item.CreatedAt, &item.UpdatedAt, &total); err != nil {
			return nil, 0, fmt.Errorf("scan event: %w", err)
		}
		item.PublicID, item.CanonicalPath = item.internalID, "/events/"+item.Slug
		item.Tickets, item.Speakers = []Ticket{}, []Speaker{}
		if categoryID != "" {
			item.Category = &Category{PublicID: categoryID, Slug: categorySlug, Title: categoryTitle}
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate events: %w", err)
	}
	return items, total, nil
}

func buildWhere(query Query) (string, []any) {
	arguments := []any{query.Locale, query.ViewerID}
	clauses := []string{publicVisibility("event", "creator", "$2")}
	add := func(value any) string {
		arguments = append(arguments, value)
		return "$" + strconv.Itoa(len(arguments))
	}
	if query.Search != "" {
		value := add("%" + escapeLike(query.Search) + "%")
		clauses = append(clauses, `(COALESCE(translation.title,'') ILIKE `+value+` ESCAPE '\' OR COALESCE(translation.subtitle,'') ILIKE `+value+` ESCAPE '\' OR COALESCE(translation.summary,'') ILIKE `+value+` ESCAPE '\' OR COALESCE(translation.description,'') ILIKE `+value+` ESCAPE '\' OR creator.display_name ILIKE `+value+` ESCAPE '\' OR COALESCE(category_translation.title,'') ILIKE `+value+` ESCAPE '\' OR EXISTS(SELECT 1 FROM community.event_speakers speaker JOIN community.event_speaker_translations speaker_translation ON speaker_translation.speaker_id=speaker.id WHERE speaker.event_id=event.id AND speaker.enabled AND (speaker_translation.name ILIKE `+value+` ESCAPE '\' OR COALESCE(speaker_translation.job_title,'') ILIKE `+value+` ESCAPE '\')))`)
	}
	if query.Type != "" {
		clauses = append(clauses, "event.event_type="+add(query.Type))
	}
	if query.Category != "" {
		value := add(query.Category)
		clauses = append(clauses, "(category.slug="+value+" OR category.id::text="+value+")")
	}
	switch query.Timing {
	case "upcoming":
		clauses = append(clauses, "event.starts_at>CURRENT_TIMESTAMP")
	case "ongoing":
		clauses = append(clauses, "event.starts_at<=CURRENT_TIMESTAMP AND (event.ends_at IS NULL OR event.ends_at>=CURRENT_TIMESTAMP)")
	case "past":
		clauses = append(clauses, "event.ends_at<CURRENT_TIMESTAMP")
	}
	return strings.Join(clauses, " AND "), arguments
}

func publicVisibility(event, creator, viewer string) string {
	return event + `.status='published' AND NOT ` + event + `.is_private AND ` + event + `.deleted_at IS NULL AND ` + creator + `.status='active' AND ` + creator + `.deleted_at IS NULL
AND (NOT ` + creator + `.banned OR ` + creator + `.banned_from IS NOT NULL AND ` + creator + `.banned_from>CURRENT_TIMESTAMP OR ` + creator + `.banned_until IS NOT NULL AND ` + creator + `.banned_until<=CURRENT_TIMESTAMP)
AND (` + viewer + `::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE
(block.blocker_id=NULLIF(` + viewer + `::text,'')::uuid AND block.blocked_id=` + event + `.creator_id) OR
(block.blocked_id=NULLIF(` + viewer + `::text,'')::uuid AND block.blocker_id=` + event + `.creator_id)))`
}

func normalizeQuery(query Query) Query {
	query.Search, query.Type, query.Timing, query.Category = strings.TrimSpace(query.Search), strings.TrimSpace(query.Type), strings.TrimSpace(query.Timing), strings.TrimSpace(query.Category)
	query.Locale, query.ViewerID = normalizeLocale(query.Locale), strings.TrimSpace(query.ViewerID)
	if query.Type != "online" && query.Type != "in_person" {
		query.Type = ""
	}
	if query.Timing != "upcoming" && query.Timing != "ongoing" && query.Timing != "past" {
		query.Timing = ""
	}
	switch query.Sort {
	case "title", "popular", "upcoming":
	default:
		query.Sort = "newest"
	}
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 {
		query.PerPage = defaultPageSize
	}
	if query.PerPage > maximumPageSize {
		query.PerPage = maximumPageSize
	}
	return query
}

func normalizeLocale(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if index := strings.IndexAny(value, "-_,;"); index > 0 {
		value = value[:index]
	}
	if len(value) < 2 || len(value) > 16 {
		return "fr"
	}
	return value
}

func pageMeta(page, perPage, total int) PageMeta {
	last := 0
	if total > 0 {
		last = int(math.Ceil(float64(total) / float64(perPage)))
	}
	return PageMeta{CurrentPage: page, PerPage: perPage, Total: total, LastPage: last}
}

func escapeLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}
