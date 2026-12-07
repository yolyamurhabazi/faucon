package meetingsettings

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	platformdatabase "lms.local/platform/internal/platform/database"
)

const (
	settingsUpdateScope = "learning.meeting_settings.update"
	slotCreateScope     = "learning.meeting_settings.slot.create"
	slotDeleteScope     = "learning.meeting_settings.slot.delete"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

type mutationMarker struct{ reused bool }

type queryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (repository *PostgresRepository) Get(ctx context.Context, actorID string) (Workspace, error) {
	return loadWorkspace(ctx, repository.pool, actorID)
}

func (repository *PostgresRepository) Update(ctx context.Context, command UpdateSettingsCommand) (MutationResult, error) {
	hash, err := commandHash(struct {
		Enabled, InPerson, GroupMeeting, PackagesEnabled                                                   bool
		Currency                                                                                           string
		OnlineAmountMinor                                                                                  int64
		DiscountPercent                                                                                    *int
		InPersonAmountMinor, OnlineGroupAmountMinor, InPersonGroupAmountMinor                              *int64
		OnlineGroupMinStudents, OnlineGroupMaxStudents, InPersonGroupMinStudents, InPersonGroupMaxStudents *int
	}{command.Enabled, command.InPerson, command.GroupMeeting, command.PackagesEnabled, command.Currency, command.OnlineAmountMinor, command.DiscountPercent, command.InPersonAmountMinor, command.OnlineGroupAmountMinor, command.InPersonGroupAmountMinor, command.OnlineGroupMinStudents, command.OnlineGroupMaxStudents, command.InPersonGroupMinStudents, command.InPersonGroupMaxStudents})
	if err != nil {
		return MutationResult{}, err
	}
	marker, err := platformdatabase.RetrySerializable(ctx, func() (mutationMarker, error) {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return mutationMarker{}, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		reused, err := reserveIdempotency(ctx, tx, settingsUpdateScope, command.IdempotencyKey, hash, command.ActorID)
		if err != nil {
			return mutationMarker{}, err
		}
		if reused {
			if err := tx.Commit(ctx); err != nil {
				return mutationMarker{}, err
			}
			return mutationMarker{reused: true}, nil
		}

		meetingID := uuid.NewString()
		err = tx.QueryRow(ctx, `INSERT INTO learning.instructor_meetings(
id,creator_id,currency,online_amount_minor,discount_percent,in_person,in_person_amount_minor,group_meeting,
online_group_min_students,online_group_max_students,online_group_amount_minor,in_person_group_min_students,
in_person_group_max_students,in_person_group_amount_minor,packages_enabled,disabled,created_at,updated_at)
VALUES($1::uuid,$2::uuid,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,NOT $16,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)
ON CONFLICT (creator_id) DO UPDATE SET currency=EXCLUDED.currency,online_amount_minor=EXCLUDED.online_amount_minor,
discount_percent=EXCLUDED.discount_percent,in_person=EXCLUDED.in_person,in_person_amount_minor=EXCLUDED.in_person_amount_minor,
group_meeting=EXCLUDED.group_meeting,online_group_min_students=EXCLUDED.online_group_min_students,
online_group_max_students=EXCLUDED.online_group_max_students,online_group_amount_minor=EXCLUDED.online_group_amount_minor,
in_person_group_min_students=EXCLUDED.in_person_group_min_students,in_person_group_max_students=EXCLUDED.in_person_group_max_students,
in_person_group_amount_minor=EXCLUDED.in_person_group_amount_minor,packages_enabled=EXCLUDED.packages_enabled,
disabled=EXCLUDED.disabled,updated_at=CURRENT_TIMESTAMP RETURNING id::text`, meetingID, command.ActorID, command.Currency,
			command.OnlineAmountMinor, command.DiscountPercent, command.InPerson, command.InPersonAmountMinor, command.GroupMeeting,
			command.OnlineGroupMinStudents, command.OnlineGroupMaxStudents, command.OnlineGroupAmountMinor,
			command.InPersonGroupMinStudents, command.InPersonGroupMaxStudents, command.InPersonGroupAmountMinor,
			command.PackagesEnabled, command.Enabled).Scan(&meetingID)
		if err != nil {
			return mutationMarker{}, fmt.Errorf("upsert meeting settings: %w", err)
		}
		if err := recordChange(ctx, tx, command.ActorID, meetingID, "learning.meeting_settings.updated", "MeetingSettingsUpdated"); err != nil {
			return mutationMarker{}, err
		}
		if err := completeIdempotency(ctx, tx, settingsUpdateScope, command.IdempotencyKey, meetingID); err != nil {
			return mutationMarker{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return mutationMarker{}, err
		}
		return mutationMarker{}, nil
	})
	if err != nil {
		return MutationResult{}, err
	}
	workspace, err := repository.Get(ctx, command.ActorID)
	return MutationResult{Workspace: workspace, Reused: marker.reused}, err
}

func (repository *PostgresRepository) CreateSlot(ctx context.Context, command CreateSlotCommand) (MutationResult, error) {
	hash, err := commandHash(struct{ Day, MeetingType, StartTime, EndTime, Description string }{command.Day, command.MeetingType, command.StartTime, command.EndTime, command.Description})
	if err != nil {
		return MutationResult{}, err
	}
	marker, err := platformdatabase.RetrySerializable(ctx, func() (mutationMarker, error) {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return mutationMarker{}, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		reused, err := reserveIdempotency(ctx, tx, slotCreateScope, command.IdempotencyKey, hash, command.ActorID)
		if err != nil {
			return mutationMarker{}, err
		}
		if reused {
			if err := tx.Commit(ctx); err != nil {
				return mutationMarker{}, err
			}
			return mutationMarker{reused: true}, nil
		}

		var meetingID string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM learning.instructor_meetings WHERE creator_id=$1::uuid FOR UPDATE`, command.ActorID).Scan(&meetingID); errors.Is(err, pgx.ErrNoRows) {
			return mutationMarker{}, ErrNotConfigured
		} else if err != nil {
			return mutationMarker{}, err
		}
		var overlaps bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM learning.instructor_meeting_times
WHERE meeting_id=$1::uuid AND day_label=$2 AND (meeting_type=$3 OR meeting_type='all' OR $3='all')
AND starts_at < $5::time AND ends_at > $4::time)`, meetingID, command.Day, command.MeetingType, command.StartTime, command.EndTime).Scan(&overlaps); err != nil {
			return mutationMarker{}, err
		}
		if overlaps {
			return mutationMarker{}, ErrSlotConflict
		}
		slotID := uuid.NewString()
		_, err = tx.Exec(ctx, `INSERT INTO learning.instructor_meeting_times
(id,meeting_id,meeting_type,day_label,time_label,starts_at,ends_at,description,created_at,updated_at)
VALUES($1::uuid,$2::uuid,$3,$4,$5,$6::time,$7::time,NULLIF($8,''),CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`,
			slotID, meetingID, command.MeetingType, command.Day, command.StartTime+"-"+command.EndTime, command.StartTime, command.EndTime, command.Description)
		if err != nil {
			var postgresError *pgconn.PgError
			if errors.As(err, &postgresError) && postgresError.Code == "23505" {
				return mutationMarker{}, ErrSlotConflict
			}
			return mutationMarker{}, fmt.Errorf("create meeting slot: %w", err)
		}
		if err := recordChange(ctx, tx, command.ActorID, slotID, "learning.meeting_slot.created", "MeetingSlotCreated"); err != nil {
			return mutationMarker{}, err
		}
		if err := completeIdempotency(ctx, tx, slotCreateScope, command.IdempotencyKey, slotID); err != nil {
			return mutationMarker{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return mutationMarker{}, err
		}
		return mutationMarker{}, nil
	})
	if err != nil {
		return MutationResult{}, err
	}
	workspace, err := repository.Get(ctx, command.ActorID)
	return MutationResult{Workspace: workspace, Reused: marker.reused}, err
}

func (repository *PostgresRepository) DeleteSlot(ctx context.Context, command DeleteSlotCommand) (MutationResult, error) {
	hash, err := commandHash(struct{ SlotID string }{command.SlotID})
	if err != nil {
		return MutationResult{}, err
	}
	marker, err := platformdatabase.RetrySerializable(ctx, func() (mutationMarker, error) {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return mutationMarker{}, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		reused, err := reserveIdempotency(ctx, tx, slotDeleteScope, command.IdempotencyKey, hash, command.ActorID)
		if err != nil {
			return mutationMarker{}, err
		}
		if reused {
			if err := tx.Commit(ctx); err != nil {
				return mutationMarker{}, err
			}
			return mutationMarker{reused: true}, nil
		}
		result, err := tx.Exec(ctx, `DELETE FROM learning.instructor_meeting_times slot USING learning.instructor_meetings meeting
WHERE slot.id=$1::uuid AND slot.meeting_id=meeting.id AND meeting.creator_id=$2::uuid`, command.SlotID, command.ActorID)
		if err != nil {
			var postgresError *pgconn.PgError
			if errors.As(err, &postgresError) && (postgresError.Code == "23503" || postgresError.Code == "23001") {
				return mutationMarker{}, ErrSlotBooked
			}
			return mutationMarker{}, fmt.Errorf("delete meeting slot: %w", err)
		}
		if result.RowsAffected() == 0 {
			return mutationMarker{}, ErrSlotNotFound
		}
		if err := recordChange(ctx, tx, command.ActorID, command.SlotID, "learning.meeting_slot.deleted", "MeetingSlotDeleted"); err != nil {
			return mutationMarker{}, err
		}
		if err := completeIdempotency(ctx, tx, slotDeleteScope, command.IdempotencyKey, command.SlotID); err != nil {
			return mutationMarker{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return mutationMarker{}, err
		}
		return mutationMarker{}, nil
	})
	if err != nil {
		return MutationResult{}, err
	}
	workspace, err := repository.Get(ctx, command.ActorID)
	return MutationResult{Workspace: workspace, Reused: marker.reused}, err
}

func loadWorkspace(ctx context.Context, database queryer, actorID string) (Workspace, error) {
	workspace := Workspace{Settings: Settings{Currency: "USD"}, Slots: make([]Slot, 0)}
	var meetingID string
	err := database.QueryRow(ctx, `SELECT id::text,NOT disabled,currency,COALESCE(online_amount_minor,0),discount_percent,
in_person,in_person_amount_minor,group_meeting,online_group_min_students,online_group_max_students,
online_group_amount_minor,in_person_group_min_students,in_person_group_max_students,in_person_group_amount_minor,packages_enabled
FROM learning.instructor_meetings WHERE creator_id=$1::uuid`, actorID).Scan(&meetingID, &workspace.Settings.Enabled,
		&workspace.Settings.Currency, &workspace.Settings.OnlineAmountMinor, &workspace.Settings.DiscountPercent,
		&workspace.Settings.InPerson, &workspace.Settings.InPersonAmountMinor, &workspace.Settings.GroupMeeting,
		&workspace.Settings.OnlineGroupMinStudents, &workspace.Settings.OnlineGroupMaxStudents, &workspace.Settings.OnlineGroupAmountMinor,
		&workspace.Settings.InPersonGroupMinStudents, &workspace.Settings.InPersonGroupMaxStudents, &workspace.Settings.InPersonGroupAmountMinor,
		&workspace.Settings.PackagesEnabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return workspace, nil
	}
	if err != nil {
		return Workspace{}, fmt.Errorf("load meeting settings: %w", err)
	}
	workspace.Settings.PublicID, workspace.Settings.Configured = meetingID, true
	rows, err := database.Query(ctx, `SELECT id::text,day_label,meeting_type,to_char(starts_at,'HH24:MI'),to_char(ends_at,'HH24:MI'),time_label,
COALESCE(description,''),created_at FROM learning.instructor_meeting_times WHERE meeting_id=$1::uuid
ORDER BY CASE day_label WHEN 'monday' THEN 1 WHEN 'tuesday' THEN 2 WHEN 'wednesday' THEN 3 WHEN 'thursday' THEN 4
WHEN 'friday' THEN 5 WHEN 'saturday' THEN 6 ELSE 7 END,starts_at,id`, meetingID)
	if err != nil {
		return Workspace{}, fmt.Errorf("load meeting slots: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var slot Slot
		var createdAt time.Time
		if err := rows.Scan(&slot.PublicID, &slot.Day, &slot.MeetingType, &slot.StartTime, &slot.EndTime, &slot.TimeLabel, &slot.Description, &createdAt); err != nil {
			return Workspace{}, fmt.Errorf("scan meeting slot: %w", err)
		}
		slot.CreatedAt = createdAt.UTC().Format(time.RFC3339Nano)
		workspace.Slots = append(workspace.Slots, slot)
		workspace.Summary.SlotCount++
		start, startErr := time.Parse("15:04", slot.StartTime)
		end, endErr := time.Parse("15:04", slot.EndTime)
		if startErr == nil && endErr == nil {
			workspace.Summary.WeeklyMinutes += int(end.Sub(start).Minutes())
		}
		if slot.MeetingType == "online" || slot.MeetingType == "all" {
			workspace.Summary.OnlineSlots++
		}
		if slot.MeetingType == "in_person" || slot.MeetingType == "all" {
			workspace.Summary.InPersonSlots++
		}
	}
	if err := rows.Err(); err != nil {
		return Workspace{}, err
	}
	return workspace, nil
}

func reserveIdempotency(ctx context.Context, tx pgx.Tx, scope, key, hash, actorID string) (bool, error) {
	result, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at)
VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, scope, key, hash, actorID)
	if err != nil {
		return false, err
	}
	if result.RowsAffected() == 1 {
		return false, nil
	}
	var storedHash, ownerID string
	var completedAt *time.Time
	if err := tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),completed_at FROM platform.idempotency_keys
WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, key).Scan(&storedHash, &ownerID, &completedAt); err != nil {
		return false, err
	}
	if storedHash != hash || ownerID != actorID || completedAt == nil {
		return false, ErrIdempotencyConflict
	}
	return true, nil
}

func completeIdempotency(ctx context.Context, tx pgx.Tx, scope, key, resourceID string) error {
	body, _ := json.Marshal(map[string]string{"resource_public_id": resourceID})
	_, err := tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=200,response_body=$3::jsonb,completed_at=CURRENT_TIMESTAMP
WHERE scope=$1 AND idempotency_key=$2`, scope, key, body)
	return err
}

func recordChange(ctx context.Context, tx pgx.Tx, actorID, resourceID, action, eventType string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes)
VALUES($1::uuid,$2,'meeting_availability',$3,'{}'::jsonb)`, actorID, action, resourceID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
VALUES('meeting_availability',$1::text,$2::text,jsonb_build_object('resource_public_id',$1::text,'actor_public_id',$3::text),'{"contains_private_data":false}'::jsonb)`, resourceID, eventType, actorID)
	return err
}

func commandHash(value any) (string, error) {
	payload, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
}
