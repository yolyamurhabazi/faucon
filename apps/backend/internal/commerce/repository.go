package commerce

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct {
	pool             *pgxpool.Pool
	shippingCipher   *privatePayloadCipher
	ticketSigningKey []byte
}

func NewPostgresRepository(pool *pgxpool.Pool, privateDataSecrets ...string) *PostgresRepository {
	repository := &PostgresRepository{pool: pool}
	if len(privateDataSecrets) > 0 {
		secret := strings.TrimSpace(privateDataSecrets[0])
		repository.shippingCipher = newPrivatePayloadCipher(secret)
		if len(secret) >= 32 {
			digest := sha256.Sum256([]byte("event-ticket-qr:v1:" + secret))
			repository.ticketSigningKey = append([]byte(nil), digest[:]...)
		}
	}
	return repository
}

func (repository *PostgresRepository) GetCart(ctx context.Context, accountID, locale string) (Cart, error) {
	return loadCart(ctx, repository.pool, accountID, normalizeLocale(locale))
}

func (repository *PostgresRepository) AddCourse(ctx context.Context, accountID, identifier, requestID, locale string) (CartMutationResult, error) {
	return retryCartMutation(ctx, func() (CartMutationResult, error) {
		return repository.addCourse(ctx, accountID, identifier, requestID, locale)
	})
}

func (repository *PostgresRepository) addCourse(ctx context.Context, accountID, identifier, requestID, locale string) (CartMutationResult, error) {
	locale = normalizeLocale(locale)
	payload := map[string]string{"course_identifier": strings.TrimSpace(identifier), "locale": locale}
	tx, replay, err := repository.beginMutation(ctx, "commerce.cart.course.add", requestID, accountID, payload)
	if err != nil || replay != nil {
		if replay != nil {
			return *replay, nil
		}
		return CartMutationResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var courseID, creatorID, teacherID, courseType string
	var priceMinor int64
	var capacity *int
	var startsAt *time.Time
	err = tx.QueryRow(ctx, `
SELECT id::text, creator_id::text, teacher_id::text, type, price_minor, capacity, starts_at
FROM learning.courses
WHERE deleted_at IS NULL AND status = 'active' AND NOT is_private AND NOT only_for_students
  AND (id::text = $1 OR slug = $1)
FOR UPDATE`, strings.TrimSpace(identifier)).Scan(&courseID, &creatorID, &teacherID, &courseType, &priceMinor, &capacity, &startsAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return CartMutationResult{}, ErrNotFound
	}
	if err != nil {
		return CartMutationResult{}, err
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('commerce.cart.course:' || $1::text || ':' || $2::text, 0))`, accountID, courseID); err != nil {
		return CartMutationResult{}, err
	}
	if accountID == creatorID || accountID == teacherID {
		return CartMutationResult{}, ErrCourseOwner
	}
	if priceMinor <= 0 {
		return CartMutationResult{}, ErrCourseFree
	}
	if courseType == "webinar" && (startsAt == nil || !startsAt.After(time.Now())) {
		return CartMutationResult{}, ErrCourseUnavailable
	}

	var alreadyOwned bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (
    SELECT 1 FROM learning.enrollments
    WHERE account_id = $1::uuid AND course_id = $2::uuid
      AND status IN ('active', 'completed') AND revoked_at IS NULL
      AND (access_expires_at IS NULL OR access_expires_at > CURRENT_TIMESTAMP)
)`, accountID, courseID).Scan(&alreadyOwned); err != nil {
		return CartMutationResult{}, err
	}
	if alreadyOwned {
		return CartMutationResult{}, ErrCourseAlreadyOwned
	}
	if capacity != nil {
		var enrolled int
		if err := tx.QueryRow(ctx, `SELECT count(DISTINCT account_id)::int FROM learning.enrollments WHERE course_id = $1::uuid AND status IN ('active', 'completed') AND revoked_at IS NULL AND (access_expires_at IS NULL OR access_expires_at > CURRENT_TIMESTAMP)`, courseID).Scan(&enrolled); err != nil {
			return CartMutationResult{}, err
		}
		if enrolled >= *capacity {
			return CartMutationResult{}, ErrCourseCapacity
		}
	}
	var missingPrerequisites int
	if err := tx.QueryRow(ctx, `
SELECT count(*)::int
FROM learning.course_prerequisites relation
WHERE relation.course_id = $1::uuid AND relation.required
  AND NOT EXISTS (
      SELECT 1 FROM learning.enrollments enrollment
      WHERE enrollment.account_id = $2::uuid
        AND enrollment.course_id = relation.prerequisite_course_id
        AND enrollment.status IN ('active', 'completed') AND enrollment.revoked_at IS NULL
        AND (enrollment.access_expires_at IS NULL OR enrollment.access_expires_at > CURRENT_TIMESTAMP)
  )`, courseID, accountID).Scan(&missingPrerequisites); err != nil {
		return CartMutationResult{}, err
	}
	if missingPrerequisites > 0 {
		return CartMutationResult{}, ErrCoursePrerequisite
	}

	var itemID string
	err = tx.QueryRow(ctx, `SELECT id::text FROM commerce.cart_items WHERE account_id = $1::uuid AND course_id = $2::uuid`, accountID, courseID).Scan(&itemID)
	created := false
	if errors.Is(err, pgx.ErrNoRows) {
		var itemCount int
		if countErr := tx.QueryRow(ctx, `SELECT count(*)::int FROM commerce.cart_items WHERE account_id = $1::uuid`, accountID).Scan(&itemCount); countErr != nil {
			return CartMutationResult{}, countErr
		}
		if itemCount >= 50 {
			return CartMutationResult{}, ErrCartLimit
		}
		err = tx.QueryRow(ctx, `INSERT INTO commerce.cart_items (account_id, course_id) VALUES ($1::uuid, $2::uuid) RETURNING id::text`, accountID, courseID).Scan(&itemID)
		if err != nil {
			return CartMutationResult{}, err
		}
		created = true
		if err := recordCartMutation(ctx, tx, accountID, itemID, "course", courseID, "CommerceCartCourseAdded", "commerce.cart.course_added", map[string]any{"item_kind": "course"}); err != nil {
			return CartMutationResult{}, err
		}
	} else if err != nil {
		return CartMutationResult{}, err
	}

	cart, err := loadCart(ctx, tx, accountID, locale)
	if err != nil {
		return CartMutationResult{}, err
	}
	result := CartMutationResult{Cart: cart, ItemPublicID: itemID, Created: created}
	status := 200
	if created {
		status = 201
	}
	if err := completeMutation(ctx, tx, "commerce.cart.course.add", requestID, status, result); err != nil {
		return CartMutationResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CartMutationResult{}, err
	}
	return result, nil
}

func (repository *PostgresRepository) RemoveItem(ctx context.Context, accountID, itemID, requestID, locale string) (CartMutationResult, error) {
	return retryCartMutation(ctx, func() (CartMutationResult, error) {
		return repository.removeItem(ctx, accountID, itemID, requestID, locale)
	})
}

func (repository *PostgresRepository) removeItem(ctx context.Context, accountID, itemID, requestID, locale string) (CartMutationResult, error) {
	locale = normalizeLocale(locale)
	payload := map[string]string{"item_public_id": strings.TrimSpace(itemID), "locale": locale}
	tx, replay, err := repository.beginMutation(ctx, "commerce.cart.item.remove", requestID, accountID, payload)
	if err != nil || replay != nil {
		if replay != nil {
			return *replay, nil
		}
		return CartMutationResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var itemKind, targetID string
	err = tx.QueryRow(ctx, `SELECT item_kind,COALESCE(course_id,product_id,bundle_id,event_ticket_id,meeting_package_id,meeting_booking_id)::text FROM commerce.cart_items WHERE id = $1::uuid AND account_id = $2::uuid FOR UPDATE`, itemID, accountID).Scan(&itemKind, &targetID)
	if errors.Is(err, pgx.ErrNoRows) {
		return CartMutationResult{}, ErrNotFound
	}
	if err != nil {
		return CartMutationResult{}, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM commerce.cart_items WHERE id = $1::uuid AND account_id = $2::uuid`, itemID, accountID); err != nil {
		return CartMutationResult{}, err
	}
	if itemKind == "meeting_booking" {
		if _, err := tx.Exec(ctx, `UPDATE learning.meeting_bookings SET status='canceled',checkout_expires_at=NULL,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND learner_id=$2::uuid AND status='pending' AND reserved_at IS NULL`, targetID, accountID); err != nil {
			return CartMutationResult{}, err
		}
	}
	if err := recordCartMutation(ctx, tx, accountID, itemID, itemKind, targetID, "CommerceCartItemRemoved", "commerce.cart.item_removed", map[string]any{"item_kind": itemKind}); err != nil {
		return CartMutationResult{}, err
	}
	cart, err := loadCart(ctx, tx, accountID, locale)
	if err != nil {
		return CartMutationResult{}, err
	}
	result := CartMutationResult{Cart: cart, ItemPublicID: itemID, Removed: true}
	if err := completeMutation(ctx, tx, "commerce.cart.item.remove", requestID, 200, result); err != nil {
		return CartMutationResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CartMutationResult{}, err
	}
	return result, nil
}

func retryCartMutation(ctx context.Context, operation func() (CartMutationResult, error)) (CartMutationResult, error) {
	const maximumAttempts = 8
	var result CartMutationResult
	var err error
	for attempt := 0; attempt < maximumAttempts; attempt++ {
		result, err = operation()
		if err == nil || !isRetryableTransactionError(err) {
			return result, err
		}
		delay := time.Duration(5*(1<<attempt)) * time.Millisecond
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return CartMutationResult{}, ctx.Err()
		case <-timer.C:
		}
	}
	return result, err
}

func isRetryableTransactionError(err error) bool {
	var postgresError *pgconn.PgError
	return errors.As(err, &postgresError) && (postgresError.Code == "40001" || postgresError.Code == "40P01")
}

func (repository *PostgresRepository) beginMutation(ctx context.Context, scope, requestID, accountID string, payload any) (pgx.Tx, *CartMutationResult, error) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, nil, err
	}
	digest := sha256.Sum256(encoded)
	requestHash := hex.EncodeToString(digest[:])
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return nil, nil, err
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::text || ':' || $2::text, 0))`, scope, requestID); err != nil {
		_ = tx.Rollback(context.Background())
		return nil, nil, err
	}
	var storedHash, storedOwner string
	var responseBody []byte
	var completedAt *time.Time
	err = tx.QueryRow(ctx, `SELECT request_hash, COALESCE(owner_public_id::text, ''), response_body, completed_at FROM platform.idempotency_keys WHERE scope = $1 AND idempotency_key = $2`, scope, requestID).Scan(&storedHash, &storedOwner, &responseBody, &completedAt)
	if err == nil {
		if storedHash != requestHash || storedOwner != accountID || completedAt == nil || len(responseBody) == 0 {
			_ = tx.Rollback(context.Background())
			return nil, nil, ErrIdempotencyConflict
		}
		var replay CartMutationResult
		if err := json.Unmarshal(responseBody, &replay); err != nil {
			_ = tx.Rollback(context.Background())
			return nil, nil, err
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, nil, err
		}
		return nil, &replay, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		_ = tx.Rollback(context.Background())
		return nil, nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys (scope, idempotency_key, request_hash, owner_public_id, expires_at) VALUES ($1, $2, $3, $4::uuid, CURRENT_TIMESTAMP + INTERVAL '24 hours')`, scope, requestID, requestHash, accountID); err != nil {
		_ = tx.Rollback(context.Background())
		return nil, nil, err
	}
	return tx, nil, nil
}

func completeMutation(ctx context.Context, tx pgx.Tx, scope, requestID string, status int, result CartMutationResult) error {
	encoded, err := json.Marshal(result)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status = $3, response_body = $4::jsonb, completed_at = CURRENT_TIMESTAMP WHERE scope = $1 AND idempotency_key = $2`, scope, requestID, status, encoded)
	return err
}

type cartQueryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func loadCart(ctx context.Context, queryer cartQueryer, accountID, locale string) (Cart, error) {
	rows, err := queryer.Query(ctx, `
WITH cart_rows AS (
    SELECT item.id,item.item_kind,item.quantity,item.created_at,
           course.id target_id,course.slug,COALESCE(translation.title,course.slug) title,
           COALESCE(course.thumbnail,'') thumbnail,teacher.display_name owner_name,
           '' parent_id,'' parent_title,'' product_type,course.price_minor,course.currency,
           (course.deleted_at IS NULL AND course.status='active' AND NOT course.is_private AND NOT course.only_for_students) available,
           0::int course_count,0::int session_duration_minutes
    FROM commerce.cart_items item
    JOIN learning.courses course ON course.id=item.course_id
    JOIN identity.accounts teacher ON teacher.id=course.teacher_id
    LEFT JOIN LATERAL (
        SELECT value.title FROM learning.course_translations value
        WHERE value.course_id=course.id
        ORDER BY (value.locale=$2) DESC,(value.locale='en') DESC,value.locale,value.id LIMIT 1
    ) translation ON true
    WHERE item.account_id=$1::uuid AND item.item_kind='course'
    UNION ALL
    SELECT item.id,item.item_kind,item.quantity,item.created_at,
           product.id,product.slug,COALESCE(translation.title,product.slug),
           COALESCE(thumbnail.path,''),seller.display_name,'' parent_id,'' parent_title,product.product_type,
           product.price_minor,product.currency,
           (product.deleted_at IS NULL AND product.status='active' AND product.ordering_enabled
            AND (product.unlimited_inventory OR GREATEST(COALESCE(product.inventory,0)-product.sold_quantity-
                COALESCE((SELECT sum(reservation.quantity) FROM commerce.inventory_reservations reservation
                          WHERE reservation.product_id=product.id AND reservation.account_id<>$1::uuid AND (reservation.status='held' OR (reservation.status='active' AND reservation.expires_at>CURRENT_TIMESTAMP))),0),0)>=item.quantity)),
           0::int,0::int
    FROM commerce.cart_items item
    JOIN commerce.products product ON product.id=item.product_id
    JOIN identity.accounts seller ON seller.id=product.creator_account_id
    LEFT JOIN LATERAL (
        SELECT value.title FROM commerce.product_translations value
        WHERE value.product_id=product.id
        ORDER BY (value.locale=$2) DESC,(value.locale='en') DESC,value.locale,value.id LIMIT 1
    ) translation ON true
    LEFT JOIN LATERAL (
        SELECT media.path FROM commerce.product_media media
        WHERE media.product_id=product.id AND media.media_type IN ('thumbnail','image')
        ORDER BY (media.media_type='thumbnail') DESC,media.display_order,media.id LIMIT 1
    ) thumbnail ON true
    WHERE item.account_id=$1::uuid AND item.item_kind='product'
    UNION ALL
    SELECT item.id,item.item_kind,item.quantity,item.created_at,
           bundle.id,bundle.slug,COALESCE(translation.title,bundle.slug),
           COALESCE(bundle.thumbnail,bundle.cover_image,''),teacher.display_name,'' parent_id,'' parent_title,'' product_type,
           bundle.price_minor,bundle.currency,
           (bundle.deleted_at IS NULL AND bundle.status='active' AND NOT bundle.is_private AND NOT bundle.only_for_students
            AND teacher.status='active' AND teacher.deleted_at IS NULL
            AND EXISTS(SELECT 1 FROM learning.bundle_courses value WHERE value.bundle_id=bundle.id)
            AND NOT EXISTS(SELECT 1 FROM learning.bundle_courses value JOIN learning.courses course ON course.id=value.course_id
                WHERE value.bundle_id=bundle.id AND (course.status<>'active' OR course.deleted_at IS NOT NULL OR course.is_private OR course.only_for_students))
            AND NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE
                (block.blocker_id=$1::uuid AND block.blocked_id=bundle.teacher_id)
                OR (block.blocked_id=$1::uuid AND block.blocker_id=bundle.teacher_id))),
           (SELECT count(*)::int FROM learning.bundle_courses value WHERE value.bundle_id=bundle.id),0::int
    FROM commerce.cart_items item
    JOIN learning.bundles bundle ON bundle.id=item.bundle_id
    JOIN identity.accounts teacher ON teacher.id=bundle.teacher_id
    LEFT JOIN LATERAL (
        SELECT value.title FROM learning.bundle_translations value
        WHERE value.bundle_id=bundle.id
        ORDER BY (value.locale=$2) DESC,(value.locale='en') DESC,value.locale,value.id LIMIT 1
    ) translation ON true
    WHERE item.account_id=$1::uuid AND item.item_kind='bundle'
    UNION ALL
    SELECT item.id,item.item_kind,item.quantity,item.created_at,
           ticket.id,event.slug,COALESCE(ticket_translation.title,event_translation.title,event.slug),
           COALESCE(event.thumbnail_path,event.cover_path,''),creator.display_name,event.id::text,
           COALESCE(event_translation.title,event.slug),'' product_type,
           (ticket.price_minor*(100-CASE WHEN ticket.discount_percent IS NOT NULL
                AND (ticket.discount_starts_at IS NULL OR ticket.discount_starts_at<=CURRENT_TIMESTAMP)
                AND (ticket.discount_ends_at IS NULL OR ticket.discount_ends_at>CURRENT_TIMESTAMP)
                THEN ticket.discount_percent ELSE 0 END)/100)::bigint,
           ticket.currency,
           (ticket.enabled AND event.status='published' AND NOT event.is_private AND event.deleted_at IS NULL
            AND event.starts_at>CURRENT_TIMESTAMP AND (event.sales_end_at IS NULL OR event.sales_end_at>CURRENT_TIMESTAMP)
            AND creator.status='active' AND creator.deleted_at IS NULL
            AND (NOT creator.banned OR creator.banned_from IS NOT NULL AND creator.banned_from>CURRENT_TIMESTAMP OR creator.banned_until IS NOT NULL AND creator.banned_until<=CURRENT_TIMESTAMP)
            AND NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE
                (block.blocker_id=$1::uuid AND block.blocked_id=event.creator_id)
                OR (block.blocked_id=$1::uuid AND block.blocker_id=event.creator_id))
            AND (ticket.capacity IS NULL OR
                (SELECT count(*) FROM community.event_ticket_sales sale WHERE sale.ticket_id=ticket.id AND sale.status='active')+
                COALESCE((SELECT sum(reservation.quantity) FROM commerce.event_ticket_reservations reservation
                    WHERE reservation.ticket_id=ticket.id AND reservation.account_id<>$1::uuid
                      AND (reservation.status='held' OR reservation.status='active' AND reservation.expires_at>CURRENT_TIMESTAMP)),0)+item.quantity<=ticket.capacity)
            AND (event.capacity IS NULL OR
                (SELECT count(*) FROM community.event_ticket_sales sale JOIN community.event_tickets sold_ticket ON sold_ticket.id=sale.ticket_id
                    WHERE sold_ticket.event_id=event.id AND sale.status='active')+
                COALESCE((SELECT sum(reservation.quantity) FROM commerce.event_ticket_reservations reservation JOIN community.event_tickets reserved_ticket ON reserved_ticket.id=reservation.ticket_id
                    WHERE reserved_ticket.event_id=event.id AND reservation.account_id<>$1::uuid
                      AND (reservation.status='held' OR reservation.status='active' AND reservation.expires_at>CURRENT_TIMESTAMP)),0)+item.quantity<=event.capacity)
            AND (event.purchase_limit IS NULL OR
                (SELECT count(*) FROM community.event_ticket_sales sale JOIN community.event_tickets sold_ticket ON sold_ticket.id=sale.ticket_id
                    WHERE sold_ticket.event_id=event.id AND sale.buyer_id=$1::uuid AND sale.status='active')+item.quantity<=event.purchase_limit)),
           0::int,0::int
    FROM commerce.cart_items item
    JOIN community.event_tickets ticket ON ticket.id=item.event_ticket_id
    JOIN community.events event ON event.id=ticket.event_id
    JOIN identity.accounts creator ON creator.id=event.creator_id
    LEFT JOIN LATERAL (
        SELECT value.title FROM community.event_ticket_translations value WHERE value.ticket_id=ticket.id
        ORDER BY (value.locale=$2) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale,value.id LIMIT 1
    ) ticket_translation ON true
    LEFT JOIN LATERAL (
        SELECT value.title FROM community.event_translations value WHERE value.event_id=event.id
        ORDER BY (value.locale=$2) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale,value.id LIMIT 1
    ) event_translation ON true
    WHERE item.account_id=$1::uuid AND item.item_kind='event_ticket'
    UNION ALL
    SELECT item.id,item.item_kind,item.quantity,item.created_at,
           package.id,package.id::text,COALESCE(translation.title,package.id::text),
           COALESCE(package.icon_path,''),creator.display_name,'' parent_id,'' parent_title,'' product_type,
           (COALESCE(package.price_minor,0)*(100-COALESCE(package.discount_percent,0))/100)::bigint,
           package.currency,
           (package.enabled AND creator.status='active' AND creator.deleted_at IS NULL
            AND (NOT creator.banned OR creator.banned_from IS NOT NULL AND creator.banned_from>CURRENT_TIMESTAMP OR creator.banned_until IS NOT NULL AND creator.banned_until<=CURRENT_TIMESTAMP)
            AND NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE
                (block.blocker_id=$1::uuid AND block.blocked_id=package.creator_id)
                OR (block.blocked_id=$1::uuid AND block.blocker_id=package.creator_id))
            AND NOT EXISTS(SELECT 1 FROM learning.meeting_package_sales sale
                WHERE sale.learner_id=$1::uuid AND sale.meeting_package_id=package.id AND sale.expires_at>CURRENT_TIMESTAMP)),
           package.session_count,package.session_duration_minutes
    FROM commerce.cart_items item
    JOIN learning.meeting_packages package ON package.id=item.meeting_package_id
    JOIN identity.accounts creator ON creator.id=package.creator_id
    LEFT JOIN LATERAL (
        SELECT value.title FROM learning.meeting_package_translations value WHERE value.meeting_package_id=package.id
        ORDER BY (value.locale=$2) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale,value.id LIMIT 1
    ) translation ON true
    WHERE item.account_id=$1::uuid AND item.item_kind='meeting_package'
	UNION ALL
	SELECT item.id,item.item_kind,item.quantity,item.created_at,
	       booking.id,COALESCE(instructor.username::text,''),'Rendez-vous avec '||instructor.display_name,
	       COALESCE(profile.avatar_path,''),instructor.display_name,meeting.id::text,
	       to_char(booking.booking_date,'YYYY-MM-DD')||' · '||slot.time_label,booking.meeting_type,
	       booking.paid_amount_minor,booking.currency,
	       (booking.status='pending' AND booking.learner_id=$1::uuid AND booking.reserved_at IS NULL
	        AND booking.checkout_expires_at>CURRENT_TIMESTAMP AND booking.starts_at>CURRENT_TIMESTAMP
	        AND NOT meeting.disabled AND instructor.status='active' AND instructor.deleted_at IS NULL
	        AND NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE
	            (block.blocker_id=$1::uuid AND block.blocked_id=meeting.creator_id)
	            OR (block.blocked_id=$1::uuid AND block.blocker_id=meeting.creator_id))),
	       booking.participant_count,(EXTRACT(EPOCH FROM (booking.ends_at-booking.starts_at))/60)::int
	FROM commerce.cart_items item
	JOIN learning.meeting_bookings booking ON booking.id=item.meeting_booking_id
	JOIN learning.instructor_meeting_times slot ON slot.id=booking.meeting_time_id
	JOIN learning.instructor_meetings meeting ON meeting.id=slot.meeting_id
	JOIN identity.accounts instructor ON instructor.id=meeting.creator_id
	LEFT JOIN identity.account_profiles profile ON profile.account_id=instructor.id
	WHERE item.account_id=$1::uuid AND item.item_kind='meeting_booking'
)
SELECT id::text,item_kind,quantity,created_at,target_id::text,slug,title,thumbnail,owner_name,
       parent_id,parent_title,product_type,price_minor,currency,available,course_count,session_duration_minutes
FROM cart_rows ORDER BY created_at DESC,id`, accountID, locale)
	if err != nil {
		return Cart{}, err
	}
	defer rows.Close()
	cart := Cart{Items: []CartItem{}, Totals: []CartTotal{}}
	totals := map[string]int64{}
	for rows.Next() {
		var item CartItem
		var targetID, slug, title, thumbnail, ownerName, parentID, parentTitle, productType string
		var courseCount, sessionDurationMinutes int
		if err := rows.Scan(&item.PublicID, &item.Kind, &item.Quantity, &item.AddedAt,
			&targetID, &slug, &title, &thumbnail, &ownerName, &parentID, &parentTitle, &productType,
			&item.UnitPriceMinor, &item.Currency, &item.Available, &courseCount, &sessionDurationMinutes); err != nil {
			return Cart{}, err
		}
		if item.Kind == "course" {
			item.Course = &CourseSummary{PublicID: targetID, Slug: slug, Title: title, Thumbnail: thumbnail, Teacher: ownerName, CoursePath: "/course/" + slug}
		} else if item.Kind == "product" {
			item.Product = &ProductSummary{PublicID: targetID, Slug: slug, Title: title, Thumbnail: thumbnail, Seller: ownerName, ProductType: productType, ProductPath: "/products/" + slug}
		} else if item.Kind == "bundle" {
			item.Bundle = &BundleSummary{PublicID: targetID, Slug: slug, Title: title, Thumbnail: thumbnail, Teacher: ownerName, CourseCount: courseCount, BundlePath: "/bundles/" + slug}
		} else if item.Kind == "event_ticket" {
			item.EventTicket = &EventTicketSummary{PublicID: targetID, EventID: parentID, EventSlug: slug, Title: title, EventTitle: parentTitle, Thumbnail: thumbnail, Organizer: ownerName, EventPath: "/events/" + slug}
		} else if item.Kind == "meeting_package" {
			item.MeetingPackage = &MeetingPackageSummary{PublicID: targetID, Title: title, Icon: thumbnail, Creator: ownerName, SessionCount: courseCount, SessionDurationMinutes: sessionDurationMinutes, PackagePath: "/meeting-packages"}
		} else {
			item.MeetingBooking = &MeetingBookingSummary{PublicID: targetID, Instructor: ownerName, InstructorUsername: slug, InstructorAvatar: thumbnail, BookingDate: strings.Split(parentTitle, " · ")[0], TimeLabel: strings.TrimPrefix(parentTitle, strings.Split(parentTitle, " · ")[0]+" · "), MeetingType: productType, ParticipantCount: courseCount, DurationMinutes: sessionDurationMinutes, MeetingPath: "/users/" + slug + "/meetings"}
		}
		item.TotalMinor = item.UnitPriceMinor * int64(item.Quantity)
		cart.Items = append(cart.Items, item)
		totals[item.Kind+":"+item.Currency] += item.TotalMinor
		cart.ItemCount += item.Quantity
	}
	if err := rows.Err(); err != nil {
		return Cart{}, err
	}
	keys := make([]string, 0, len(totals))
	for key := range totals {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		parts := strings.SplitN(key, ":", 2)
		cart.Totals = append(cart.Totals, CartTotal{Kind: parts[0], Currency: parts[1], SubtotalMinor: totals[key]})
	}
	return cart, nil
}

func recordCartMutation(ctx context.Context, tx pgx.Tx, actorID, itemID, itemKind, targetID, eventType, action string, changes map[string]any) error {
	encoded, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO platform.outbox_events (aggregate_type, aggregate_id, event_type, payload, metadata)
VALUES ('commerce_cart_item', $1::text, $2::text,
        jsonb_build_object('cart_item_public_id', $1::text, 'item_kind', $3::text, 'target_public_id', $4::text)
        || CASE WHEN $3='course' THEN jsonb_build_object('course_public_id',$4::text)
                WHEN $3='product' THEN jsonb_build_object('product_public_id',$4::text)
                WHEN $3='bundle' THEN jsonb_build_object('bundle_public_id',$4::text)
                WHEN $3='event_ticket' THEN jsonb_build_object('event_ticket_public_id',$4::text)
		        WHEN $3='meeting_package' THEN jsonb_build_object('meeting_package_public_id',$4::text)
		        ELSE jsonb_build_object('meeting_booking_public_id',$4::text) END,
        '{"contains_private_data":false}'::jsonb)`, itemID, eventType, itemKind, targetID); err != nil {
		return fmt.Errorf("record cart event: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO platform.audit_events (actor_public_id, action, resource_type, resource_public_id, changes, context)
VALUES ($1::uuid, $2::text, 'commerce_cart_item', $3::text, $4::jsonb,
        jsonb_build_object('item_kind', $5::text, 'target_public_id', $6::text)
        || CASE WHEN $5='course' THEN jsonb_build_object('course_public_id',$6::text)
                WHEN $5='product' THEN jsonb_build_object('product_public_id',$6::text)
                WHEN $5='bundle' THEN jsonb_build_object('bundle_public_id',$6::text)
                WHEN $5='event_ticket' THEN jsonb_build_object('event_ticket_public_id',$6::text)
		        WHEN $5='meeting_package' THEN jsonb_build_object('meeting_package_public_id',$6::text)
		        ELSE jsonb_build_object('meeting_booking_public_id',$6::text) END)`, actorID, action, itemID, encoded, itemKind, targetID); err != nil {
		return fmt.Errorf("audit cart mutation: %w", err)
	}
	return nil
}

func normalizeLocale(value string) string {
	value = strings.ToLower(strings.TrimSpace(strings.Split(value, ",")[0]))
	if index := strings.IndexAny(value, "-_"); index > 0 {
		value = value[:index]
	}
	if len(value) < 2 || len(value) > 12 {
		return "fr"
	}
	return value
}
