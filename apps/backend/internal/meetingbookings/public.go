package meetingbookings

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	platformdatabase "lms.local/platform/internal/platform/database"
)

const publicReservationScope = "learning.meeting_booking.reserve"

type publicMeetingRecord struct {
	MeetingID, InstructorID, Username, Name, Headline, Bio, AvatarPath, Currency, Timezone string
	OnlineAmount                                                                           int64
	Discount                                                                               *int
	InPerson, GroupMeeting, PackagesEnabled                                                bool
	InPersonAmount, OnlineGroupAmount, InPersonGroupAmount                                 *int64
	OnlineGroupMin, OnlineGroupMax, InPersonGroupMin, InPersonGroupMax                     *int
}

func (repository *PostgresRepository) Availability(ctx context.Context, query PublicAvailabilityQuery) (PublicAvailability, error) {
	record, err := repository.loadPublicMeeting(ctx, query.Username, query.ViewerID)
	if err != nil {
		return PublicAvailability{}, err
	}
	location := meetingLocation(record.Timezone)
	now := time.Now().In(location)
	minimum := localDate(now)
	maximum := localDate(now.AddDate(0, 0, 365))
	selected, parseErr := time.ParseInLocation("2006-01-02", strings.TrimSpace(query.Date), location)
	if parseErr != nil {
		selected = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)
	}
	maximumDate := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location).AddDate(0, 0, 365)
	if selected.Before(time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)) || selected.After(maximumDate) {
		selected = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)
	}
	day := strings.ToLower(selected.Weekday().String())
	rows, err := repository.pool.Query(ctx, `SELECT slot.id::text,slot.meeting_type,to_char(slot.starts_at,'HH24:MI'),to_char(slot.ends_at,'HH24:MI'),slot.time_label,COALESCE(slot.description,'')
FROM learning.instructor_meeting_times slot
WHERE slot.meeting_id=$1::uuid AND slot.day_label=$2 AND slot.starts_at IS NOT NULL AND slot.ends_at IS NOT NULL
AND NOT EXISTS(SELECT 1 FROM learning.meeting_bookings booking WHERE booking.meeting_time_id=slot.id AND booking.booking_date=$3::date
  AND booking.status IN ('pending','open') AND (booking.reserved_at IS NOT NULL OR booking.checkout_expires_at>CURRENT_TIMESTAMP))
ORDER BY slot.starts_at,slot.id`, record.MeetingID, day, localDate(selected))
	if err != nil {
		return PublicAvailability{}, fmt.Errorf("list public meeting availability: %w", err)
	}
	defer rows.Close()
	slots := make([]PublicSlot, 0)
	for rows.Next() {
		var slot PublicSlot
		if err := rows.Scan(&slot.PublicID, &slot.MeetingType, &slot.StartTime, &slot.EndTime, &slot.TimeLabel, &slot.Description); err != nil {
			return PublicAvailability{}, err
		}
		start, startErr := time.ParseInLocation("15:04", slot.StartTime, location)
		end, endErr := time.ParseInLocation("15:04", slot.EndTime, location)
		if startErr != nil || endErr != nil {
			continue
		}
		slot.DurationMinutes = int(end.Sub(start).Minutes())
		startsAt := time.Date(selected.Year(), selected.Month(), selected.Day(), start.Hour(), start.Minute(), 0, 0, location)
		if !startsAt.After(now) {
			continue
		}
		slot.AvailableTypes, slot.OnlinePriceMinor, slot.InPersonPriceMinor = publicSlotPrices(record, slot.MeetingType, slot.DurationMinutes, 1)
		slots = append(slots, slot)
	}
	if err := rows.Err(); err != nil {
		return PublicAvailability{}, err
	}
	return PublicAvailability{
		Instructor:   PublicInstructor{PublicID: record.InstructorID, Username: record.Username, Name: record.Name, Headline: record.Headline, Bio: record.Bio, AvatarURL: repository.publicAssetURL(record.AvatarPath), ProfileURL: repository.publicWebURL + "/users/" + url.PathEscape(record.Username) + "/profile"},
		Settings:     PublicMeetingSettings{PublicID: record.MeetingID, Currency: record.Currency, Timezone: record.Timezone, OnlineAmountMinor: record.OnlineAmount, DiscountPercent: record.Discount, InPerson: record.InPerson, InPersonAmountMinor: record.InPersonAmount, GroupMeeting: record.GroupMeeting, OnlineGroupMinStudents: record.OnlineGroupMin, OnlineGroupMaxStudents: record.OnlineGroupMax, OnlineGroupAmountMinor: record.OnlineGroupAmount, InPersonGroupMinStudents: record.InPersonGroupMin, InPersonGroupMaxStudents: record.InPersonGroupMax, InPersonGroupAmountMinor: record.InPersonGroupAmount, PackagesEnabled: record.PackagesEnabled},
		SelectedDate: localDate(selected), MinimumDate: minimum, MaximumDate: maximum, DayLabel: day, Slots: slots, IsOwner: query.ViewerID != "" && query.ViewerID == record.InstructorID,
	}, nil
}

func (repository *PostgresRepository) Reserve(ctx context.Context, command ReserveCommand) (ReserveResult, error) {
	payload, err := json.Marshal(struct {
		Username, SlotID, Date, MeetingType string
		Participants                        int
		Description                         string
	}{command.Username, command.SlotID, command.Date, command.MeetingType, command.ParticipantCount, command.Description})
	if err != nil {
		return ReserveResult{}, err
	}
	digest := sha256.Sum256(payload)
	requestHash := hex.EncodeToString(digest[:])
	return platformdatabase.RetrySerializable(ctx, func() (ReserveResult, error) {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return ReserveResult{}, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1||':'||$2,0))`, publicReservationScope, command.IdempotencyKey); err != nil {
			return ReserveResult{}, err
		}
		var storedHash, storedOwner string
		var storedBody []byte
		var completed *time.Time
		err = tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),response_body,completed_at FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2`, publicReservationScope, command.IdempotencyKey).Scan(&storedHash, &storedOwner, &storedBody, &completed)
		if err == nil {
			if storedHash != requestHash || storedOwner != command.ActorID || completed == nil {
				return ReserveResult{}, ErrIdempotencyConflict
			}
			var replay ReserveResult
			if json.Unmarshal(storedBody, &replay) != nil {
				return ReserveResult{}, ErrIdempotencyConflict
			}
			replay.Reused = true
			if err = tx.Commit(ctx); err != nil {
				return ReserveResult{}, err
			}
			return replay, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return ReserveResult{}, err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at) VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours')`, publicReservationScope, command.IdempotencyKey, requestHash, command.ActorID); err != nil {
			return ReserveResult{}, err
		}

		var record publicMeetingRecord
		var slotID, slotType, slotDay, startsText, endsText string
		err = tx.QueryRow(ctx, `SELECT meeting.id::text,instructor.id::text,COALESCE(instructor.username::text,''),instructor.display_name,
COALESCE(profile.headline,''),COALESCE(profile.bio,''),COALESCE(profile.avatar_path,''),meeting.currency,
COALESCE(NULLIF(preference.timezone,''),'UTC'),COALESCE(meeting.online_amount_minor,0),meeting.discount_percent,meeting.in_person,
meeting.in_person_amount_minor,meeting.group_meeting,meeting.online_group_min_students,meeting.online_group_max_students,
meeting.online_group_amount_minor,meeting.in_person_group_min_students,meeting.in_person_group_max_students,meeting.in_person_group_amount_minor,
meeting.packages_enabled,slot.id::text,slot.meeting_type,slot.day_label,to_char(slot.starts_at,'HH24:MI'),to_char(slot.ends_at,'HH24:MI')
FROM learning.instructor_meetings meeting JOIN identity.accounts instructor ON instructor.id=meeting.creator_id
JOIN learning.instructor_meeting_times slot ON slot.meeting_id=meeting.id
LEFT JOIN identity.account_profiles profile ON profile.account_id=instructor.id
LEFT JOIN identity.account_preferences preference ON preference.account_id=instructor.id
WHERE lower(instructor.username::text)=lower($1) AND slot.id=$2::uuid AND NOT meeting.disabled AND instructor.status='active' AND instructor.deleted_at IS NULL
FOR UPDATE OF meeting,slot`, command.Username, command.SlotID).Scan(&record.MeetingID, &record.InstructorID, &record.Username, &record.Name, &record.Headline, &record.Bio, &record.AvatarPath, &record.Currency, &record.Timezone, &record.OnlineAmount, &record.Discount, &record.InPerson, &record.InPersonAmount, &record.GroupMeeting, &record.OnlineGroupMin, &record.OnlineGroupMax, &record.OnlineGroupAmount, &record.InPersonGroupMin, &record.InPersonGroupMax, &record.InPersonGroupAmount, &record.PackagesEnabled, &slotID, &slotType, &slotDay, &startsText, &endsText)
		if errors.Is(err, pgx.ErrNoRows) {
			return ReserveResult{}, ErrSlotUnavailable
		}
		if err != nil {
			return ReserveResult{}, err
		}
		if record.InstructorID == command.ActorID {
			return ReserveResult{}, ErrMeetingOwner
		}
		var blocked bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM professional.blocks WHERE (blocker_id=$1::uuid AND blocked_id=$2::uuid) OR (blocker_id=$2::uuid AND blocked_id=$1::uuid))`, command.ActorID, record.InstructorID).Scan(&blocked); err != nil {
			return ReserveResult{}, err
		}
		if blocked {
			return ReserveResult{}, ErrMeetingBlocked
		}
		location := meetingLocation(record.Timezone)
		date, err := time.ParseInLocation("2006-01-02", command.Date, location)
		if err != nil {
			return ReserveResult{}, ErrSlotUnavailable
		}
		startClock, startErr := time.ParseInLocation("15:04", startsText, location)
		endClock, endErr := time.ParseInLocation("15:04", endsText, location)
		if startErr != nil || endErr != nil {
			return ReserveResult{}, ErrSlotUnavailable
		}
		startsAt := time.Date(date.Year(), date.Month(), date.Day(), startClock.Hour(), startClock.Minute(), 0, 0, location)
		endsAt := time.Date(date.Year(), date.Month(), date.Day(), endClock.Hour(), endClock.Minute(), 0, 0, location)
		if strings.ToLower(date.Weekday().String()) != strings.ToLower(slotDay) || !startsAt.After(time.Now()) || startsAt.After(time.Now().AddDate(1, 0, 0)) {
			return ReserveResult{}, ErrSlotUnavailable
		}
		if command.ParticipantCount < 1 {
			return ReserveResult{}, ErrParticipantCount
		}
		amount, priceErr := reservationPrice(record, slotType, command.MeetingType, command.ParticipantCount, int(endsAt.Sub(startsAt).Minutes()))
		if priceErr != nil {
			return ReserveResult{}, priceErr
		}
		if _, err = tx.Exec(ctx, `UPDATE learning.meeting_bookings SET status='canceled',updated_at=CURRENT_TIMESTAMP WHERE meeting_time_id=$1::uuid AND booking_date=$2::date AND status='pending' AND reserved_at IS NULL AND checkout_expires_at<=CURRENT_TIMESTAMP`, slotID, command.Date); err != nil {
			return ReserveResult{}, err
		}
		bookingID := uuid.NewString()
		free := amount == 0
		var reserved any
		var checkoutExpires any
		if free {
			reserved = time.Now().UTC()
		} else {
			checkoutExpires = time.Now().UTC().Add(30 * time.Minute)
		}
		err = tx.QueryRow(ctx, `INSERT INTO learning.meeting_bookings(id,meeting_time_id,learner_id,booking_date,starts_at,ends_at,currency,paid_amount_minor,meeting_type,participant_count,discount_percent,description,status,locked_at,reserved_at,checkout_expires_at,created_at)
VALUES($1::uuid,$2::uuid,$3::uuid,$4::date,$5,$6,$7,$8,$9,$10,$11,NULLIF($12,''),'pending',CASE WHEN $13::boolean THEN NULL ELSE CURRENT_TIMESTAMP END,$14,$15,CURRENT_TIMESTAMP) RETURNING id::text`, bookingID, slotID, command.ActorID, command.Date, startsAt.UTC(), endsAt.UTC(), record.Currency, amount, command.MeetingType, command.ParticipantCount, record.Discount, strings.TrimSpace(command.Description), free, reserved, checkoutExpires).Scan(&bookingID)
		if err != nil {
			if constraintName(err) == "learning_meeting_bookings_active_slot_unique_idx" {
				return ReserveResult{}, ErrSlotUnavailable
			}
			return ReserveResult{}, err
		}
		result := ReserveResult{BookingPublicID: bookingID, Currency: record.Currency, AmountMinor: amount, Free: free, RedirectTo: "/panel/meetings/reservation"}
		if !free {
			if err = tx.QueryRow(ctx, `INSERT INTO commerce.cart_items(account_id,item_kind,meeting_booking_id,quantity) VALUES($1::uuid,'meeting_booking',$2::uuid,1) RETURNING id::text`, command.ActorID, bookingID).Scan(&result.CartItemPublicID); err != nil {
				return ReserveResult{}, err
			}
			result.RedirectTo = "/cart"
		}
		if err = recordPublicReservation(ctx, tx, command.ActorID, bookingID, free, amount, record.Currency); err != nil {
			return ReserveResult{}, err
		}
		encoded, _ := json.Marshal(result)
		if _, err = tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=201,response_body=$3::jsonb,completed_at=CURRENT_TIMESTAMP WHERE scope=$1 AND idempotency_key=$2`, publicReservationScope, command.IdempotencyKey, encoded); err != nil {
			return ReserveResult{}, err
		}
		if err = tx.Commit(ctx); err != nil {
			return ReserveResult{}, err
		}
		return result, nil
	})
}

func (repository *PostgresRepository) loadPublicMeeting(ctx context.Context, username, viewerID string) (publicMeetingRecord, error) {
	var value publicMeetingRecord
	err := repository.pool.QueryRow(ctx, `SELECT meeting.id::text,instructor.id::text,COALESCE(instructor.username::text,''),instructor.display_name,
COALESCE(profile.headline,''),COALESCE(profile.bio,''),COALESCE(profile.avatar_path,''),meeting.currency,
COALESCE(NULLIF(preference.timezone,''),'UTC'),COALESCE(meeting.online_amount_minor,0),meeting.discount_percent,meeting.in_person,
meeting.in_person_amount_minor,meeting.group_meeting,meeting.online_group_min_students,meeting.online_group_max_students,
meeting.online_group_amount_minor,meeting.in_person_group_min_students,meeting.in_person_group_max_students,meeting.in_person_group_amount_minor,meeting.packages_enabled
FROM learning.instructor_meetings meeting JOIN identity.accounts instructor ON instructor.id=meeting.creator_id
LEFT JOIN identity.account_profiles profile ON profile.account_id=instructor.id LEFT JOIN identity.account_preferences preference ON preference.account_id=instructor.id
WHERE lower(instructor.username::text)=lower($1) AND NOT meeting.disabled AND instructor.status='active' AND instructor.deleted_at IS NULL
AND ($2='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=NULLIF($2,'')::uuid AND block.blocked_id=instructor.id) OR (block.blocked_id=NULLIF($2,'')::uuid AND block.blocker_id=instructor.id)))`, strings.TrimSpace(username), viewerID).Scan(&value.MeetingID, &value.InstructorID, &value.Username, &value.Name, &value.Headline, &value.Bio, &value.AvatarPath, &value.Currency, &value.Timezone, &value.OnlineAmount, &value.Discount, &value.InPerson, &value.InPersonAmount, &value.GroupMeeting, &value.OnlineGroupMin, &value.OnlineGroupMax, &value.OnlineGroupAmount, &value.InPersonGroupMin, &value.InPersonGroupMax, &value.InPersonGroupAmount, &value.PackagesEnabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return value, ErrInstructorNotFound
	}
	return value, err
}

func publicSlotPrices(record publicMeetingRecord, slotType string, minutes, participants int) ([]string, *int64, *int64) {
	types := []string{}
	var online, inPerson *int64
	if slotType == "all" || slotType == "online" {
		if value, err := reservationPrice(record, slotType, "online", participants, minutes); err == nil {
			online = &value
			types = append(types, "online")
		}
	}
	if record.InPerson && (slotType == "all" || slotType == "in_person") {
		if value, err := reservationPrice(record, slotType, "in_person", participants, minutes); err == nil {
			inPerson = &value
			types = append(types, "in_person")
		}
	}
	return types, online, inPerson
}

func reservationPrice(record publicMeetingRecord, slotType, meetingType string, participants, minutes int) (int64, error) {
	if participants < 1 || minutes < 1 {
		return 0, ErrParticipantCount
	}
	if meetingType != "online" && meetingType != "in_person" {
		return 0, ErrMeetingUnavailable
	}
	if slotType != "all" && slotType != meetingType {
		return 0, ErrMeetingUnavailable
	}
	rate := record.OnlineAmount
	if meetingType == "in_person" {
		if !record.InPerson || record.InPersonAmount == nil {
			return 0, ErrMeetingUnavailable
		}
		rate = *record.InPersonAmount
	}
	if record.GroupMeeting {
		var min, max *int
		var group *int64
		if meetingType == "online" {
			min, max, group = record.OnlineGroupMin, record.OnlineGroupMax, record.OnlineGroupAmount
		} else {
			min, max, group = record.InPersonGroupMin, record.InPersonGroupMax, record.InPersonGroupAmount
		}
		if max != nil && participants > *max {
			return 0, ErrParticipantCount
		}
		if min != nil && participants >= *min && group != nil {
			rate = *group
		}
		rate *= int64(participants)
	} else if participants != 1 {
		return 0, ErrParticipantCount
	}
	amount := (rate*int64(minutes) + 30) / 60
	if record.Discount != nil {
		amount = amount * int64(100-*record.Discount) / 100
	}
	return amount, nil
}

func meetingLocation(name string) *time.Location {
	location, err := time.LoadLocation(strings.TrimSpace(name))
	if err != nil {
		return time.UTC
	}
	return location
}
func localDate(value time.Time) string { return value.Format("2006-01-02") }
func (repository *PostgresRepository) publicAssetURL(path string) string {
	path = strings.TrimSpace(path)
	if path == "" || strings.HasPrefix(path, "data:") {
		return ""
	}
	if strings.HasPrefix(path, "https://") || strings.HasPrefix(path, "http://") {
		return path
	}
	return repository.publicWebURL + "/" + strings.TrimLeft(path, "/")
}
func constraintName(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.ConstraintName
	}
	return ""
}

func recordPublicReservation(ctx context.Context, tx pgx.Tx, actorID, bookingID string, free bool, amount int64, currency string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes) VALUES($1::uuid,'learning.meeting_booking.created','meeting_booking',$2,jsonb_build_object('free',$3::boolean,'amount_minor',$4::bigint,'currency',$5::text))`, actorID, bookingID, free, amount, currency); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('meeting_booking',$1,'MeetingBookingCreated',jsonb_build_object('booking_public_id',$1::text,'learner_public_id',$2::text,'free',$3::boolean),'{"contains_private_data":false}'::jsonb)`, bookingID, actorID, free)
	return err
}
