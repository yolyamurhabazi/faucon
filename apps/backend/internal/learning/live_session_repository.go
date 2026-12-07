package learning

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type liveSessionFacts struct {
	overview         LiveSessionOverview
	joinURL          string
	moderator        bool
	extraJoinMinutes int
}

type liveSessionQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (repository *PostgresRepository) GetLiveSession(
	ctx context.Context,
	accountID string,
	privileged bool,
	courseIdentifier string,
	itemID string,
	locale string,
) (LiveSessionOverview, error) {
	facts, err := repository.loadLiveSession(ctx, repository.pool, accountID, privileged, courseIdentifier, itemID, locale)
	if err != nil {
		return LiveSessionOverview{}, err
	}
	return facts.overview, nil
}

func (repository *PostgresRepository) JoinLiveSession(
	ctx context.Context,
	accountID string,
	privileged bool,
	courseIdentifier string,
	itemID string,
	locale string,
) (LiveSessionJoin, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return LiveSessionJoin{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	facts, err := repository.loadLiveSession(ctx, tx, accountID, privileged, courseIdentifier, itemID, locale)
	if err != nil {
		return LiveSessionJoin{}, err
	}
	if strings.TrimSpace(facts.joinURL) == "" {
		return LiveSessionJoin{}, ErrLiveSessionUnavailable
	}
	if !facts.overview.Joinable {
		return LiveSessionJoin{}, ErrLiveSessionClosed
	}
	target, valid := validExternalCourseFileURL(facts.joinURL)
	if !valid {
		return LiveSessionJoin{}, ErrLiveSessionUnavailable
	}
	facts.joinURL = target

	recorded := false
	if facts.overview.AttendanceEnabled && !facts.moderator {
		status := "present"
		if facts.overview.ScheduledAt != nil && time.Now().UTC().After(facts.overview.ScheduledAt.Add(time.Duration(facts.extraJoinMinutes)*time.Minute)) {
			status = "late"
		}
		var attendanceID string
		err = tx.QueryRow(ctx, `
INSERT INTO learning.live_session_attendance (
    session_item_id, account_id, status, source_kind, joined_at
) VALUES ($1::uuid, $2::uuid, $3, 'join', CURRENT_TIMESTAMP)
ON CONFLICT (session_item_id, account_id) DO NOTHING
RETURNING id::text`, itemID, accountID, status).Scan(&attendanceID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return LiveSessionJoin{}, fmt.Errorf("record live session attendance: %w", err)
		}
		recorded = err == nil
		if recorded {
			if _, err := tx.Exec(ctx, `
INSERT INTO platform.outbox_events (aggregate_type, aggregate_id, event_type, payload, metadata)
VALUES ('live_session_attendance', $1, 'LiveSessionJoined', jsonb_build_object(
    'account_public_id', $2::text,
    'session_public_id', $3::text,
    'course_public_id', $4::text,
    'attendance_status', $5::text
), '{"contains_private_data":false}'::jsonb)`, attendanceID, accountID, itemID, facts.overview.CoursePublicID, status); err != nil {
				return LiveSessionJoin{}, fmt.Errorf("record live session join event: %w", err)
			}
			if _, err := tx.Exec(ctx, `
INSERT INTO platform.audit_events (
    actor_public_id, action, resource_type, resource_public_id, changes, context
) VALUES (
    $1::uuid, 'learning.live_session.joined', 'live_session', $2,
    jsonb_build_object('attendance_status', $3::text),
    jsonb_build_object('course_public_id', $4::text)
)`, accountID, itemID, status, facts.overview.CoursePublicID); err != nil {
				return LiveSessionJoin{}, fmt.Errorf("audit live session join: %w", err)
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return LiveSessionJoin{}, err
	}
	return LiveSessionJoin{RedirectURL: facts.joinURL, AttendanceRecorded: recorded}, nil
}

func (repository *PostgresRepository) loadLiveSession(
	ctx context.Context,
	query liveSessionQuerier,
	accountID string,
	privileged bool,
	courseIdentifier string,
	itemID string,
	locale string,
) (liveSessionFacts, error) {
	var facts liveSessionFacts
	var joinBeforeMinutes int
	var scheduledAt *time.Time
	err := query.QueryRow(ctx, `
SELECT session.chapter_item_id::text, course.id::text, course.slug,
       COALESCE(translation.title, ''), COALESCE(translation.description, ''),
       COALESCE(session.provider, ''), session.scheduled_at,
       COALESCE(session.duration_minutes, 0), session.extra_join_minutes,
       session.attendance_enabled, COALESCE(attendance.status, ''),
       COALESCE(access.join_url, ''), COALESCE(access.join_before_minutes, 15),
       ($2::boolean OR course.creator_id = $1::uuid OR course.teacher_id = $1::uuid),
       ($2::boolean OR course.creator_id = $1::uuid OR course.teacher_id = $1::uuid OR
        enrollment.access_granted_at + make_interval(days => session.access_after_days) <= CURRENT_TIMESTAMP)
FROM learning.courses course
JOIN learning.chapters chapter ON chapter.course_id = course.id AND chapter.status = 'active'
JOIN learning.chapter_items item ON item.chapter_id = chapter.id AND item.item_type = 'session'
JOIN learning.live_sessions session ON session.chapter_item_id = item.id
    AND session.status = 'active' AND session.deleted_at IS NULL
LEFT JOIN learning.live_session_access access ON access.chapter_item_id = session.chapter_item_id
LEFT JOIN learning.live_session_attendance attendance
    ON attendance.session_item_id = session.chapter_item_id AND attendance.account_id = $1::uuid
LEFT JOIN LATERAL (
    SELECT value.access_granted_at
    FROM learning.enrollments value
    WHERE value.account_id = $1::uuid AND value.course_id = course.id
      AND value.status IN ('active', 'completed') AND value.revoked_at IS NULL
      AND (value.access_expires_at IS NULL OR value.access_expires_at > CURRENT_TIMESTAMP)
    ORDER BY value.access_granted_at DESC, value.id DESC LIMIT 1
) enrollment ON true
LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.live_session_translations", "chapter_item_id", "session.chapter_item_id", "$5", "title, description")+`) translation ON true
WHERE course.deleted_at IS NULL AND course.status = 'active'
  AND (course.id::text = $3 OR course.slug = $3)
  AND item.id = $4::uuid
  AND ($2::boolean OR course.creator_id = $1::uuid OR course.teacher_id = $1::uuid OR enrollment.access_granted_at IS NOT NULL)
LIMIT 1`, accountID, privileged, strings.TrimSpace(courseIdentifier), strings.TrimSpace(itemID), normalizeLocale(locale)).Scan(
		&facts.overview.SessionPublicID, &facts.overview.CoursePublicID, &facts.overview.CourseSlug,
		&facts.overview.Title, &facts.overview.Description, &facts.overview.Provider, &scheduledAt,
		&facts.overview.DurationMinutes, &facts.extraJoinMinutes, &facts.overview.AttendanceEnabled,
		&facts.overview.AttendanceStatus, &facts.joinURL, &joinBeforeMinutes, &facts.moderator,
		&facts.overview.AccessAvailable,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return liveSessionFacts{}, ErrLiveSessionNotFound
	}
	if err != nil {
		return liveSessionFacts{}, fmt.Errorf("load live session: %w", err)
	}

	facts.overview.ScheduledAt = scheduledAt
	facts.overview.JoinPath = ""
	now := time.Now().UTC()
	if !facts.overview.AccessAvailable {
		facts.overview.Status = "locked"
		return facts, nil
	}
	if facts.moderator {
		facts.overview.Joinable = strings.TrimSpace(facts.joinURL) != ""
		if facts.overview.Joinable {
			facts.overview.Status = "joinable"
			facts.overview.JoinPath = liveSessionJoinPath(facts.overview.CoursePublicID, facts.overview.SessionPublicID)
		} else {
			facts.overview.Status = "unavailable"
		}
		return facts, nil
	}
	if scheduledAt == nil {
		facts.overview.Status = "unscheduled"
		return facts, nil
	}
	opensAt := scheduledAt.Add(-time.Duration(joinBeforeMinutes) * time.Minute)
	closesAt := scheduledAt.Add(time.Duration(facts.overview.DurationMinutes+facts.extraJoinMinutes) * time.Minute)
	facts.overview.JoinOpensAt = &opensAt
	facts.overview.JoinClosesAt = &closesAt
	switch {
	case now.Before(opensAt):
		facts.overview.Status = "scheduled"
	case now.After(closesAt):
		facts.overview.Status = "ended"
	case strings.TrimSpace(facts.joinURL) == "":
		facts.overview.Status = "unavailable"
	default:
		facts.overview.Status = "joinable"
		facts.overview.Joinable = true
		facts.overview.JoinPath = liveSessionJoinPath(facts.overview.CoursePublicID, facts.overview.SessionPublicID)
	}
	return facts, nil
}

func liveSessionJoinPath(courseID, sessionID string) string {
	return "/api/v3/learning/course/" + courseID + "/sessions/" + sessionID + "/join"
}
