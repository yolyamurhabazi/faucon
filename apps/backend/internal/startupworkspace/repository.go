package startupworkspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	platformdatabase "lms.local/platform/internal/platform/database"
)

type PostgresRepository struct {
	pool         *pgxpool.Pool
	publicWebURL string
}

func NewPostgresRepository(pool *pgxpool.Pool, publicWebURL string) *PostgresRepository {
	return &PostgresRepository{pool: pool, publicWebURL: strings.TrimRight(publicWebURL, "/")}
}

func (repository *PostgresRepository) Load(ctx context.Context, accountID string) (Workspace, error) {
	rows, err := repository.pool.Query(ctx, startupWorkspaceSelect+`
WHERE startup.deleted_at IS NULL AND (
  startup.owner_id=$1::uuid OR EXISTS(SELECT 1 FROM professional.startup_members mine WHERE mine.startup_id=startup.id AND mine.account_id=$1::uuid AND mine.status IN ('active','invited'))
)
ORDER BY (startup.owner_id=$1::uuid) DESC,startup.updated_at DESC,startup.id DESC`, accountID)
	if err != nil {
		return Workspace{}, fmt.Errorf("load startup workspace: %w", err)
	}
	defer rows.Close()
	workspace := Workspace{Startups: []Startup{}, Invitations: []Startup{}, Programs: []IncubationProgram{}, MentorshipSessions: []MentorshipSession{}}
	for rows.Next() {
		startup, err := repository.scanStartup(rows)
		if err != nil {
			return Workspace{}, err
		}
		if startup.MembershipStatus == "invited" {
			workspace.Invitations = append(workspace.Invitations, startup)
		} else {
			workspace.Startups = append(workspace.Startups, startup)
		}
	}
	if err := rows.Err(); err != nil {
		return Workspace{}, err
	}
	rows.Close()
	if err := repository.loadPrograms(ctx, accountID, &workspace); err != nil {
		return Workspace{}, err
	}
	if err := repository.loadMentorshipSessions(ctx, accountID, &workspace); err != nil {
		return Workspace{}, err
	}
	return workspace, nil
}

func (repository *PostgresRepository) loadPrograms(ctx context.Context, accountID string, workspace *Workspace) error {
	rows, err := repository.pool.Query(ctx, `
SELECT program.id::text,program.slug,program.title,COALESCE(program.description,''),program.organization_id::text,organization.display_name,
       COALESCE(to_char(program.applications_open_at,'YYYY-MM-DD'),''),COALESCE(to_char(program.applications_close_at,'YYYY-MM-DD'),''),
       COALESCE(to_char(program.starts_at,'YYYY-MM-DD'),''),COALESCE(to_char(program.ends_at,'YYYY-MM-DD'),''),COALESCE(program.capacity,0),program.status,
       (SELECT count(*)::int FROM professional.incubation_applications application WHERE application.program_id=program.id),
       COALESCE((SELECT jsonb_agg(jsonb_build_object('public_id',application.id::text,'startup_id',startup.id::text,'startup_name',startup.name,'status',application.status) ORDER BY startup.name,startup.id)
                 FROM professional.incubation_applications application JOIN professional.startups startup ON startup.id=application.startup_id AND startup.deleted_at IS NULL
                 WHERE application.program_id=program.id AND (startup.owner_id=$1::uuid OR EXISTS(SELECT 1 FROM professional.startup_members member WHERE member.startup_id=startup.id AND member.account_id=$1::uuid AND member.status='active' AND member.role IN ('owner','admin')))),'[]'::jsonb),
       COALESCE((SELECT jsonb_agg(jsonb_build_object('public_id',application.id::text,'startup_id',startup.id::text,'startup_name',startup.name,'motivation',COALESCE(application.motivation,''),'status',application.status) ORDER BY application.created_at,application.id)
                 FROM professional.incubation_applications application JOIN professional.startups startup ON startup.id=application.startup_id AND startup.deleted_at IS NULL
                 WHERE application.program_id=program.id AND program.organization_id=$1::uuid),'[]'::jsonb),
       (program.organization_id=$1::uuid)
FROM professional.incubation_programs program JOIN identity.accounts organization ON organization.id=program.organization_id AND organization.status='active' AND organization.deleted_at IS NULL
WHERE program.status IN ('open','active') ORDER BY program.created_at DESC,program.id DESC`, accountID)
	if err != nil {
		return fmt.Errorf("load incubation programs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var program IncubationProgram
		var myApplications, managedApplications []byte
		if err := rows.Scan(&program.PublicID, &program.Slug, &program.Title, &program.Description, &program.OrganizationID, &program.OrganizationName,
			&program.ApplicationsOpenAt, &program.ApplicationsCloseAt, &program.StartsAt, &program.EndsAt, &program.Capacity, &program.Status, &program.ApplicationsCount, &myApplications, &managedApplications, &program.CanManage); err != nil {
			return err
		}
		if err := json.Unmarshal(myApplications, &program.MyApplications); err != nil {
			return fmt.Errorf("decode incubation applications: %w", err)
		}
		if err := json.Unmarshal(managedApplications, &program.Applications); err != nil {
			return fmt.Errorf("decode managed incubation applications: %w", err)
		}
		workspace.Programs = append(workspace.Programs, program)
	}
	return rows.Err()
}

func (repository *PostgresRepository) loadMentorshipSessions(ctx context.Context, accountID string, workspace *Workspace) error {
	rows, err := repository.pool.Query(ctx, `
SELECT session.id::text,COALESCE(session.program_id::text,''),COALESCE(program.title,''),startup.id::text,startup.name,
       mentor.id::text,mentor.display_name,creator.id::text,creator.display_name,session.scheduled_at,session.duration_minutes,
       COALESCE(session.meeting_link,''),COALESCE(session.agenda,''),COALESCE(session.notes,''),session.status,
       (session.mentor_id=$1::uuid OR session.created_by=$1::uuid OR program.organization_id=$1::uuid OR startup.owner_id=$1::uuid OR EXISTS(
          SELECT 1 FROM professional.startup_members manager WHERE manager.startup_id=startup.id AND manager.account_id=$1::uuid AND manager.status='active' AND manager.role IN ('owner','admin')
       ))
FROM professional.mentorship_sessions session
JOIN professional.startups startup ON startup.id=session.startup_id AND startup.deleted_at IS NULL
JOIN identity.accounts mentor ON mentor.id=session.mentor_id AND mentor.status='active' AND mentor.deleted_at IS NULL
JOIN identity.accounts creator ON creator.id=session.created_by AND creator.deleted_at IS NULL
LEFT JOIN professional.incubation_programs program ON program.id=session.program_id
WHERE session.mentor_id=$1::uuid OR session.created_by=$1::uuid OR program.organization_id=$1::uuid OR startup.owner_id=$1::uuid OR EXISTS(
  SELECT 1 FROM professional.startup_members participant WHERE participant.startup_id=startup.id AND participant.account_id=$1::uuid AND participant.status='active'
)
ORDER BY session.scheduled_at,session.id`, accountID)
	if err != nil {
		return fmt.Errorf("load mentorship sessions: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var session MentorshipSession
		var scheduledAt time.Time
		if err := rows.Scan(&session.PublicID, &session.ProgramID, &session.ProgramTitle, &session.StartupID, &session.StartupName,
			&session.MentorID, &session.MentorName, &session.CreatedByID, &session.CreatedByName, &scheduledAt, &session.DurationMinutes,
			&session.MeetingLink, &session.Agenda, &session.Notes, &session.Status, &session.CanManage); err != nil {
			return fmt.Errorf("scan mentorship session: %w", err)
		}
		session.ScheduledAt = scheduledAt.UTC().Format(time.RFC3339Nano)
		workspace.MentorshipSessions = append(workspace.MentorshipSessions, session)
	}
	return rows.Err()
}

const startupWorkspaceSelect = `
SELECT startup.id::text,startup.slug,startup.name,COALESCE(startup.tagline,''),COALESCE(startup.pitch,''),COALESCE(startup.sector,''),startup.stage,
       COALESCE(startup.country,''),COALESCE(startup.website,''),COALESCE(startup.logo_path,''),COALESCE(startup.cover_path,''),startup.status,
       CASE WHEN startup.owner_id=$1::uuid THEN 'owner' ELSE COALESCE((SELECT mine.role FROM professional.startup_members mine WHERE mine.startup_id=startup.id AND mine.account_id=$1::uuid ORDER BY mine.updated_at DESC LIMIT 1),'member') END,
       CASE WHEN startup.owner_id=$1::uuid THEN 'active' ELSE COALESCE((SELECT mine.status FROM professional.startup_members mine WHERE mine.startup_id=startup.id AND mine.account_id=$1::uuid ORDER BY mine.updated_at DESC LIMIT 1),'active') END,
       COALESCE((SELECT jsonb_agg(jsonb_build_object('public_id',account.id::text,'name',account.display_name,'avatar',COALESCE(profile.avatar_path,''),'role',member.role,'title',COALESCE(member.title,''),'status',member.status) ORDER BY (member.role='owner') DESC,account.display_name,account.id)
                 FROM professional.startup_members member JOIN identity.accounts account ON account.id=member.account_id AND account.deleted_at IS NULL
                 LEFT JOIN identity.account_profiles profile ON profile.account_id=account.id WHERE member.startup_id=startup.id),'[]'::jsonb),
       COALESCE((SELECT jsonb_agg(jsonb_build_object('public_id',milestone.id::text,'title',milestone.title,'description',COALESCE(milestone.description,''),'target_date',COALESCE(to_char(milestone.target_date,'YYYY-MM-DD'),''),'completed_at',COALESCE(to_char(milestone.completed_at,'YYYY-MM-DD'),''),'status',milestone.status) ORDER BY milestone.target_date NULLS LAST,milestone.created_at,milestone.id)
                 FROM professional.startup_milestones milestone WHERE milestone.startup_id=startup.id),'[]'::jsonb),
       (SELECT count(*)::int FROM professional.projects project WHERE project.startup_id=startup.id AND project.deleted_at IS NULL),
       (SELECT count(*)::int FROM professional.jobs job WHERE job.startup_id=startup.id AND job.status='published' AND NOT job.is_private AND job.deleted_at IS NULL),
       startup.created_at,startup.updated_at
FROM professional.startups startup`

type rowScanner interface{ Scan(...any) error }

func (repository *PostgresRepository) scanStartup(row rowScanner) (Startup, error) {
	var startup Startup
	var membersJSON, milestonesJSON []byte
	var createdAt, updatedAt time.Time
	if err := row.Scan(&startup.PublicID, &startup.Slug, &startup.Name, &startup.Tagline, &startup.Pitch, &startup.Sector, &startup.Stage,
		&startup.Country, &startup.Website, &startup.Logo, &startup.Cover, &startup.Status, &startup.Role, &startup.MembershipStatus,
		&membersJSON, &milestonesJSON, &startup.ProjectsCount, &startup.OpenJobsCount, &createdAt, &updatedAt); err != nil {
		return Startup{}, fmt.Errorf("scan startup workspace: %w", err)
	}
	if err := json.Unmarshal(membersJSON, &startup.Members); err != nil {
		return Startup{}, fmt.Errorf("decode startup members: %w", err)
	}
	if err := json.Unmarshal(milestonesJSON, &startup.Milestones); err != nil {
		return Startup{}, fmt.Errorf("decode startup milestones: %w", err)
	}
	startup.CanManageMembers = startup.MembershipStatus == "active" && (startup.Role == "owner" || startup.Role == "admin")
	startup.CanManageContent = startup.MembershipStatus == "active" && (startup.Role == "owner" || startup.Role == "admin" || startup.Role == "editor")
	startup.PublicURL = repository.publicWebURL + "/startups/" + url.PathEscape(startup.Slug)
	startup.CreatedAt, startup.UpdatedAt = createdAt.UTC().Format(time.RFC3339Nano), updatedAt.UTC().Format(time.RFC3339Nano)
	return startup, nil
}

func (repository *PostgresRepository) Create(ctx context.Context, command CreateCommand) (MutationResult, error) {
	return repository.mutate(ctx, "professional.startup.create", command.ActorID, command.IdempotencyKey, command, func(tx pgx.Tx) (MutationResult, error) {
		startupID := uuid.NewString()
		slug := startupSlug(command.Name, startupID)
		if _, err := tx.Exec(ctx, `INSERT INTO professional.startups(id,owner_id,slug,name,tagline,pitch,sector,stage,country,website,logo_path,cover_path,status)
VALUES($1::uuid,$2::uuid,$3,$4,NULLIF($5,''),NULLIF($6,''),NULLIF($7,''),$8,NULLIF($9,''),NULLIF($10,''),NULLIF($11,''),NULLIF($12,''),'published')`, startupID, command.ActorID, slug, command.Name, command.Tagline, command.Pitch, command.Sector, command.Stage, command.Country, command.Website, command.Logo, command.Cover); err != nil {
			return MutationResult{}, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO professional.startup_members(startup_id,account_id,role,status) VALUES($1::uuid,$2::uuid,'owner','active')`, startupID, command.ActorID); err != nil {
			return MutationResult{}, err
		}
		if err := recordMutation(ctx, tx, command.ActorID, startupID, "professional.startup.created", "ProfessionalStartupCreated", map[string]any{"stage": command.Stage, "status": "published"}); err != nil {
			return MutationResult{}, err
		}
		return MutationResult{Kind: "startup", PublicID: startupID, Status: "published"}, nil
	})
}

func (repository *PostgresRepository) Invite(ctx context.Context, command InviteCommand) (MutationResult, error) {
	return repository.mutate(ctx, "professional.startup.invite", command.ActorID, command.IdempotencyKey, command, func(tx pgx.Tx) (MutationResult, error) {
		if err := requireStartupRole(ctx, tx, command.StartupID, command.ActorID, "owner", "admin"); err != nil {
			return MutationResult{}, err
		}
		var targetID, ownerID string
		if err := tx.QueryRow(ctx, `SELECT account.id::text,startup.owner_id::text FROM identity.accounts account CROSS JOIN professional.startups startup WHERE lower(account.email::text)=lower($1) AND account.status='active' AND account.deleted_at IS NULL AND startup.id=$2::uuid AND startup.deleted_at IS NULL`, command.Email, command.StartupID).Scan(&targetID, &ownerID); errors.Is(err, pgx.ErrNoRows) {
			return MutationResult{}, ErrMemberNotFound
		} else if err != nil {
			return MutationResult{}, err
		}
		if targetID == ownerID {
			return MutationResult{}, ErrMemberAlreadyActive
		}
		result, err := tx.Exec(ctx, `INSERT INTO professional.startup_members(startup_id,account_id,role,title,status) VALUES($1::uuid,$2::uuid,$3,NULLIF($4,''),'invited')
ON CONFLICT(startup_id,account_id) DO UPDATE SET role=EXCLUDED.role,title=EXCLUDED.title,status='invited',updated_at=CURRENT_TIMESTAMP WHERE professional.startup_members.status<>'active'`, command.StartupID, targetID, command.Role, command.Title)
		if err != nil {
			return MutationResult{}, err
		}
		if result.RowsAffected() == 0 {
			return MutationResult{}, ErrMemberAlreadyActive
		}
		if err := recordMutation(ctx, tx, command.ActorID, command.StartupID, "professional.startup.member_invited", "ProfessionalStartupMemberInvited", map[string]any{"member_public_id": targetID, "role": command.Role}); err != nil {
			return MutationResult{}, err
		}
		return MutationResult{Kind: "invitation", PublicID: command.StartupID, Status: "invited"}, nil
	})
}

func (repository *PostgresRepository) Respond(ctx context.Context, command InvitationResponseCommand) (MutationResult, error) {
	return repository.mutate(ctx, "professional.startup.invitation.respond", command.ActorID, command.IdempotencyKey, command, func(tx pgx.Tx) (MutationResult, error) {
		status := "declined"
		if command.Action == "accept" {
			status = "active"
		}
		result, err := tx.Exec(ctx, `UPDATE professional.startup_members SET status=$3,updated_at=CURRENT_TIMESTAMP WHERE startup_id=$1::uuid AND account_id=$2::uuid AND status='invited'`, command.StartupID, command.ActorID, status)
		if err != nil {
			return MutationResult{}, err
		}
		if result.RowsAffected() == 0 {
			return MutationResult{}, ErrNotFound
		}
		if err := recordMutation(ctx, tx, command.ActorID, command.StartupID, "professional.startup.invitation_"+status, "ProfessionalStartupInvitationResponded", map[string]any{"status": status}); err != nil {
			return MutationResult{}, err
		}
		return MutationResult{Kind: "invitation", PublicID: command.StartupID, Status: status}, nil
	})
}

func (repository *PostgresRepository) CreateMilestone(ctx context.Context, command MilestoneCommand) (MutationResult, error) {
	return repository.mutate(ctx, "professional.startup.milestone.create", command.ActorID, command.IdempotencyKey, command, func(tx pgx.Tx) (MutationResult, error) {
		if err := requireStartupRole(ctx, tx, command.StartupID, command.ActorID, "owner", "admin", "editor"); err != nil {
			return MutationResult{}, err
		}
		milestoneID := uuid.NewString()
		_, err := tx.Exec(ctx, `INSERT INTO professional.startup_milestones(id,startup_id,title,description,target_date,completed_at,status)
VALUES($1::uuid,$2::uuid,$3,NULLIF($4,''),NULLIF($5,'')::date,CASE WHEN $6='completed' THEN CURRENT_DATE ELSE NULL END,$6)`, milestoneID, command.StartupID, command.Title, command.Description, command.TargetDate, command.Status)
		if err != nil {
			return MutationResult{}, err
		}
		if err := recordMutation(ctx, tx, command.ActorID, command.StartupID, "professional.startup.milestone_created", "ProfessionalStartupMilestoneCreated", map[string]any{"milestone_public_id": milestoneID, "status": command.Status}); err != nil {
			return MutationResult{}, err
		}
		return MutationResult{Kind: "milestone", PublicID: milestoneID, Status: command.Status}, nil
	})
}

func (repository *PostgresRepository) CreateProgram(ctx context.Context, command ProgramCreateCommand) (MutationResult, error) {
	return repository.mutate(ctx, "professional.incubation.program.create", command.ActorID, command.IdempotencyKey, command, func(tx pgx.Tx) (MutationResult, error) {
		programID := uuid.NewString()
		slug := startupSlug(command.Title, programID)
		_, err := tx.Exec(ctx, `INSERT INTO professional.incubation_programs(id,organization_id,slug,title,description,applications_open_at,applications_close_at,starts_at,ends_at,capacity,status)
VALUES($1::uuid,$2::uuid,$3,$4,NULLIF($5,''),NULLIF($6,'')::date,NULLIF($7,'')::date,NULLIF($8,'')::date,NULLIF($9,'')::date,NULLIF($10,0),'open')`,
			programID, command.ActorID, slug, command.Title, command.Description, command.ApplicationsOpenAt, command.ApplicationsCloseAt, command.StartsAt, command.EndsAt, command.Capacity)
		if err != nil {
			return MutationResult{}, err
		}
		if err := recordIncubationMutation(ctx, tx, command.ActorID, programID, "incubation.program.created", "IncubationProgramCreated", map[string]any{"status": "open", "capacity": command.Capacity}); err != nil {
			return MutationResult{}, err
		}
		return MutationResult{Kind: "program", PublicID: programID, Status: "open"}, nil
	})
}

func (repository *PostgresRepository) ApplyToProgram(ctx context.Context, command ProgramApplyCommand) (MutationResult, error) {
	return repository.mutate(ctx, "professional.incubation.application.submit", command.ActorID, command.IdempotencyKey, command, func(tx pgx.Tx) (MutationResult, error) {
		var allowed bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM professional.incubation_programs program JOIN professional.startups startup ON startup.id=$2::uuid AND startup.deleted_at IS NULL WHERE program.id=$1::uuid AND program.status='open' AND (program.applications_open_at IS NULL OR program.applications_open_at<=CURRENT_DATE) AND (program.applications_close_at IS NULL OR program.applications_close_at>=CURRENT_DATE) AND (program.capacity IS NULL OR EXISTS(SELECT 1 FROM professional.incubation_applications own_application WHERE own_application.program_id=program.id AND own_application.startup_id=startup.id) OR (SELECT count(*) FROM professional.incubation_applications candidate WHERE candidate.program_id=program.id AND candidate.status NOT IN ('rejected','withdrawn'))<program.capacity) AND (startup.owner_id=$3::uuid OR EXISTS(SELECT 1 FROM professional.startup_members member WHERE member.startup_id=startup.id AND member.account_id=$3::uuid AND member.status='active' AND member.role IN ('owner','admin'))))`, command.ProgramID, command.StartupID, command.ActorID).Scan(&allowed); err != nil {
			return MutationResult{}, err
		}
		if !allowed {
			return MutationResult{}, ErrForbidden
		}
		applicationID := uuid.NewString()
		err := tx.QueryRow(ctx, `INSERT INTO professional.incubation_applications(id,program_id,startup_id,motivation,status) VALUES($1::uuid,$2::uuid,$3::uuid,$4,'submitted')
ON CONFLICT(program_id,startup_id) DO UPDATE SET motivation=EXCLUDED.motivation,updated_at=CURRENT_TIMESTAMP
WHERE professional.incubation_applications.status IN ('submitted','shortlisted') RETURNING id::text`, applicationID, command.ProgramID, command.StartupID, command.Motivation).Scan(&applicationID)
		if errors.Is(err, pgx.ErrNoRows) {
			return MutationResult{}, ErrForbidden
		}
		if err != nil {
			return MutationResult{}, err
		}
		if err := recordIncubationMutation(ctx, tx, command.ActorID, command.ProgramID, "incubation.application.submitted", "IncubationApplicationSubmitted", map[string]any{"application_public_id": applicationID, "startup_public_id": command.StartupID, "status": "submitted"}); err != nil {
			return MutationResult{}, err
		}
		return MutationResult{Kind: "application", PublicID: applicationID, Status: "submitted"}, nil
	})
}

func (repository *PostgresRepository) ReviewApplication(ctx context.Context, command ProgramDecisionCommand) (MutationResult, error) {
	return repository.mutate(ctx, "professional.incubation.application.review", command.ActorID, command.IdempotencyKey, command, func(tx pgx.Tx) (MutationResult, error) {
		var applicationID, startupID string
		err := tx.QueryRow(ctx, `UPDATE professional.incubation_applications application
SET status=$4,updated_at=CURRENT_TIMESTAMP
FROM professional.incubation_programs program
WHERE application.id=$1::uuid AND application.program_id=$2::uuid AND program.id=application.program_id AND program.organization_id=$3::uuid AND application.status IN ('submitted','shortlisted')
RETURNING application.id::text,application.startup_id::text`, command.ApplicationID, command.ProgramID, command.ActorID, command.Status).Scan(&applicationID, &startupID)
		if errors.Is(err, pgx.ErrNoRows) {
			return MutationResult{}, ErrForbidden
		}
		if err != nil {
			return MutationResult{}, err
		}
		if err := recordIncubationMutation(ctx, tx, command.ActorID, command.ProgramID, "incubation.application.reviewed", "IncubationApplicationReviewed", map[string]any{"application_public_id": applicationID, "startup_public_id": startupID, "status": command.Status}); err != nil {
			return MutationResult{}, err
		}
		return MutationResult{Kind: "application", PublicID: applicationID, Status: command.Status}, nil
	})
}

func (repository *PostgresRepository) CreateMentorship(ctx context.Context, command MentorshipCreateCommand) (MutationResult, error) {
	return repository.mutate(ctx, "professional.incubation.mentorship.create", command.ActorID, command.IdempotencyKey, command, func(tx pgx.Tx) (MutationResult, error) {
		var authorized bool
		if command.ProgramID == "" {
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM professional.startups startup WHERE startup.id=$1::uuid AND startup.deleted_at IS NULL AND (startup.owner_id=$2::uuid OR EXISTS(SELECT 1 FROM professional.startup_members member WHERE member.startup_id=startup.id AND member.account_id=$2::uuid AND member.status='active' AND member.role IN ('owner','admin'))))`, command.StartupID, command.ActorID).Scan(&authorized); err != nil {
				return MutationResult{}, err
			}
		} else if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM professional.incubation_programs program JOIN professional.incubation_applications application ON application.program_id=program.id AND application.startup_id=$2::uuid AND application.status='accepted' WHERE program.id=$1::uuid AND (program.organization_id=$3::uuid OR EXISTS(SELECT 1 FROM professional.startups startup WHERE startup.id=application.startup_id AND (startup.owner_id=$3::uuid OR EXISTS(SELECT 1 FROM professional.startup_members member WHERE member.startup_id=startup.id AND member.account_id=$3::uuid AND member.status='active' AND member.role IN ('owner','admin'))))))`, command.ProgramID, command.StartupID, command.ActorID).Scan(&authorized); err != nil {
			return MutationResult{}, err
		}
		if !authorized {
			return MutationResult{}, ErrForbidden
		}
		var mentorID string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM identity.accounts WHERE lower(email::text)=lower($1) AND status='active' AND deleted_at IS NULL`, command.MentorEmail).Scan(&mentorID); errors.Is(err, pgx.ErrNoRows) {
			return MutationResult{}, ErrMentorNotFound
		} else if err != nil {
			return MutationResult{}, err
		}
		sessionID := uuid.NewString()
		_, err := tx.Exec(ctx, `INSERT INTO professional.mentorship_sessions(id,program_id,startup_id,mentor_id,created_by,scheduled_at,duration_minutes,meeting_link,agenda,status)
VALUES($1::uuid,NULLIF($2,'')::uuid,$3::uuid,$4::uuid,$5::uuid,$6::timestamptz,$7,NULLIF($8,''),NULLIF($9,''),'scheduled')`, sessionID, command.ProgramID, command.StartupID, mentorID, command.ActorID, command.ScheduledAt, command.DurationMinutes, command.MeetingLink, command.Agenda)
		if err != nil {
			return MutationResult{}, err
		}
		if err := recordMentorshipMutation(ctx, tx, command.ActorID, sessionID, "incubation.mentorship.scheduled", "MentorshipSessionScheduled", map[string]any{"startup_public_id": command.StartupID, "program_public_id": command.ProgramID, "mentor_public_id": mentorID, "status": "scheduled"}); err != nil {
			return MutationResult{}, err
		}
		return MutationResult{Kind: "mentorship", PublicID: sessionID, Status: "scheduled"}, nil
	})
}

func (repository *PostgresRepository) UpdateMentorshipStatus(ctx context.Context, command MentorshipStatusCommand) (MutationResult, error) {
	return repository.mutate(ctx, "professional.incubation.mentorship.status", command.ActorID, command.IdempotencyKey, command, func(tx pgx.Tx) (MutationResult, error) {
		var sessionID, startupID string
		err := tx.QueryRow(ctx, `UPDATE professional.mentorship_sessions session
SET status=$3,notes=NULLIF($4,''),updated_at=CURRENT_TIMESTAMP
WHERE session.id=$1::uuid AND session.status='scheduled' AND (
  session.mentor_id=$2::uuid OR session.created_by=$2::uuid OR EXISTS(
    SELECT 1 FROM professional.startups startup
    LEFT JOIN professional.incubation_programs program ON program.id=session.program_id
    WHERE startup.id=session.startup_id AND (startup.owner_id=$2::uuid OR program.organization_id=$2::uuid OR EXISTS(
      SELECT 1 FROM professional.startup_members member WHERE member.startup_id=startup.id AND member.account_id=$2::uuid AND member.status='active' AND member.role IN ('owner','admin')
    ))
  )
)
RETURNING session.id::text,session.startup_id::text`, command.SessionID, command.ActorID, command.Status, command.Notes).Scan(&sessionID, &startupID)
		if errors.Is(err, pgx.ErrNoRows) {
			return MutationResult{}, ErrForbidden
		}
		if err != nil {
			return MutationResult{}, err
		}
		if err := recordMentorshipMutation(ctx, tx, command.ActorID, sessionID, "incubation.mentorship.status_changed", "MentorshipSessionStatusChanged", map[string]any{"startup_public_id": startupID, "status": command.Status}); err != nil {
			return MutationResult{}, err
		}
		return MutationResult{Kind: "mentorship", PublicID: sessionID, Status: command.Status}, nil
	})
}

func requireStartupRole(ctx context.Context, tx pgx.Tx, startupID, actorID string, roles ...string) error {
	var allowed bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM professional.startups startup WHERE startup.id=$1::uuid AND startup.deleted_at IS NULL AND (startup.owner_id=$2::uuid OR EXISTS(SELECT 1 FROM professional.startup_members member WHERE member.startup_id=startup.id AND member.account_id=$2::uuid AND member.status='active' AND member.role=ANY($3::text[]))))`, startupID, actorID, roles).Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrForbidden
	}
	return nil
}

func (repository *PostgresRepository) mutate(ctx context.Context, scope, actorID, key string, command any, operation func(pgx.Tx) (MutationResult, error)) (MutationResult, error) {
	return platformdatabase.RetrySerializable(ctx, func() (MutationResult, error) {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return MutationResult{}, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		payload, err := json.Marshal(command)
		if err != nil {
			return MutationResult{}, err
		}
		digest := sha256.Sum256(payload)
		hash := hex.EncodeToString(digest[:])
		reserved, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at) VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, scope, key, hash, actorID)
		if err != nil {
			return MutationResult{}, err
		}
		if reserved.RowsAffected() == 0 {
			var storedHash, owner string
			var response []byte
			var completed *time.Time
			if err := tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),response_body,completed_at FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, key).Scan(&storedHash, &owner, &response, &completed); err != nil {
				return MutationResult{}, err
			}
			if storedHash != hash || owner != actorID || completed == nil || len(response) == 0 {
				return MutationResult{}, ErrIdempotencyConflict
			}
			var replay MutationResult
			if json.Unmarshal(response, &replay) != nil {
				return MutationResult{}, ErrIdempotencyConflict
			}
			replay.Reused = true
			if err := tx.Commit(ctx); err != nil {
				return MutationResult{}, err
			}
			return replay, nil
		}
		mutation, err := operation(tx)
		if err != nil {
			return MutationResult{}, err
		}
		stored, _ := json.Marshal(mutation)
		if _, err := tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=200,response_body=$3::jsonb,completed_at=CURRENT_TIMESTAMP WHERE scope=$1 AND idempotency_key=$2`, scope, key, stored); err != nil {
			return MutationResult{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return MutationResult{}, err
		}
		return mutation, nil
	})
}

func recordMutation(ctx context.Context, tx pgx.Tx, actorID, startupID, action, eventType string, changes map[string]any) error {
	encoded, _ := json.Marshal(changes)
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes) VALUES($1::uuid,$2,'professional_startup',$3,$4::jsonb)`, actorID, action, startupID, encoded); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('professional_startup',$1,$2,jsonb_build_object('startup_public_id',$1::text,'actor_public_id',$3::text),'{"contains_private_data":false}'::jsonb)`, startupID, eventType, actorID)
	return err
}

func recordIncubationMutation(ctx context.Context, tx pgx.Tx, actorID, programID, action, eventType string, changes map[string]any) error {
	encoded, _ := json.Marshal(changes)
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes) VALUES($1::uuid,$2,'incubation_program',$3,$4::jsonb)`, actorID, action, programID, encoded); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('incubation_program',$1,$2,jsonb_build_object('program_public_id',$1::text,'actor_public_id',$3::text),'{"contains_private_data":false}'::jsonb)`, programID, eventType, actorID)
	return err
}

func recordMentorshipMutation(ctx context.Context, tx pgx.Tx, actorID, sessionID, action, eventType string, changes map[string]any) error {
	encoded, _ := json.Marshal(changes)
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes) VALUES($1::uuid,$2,'mentorship_session',$3,$4::jsonb)`, actorID, action, sessionID, encoded); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('mentorship_session',$1,$2,jsonb_build_object('session_public_id',$1::text,'actor_public_id',$3::text),'{"contains_private_data":false}'::jsonb)`, sessionID, eventType, actorID)
	return err
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func startupSlug(name, publicID string) string {
	base := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if base == "" {
		base = "startup"
	}
	if len(base) > 145 {
		base = strings.Trim(base[:145], "-")
	}
	return base + "-" + publicID[:8]
}
