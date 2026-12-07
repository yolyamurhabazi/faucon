package career

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func (repository *PostgresRepository) GetApplicationContext(ctx context.Context, accountID, identifier, locale string) (ApplicationContext, error) {
	job, err := repository.FindJob(ctx, identifier, locale)
	if err != nil {
		return ApplicationContext{}, err
	}
	result := ApplicationContext{Job: applicationJob(job), CanApply: true}
	if job.Creator.PublicID == accountID {
		result.CanApply, result.Reason = false, "own_job"
	}
	if job.Expired {
		result.CanApply, result.Reason = false, "closed"
	}
	application, err := repository.findApplication(ctx, `application.job_id=$1::uuid AND application.applicant_id=$2::uuid`, []any{job.internalID, accountID}, locale, false)
	if errors.Is(err, ErrApplicationNotFound) {
		return result, nil
	}
	if err != nil {
		return ApplicationContext{}, err
	}
	result.Application = &application
	if application.Status != "withdrawn" && application.Status != "rejected" {
		result.CanApply, result.Reason = false, "already_applied"
	}
	return result, nil
}

func (repository *PostgresRepository) SubmitApplication(ctx context.Context, command SubmitApplicationCommand, locale string) (ApplicationMutationResult, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return ApplicationMutationResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "job-application:"+command.JobIdentifier+":"+command.ApplicantID); err != nil {
		return ApplicationMutationResult{}, err
	}
	var jobID, creatorID string
	var hiringEnd *time.Time
	err = tx.QueryRow(ctx, `SELECT job.id::text,job.creator_id::text,job.hiring_end_at
FROM professional.jobs job JOIN identity.accounts creator ON creator.id=job.creator_id
WHERE (job.id::text=$1 OR job.slug=$1) AND job.status='published' AND NOT job.is_private AND job.deleted_at IS NULL
AND creator.status='active' AND creator.deleted_at IS NULL FOR UPDATE OF job`, command.JobIdentifier).Scan(&jobID, &creatorID, &hiringEnd)
	if errors.Is(err, pgx.ErrNoRows) {
		return ApplicationMutationResult{}, ErrNotFound
	}
	if err != nil {
		return ApplicationMutationResult{}, fmt.Errorf("lock job for application: %w", err)
	}
	if creatorID == command.ApplicantID {
		return ApplicationMutationResult{}, ErrOwnJob
	}
	if hiringEnd != nil && !hiringEnd.After(time.Now()) {
		return ApplicationMutationResult{}, ErrJobClosed
	}
	var applicationID, status, submissionKey string
	err = tx.QueryRow(ctx, `SELECT id::text,status,COALESCE(submission_key::text,'') FROM professional.job_applications
WHERE job_id=$1::uuid AND applicant_id=$2::uuid AND deleted_at IS NULL FOR UPDATE`, jobID, command.ApplicantID).Scan(&applicationID, &status, &submissionKey)
	reused := false
	switch {
	case err == nil && submissionKey == command.SubmissionKey:
		reused = true
	case err == nil && status != "withdrawn" && status != "rejected":
		return ApplicationMutationResult{}, ErrAlreadyApplied
	case err == nil:
		previous := status
		if _, err := tx.Exec(ctx, `UPDATE professional.job_applications SET cover_letter=$2,resume_legacy_id=$3,status='received',private_notes=NULL,submission_key=$4::uuid,submitted_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP,version=version+1 WHERE id=$1::uuid`, applicationID, nullText(command.CoverLetter), command.ResumeLegacyID, command.SubmissionKey); err != nil {
			return ApplicationMutationResult{}, fmt.Errorf("resubmit job application: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO professional.job_application_events(application_id,actor_id,from_status,to_status,note) VALUES($1::uuid,$2::uuid,$3,'received','Application resubmitted')`, applicationID, command.ApplicantID, previous); err != nil {
			return ApplicationMutationResult{}, fmt.Errorf("record application resubmission: %w", err)
		}
	case errors.Is(err, pgx.ErrNoRows):
		err = tx.QueryRow(ctx, `INSERT INTO professional.job_applications(job_id,applicant_id,cover_letter,resume_legacy_id,status,submission_key) VALUES($1::uuid,$2::uuid,$3,$4,'received',$5::uuid) RETURNING id::text`, jobID, command.ApplicantID, nullText(command.CoverLetter), command.ResumeLegacyID, command.SubmissionKey).Scan(&applicationID)
		if err != nil {
			return ApplicationMutationResult{}, fmt.Errorf("create job application: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO professional.job_application_events(application_id,actor_id,to_status,note) VALUES($1::uuid,$2::uuid,'received','Application submitted')`, applicationID, command.ApplicantID); err != nil {
			return ApplicationMutationResult{}, fmt.Errorf("record application submission: %w", err)
		}
	default:
		return ApplicationMutationResult{}, fmt.Errorf("load existing job application: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return ApplicationMutationResult{}, err
	}
	application, err := repository.findApplication(ctx, `application.id=$1::uuid AND application.applicant_id=$2::uuid`, []any{applicationID, command.ApplicantID}, locale, false)
	if err != nil {
		return ApplicationMutationResult{}, err
	}
	return ApplicationMutationResult{Application: application, Reused: reused}, nil
}

func (repository *PostgresRepository) ListApplicantApplications(ctx context.Context, accountID string, query ApplicationQuery) (ApplicationPage, error) {
	query = normalizeApplicationQuery(query)
	clauses := []string{"application.applicant_id=$1::uuid", "application.deleted_at IS NULL"}
	arguments := []any{accountID}
	appendApplicationFilters(&clauses, &arguments, query, false)
	return repository.queryApplications(ctx, strings.Join(clauses, " AND "), arguments, query, false)
}

func (repository *PostgresRepository) WithdrawApplication(ctx context.Context, accountID, applicationID string, version int, locale string) (Application, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return Application{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var status string
	var currentVersion int
	err = tx.QueryRow(ctx, `SELECT status,version FROM professional.job_applications WHERE id=$1::uuid AND applicant_id=$2::uuid AND deleted_at IS NULL FOR UPDATE`, applicationID, accountID).Scan(&status, &currentVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return Application{}, ErrApplicationNotFound
	}
	if err != nil {
		return Application{}, err
	}
	if currentVersion != version {
		return Application{}, ErrVersionConflict
	}
	if status == "accepted" || status == "rejected" || status == "withdrawn" {
		return Application{}, ErrInvalidTransition
	}
	if _, err := tx.Exec(ctx, `UPDATE professional.job_applications SET status='withdrawn',version=version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, applicationID); err != nil {
		return Application{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO professional.job_application_events(application_id,actor_id,from_status,to_status,note) VALUES($1::uuid,$2::uuid,$3,'withdrawn','Application withdrawn by candidate')`, applicationID, accountID, status); err != nil {
		return Application{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Application{}, err
	}
	return repository.findApplication(ctx, `application.id=$1::uuid AND application.applicant_id=$2::uuid`, []any{applicationID, accountID}, locale, false)
}

func (repository *PostgresRepository) ListRecruiterApplications(ctx context.Context, accountID, identifier string, query ApplicationQuery) (ApplicationPage, error) {
	query = normalizeApplicationQuery(query)
	jobID, err := repository.authorizedJob(ctx, nil, accountID, identifier, false)
	if err != nil {
		return ApplicationPage{}, err
	}
	clauses := []string{"application.job_id=$1::uuid", "application.deleted_at IS NULL"}
	arguments := []any{jobID}
	appendApplicationFilters(&clauses, &arguments, query, true)
	return repository.queryApplications(ctx, strings.Join(clauses, " AND "), arguments, query, true)
}

func (repository *PostgresRepository) UpdatePipeline(ctx context.Context, command PipelineCommand, locale string) (Application, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return Application{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	jobID, err := repository.authorizedJob(ctx, tx, command.ActorID, command.JobIdentifier, true)
	if err != nil {
		return Application{}, err
	}
	var status, privateNotes string
	var version int
	err = tx.QueryRow(ctx, `SELECT status,COALESCE(private_notes,''),version FROM professional.job_applications WHERE id=$1::uuid AND job_id=$2::uuid AND deleted_at IS NULL FOR UPDATE`, command.ApplicationID, jobID).Scan(&status, &privateNotes, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return Application{}, ErrApplicationNotFound
	}
	if err != nil {
		return Application{}, err
	}
	if version != command.Version {
		return Application{}, ErrVersionConflict
	}
	if !validPipelineTransition(status, command.Status) {
		return Application{}, ErrInvalidTransition
	}
	if command.PrivateNotes != nil {
		privateNotes = strings.TrimSpace(*command.PrivateNotes)
	}
	if _, err := tx.Exec(ctx, `UPDATE professional.job_applications SET status=$2,private_notes=$3,version=version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.ApplicationID, command.Status, nullText(privateNotes)); err != nil {
		return Application{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO professional.job_application_events(application_id,actor_id,from_status,to_status,note) VALUES($1::uuid,$2::uuid,$3,$4,$5)`, command.ApplicationID, command.ActorID, status, command.Status, nullText(command.Note)); err != nil {
		return Application{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Application{}, err
	}
	return repository.findRecruiterApplication(ctx, command.ActorID, command.JobIdentifier, command.ApplicationID, locale)
}

func (repository *PostgresRepository) ScheduleInterview(ctx context.Context, command InterviewCommand, locale string) (Application, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return Application{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	jobID, err := repository.authorizedJob(ctx, tx, command.ActorID, command.JobIdentifier, true)
	if err != nil {
		return Application{}, err
	}
	var status string
	var version int
	err = tx.QueryRow(ctx, `SELECT status,version FROM professional.job_applications WHERE id=$1::uuid AND job_id=$2::uuid AND deleted_at IS NULL FOR UPDATE`, command.ApplicationID, jobID).Scan(&status, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return Application{}, ErrApplicationNotFound
	}
	if err != nil {
		return Application{}, err
	}
	if version != command.Version {
		return Application{}, ErrVersionConflict
	}
	if status != "received" && status != "shortlisted" && status != "interview" {
		return Application{}, ErrInvalidTransition
	}
	if _, err := tx.Exec(ctx, `INSERT INTO professional.job_interviews(application_id,created_by,scheduled_at,duration_minutes,mode,location,meeting_url,candidate_note,private_note,status)
VALUES($1::uuid,$2::uuid,$3,$4,$5,$6,$7,$8,$9,'scheduled')`, command.ApplicationID, command.ActorID, command.ScheduledAt, command.Duration, command.Mode, nullText(command.Location), nullText(command.MeetingURL), nullText(command.CandidateNote), nullText(command.PrivateNote)); err != nil {
		return Application{}, fmt.Errorf("schedule job interview: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE professional.job_applications SET status='interview',version=version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.ApplicationID); err != nil {
		return Application{}, err
	}
	if status != "interview" {
		if _, err := tx.Exec(ctx, `INSERT INTO professional.job_application_events(application_id,actor_id,from_status,to_status,note) VALUES($1::uuid,$2::uuid,$3,'interview','Interview scheduled')`, command.ApplicationID, command.ActorID, status); err != nil {
			return Application{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Application{}, err
	}
	return repository.findRecruiterApplication(ctx, command.ActorID, command.JobIdentifier, command.ApplicationID, locale)
}

func (repository *PostgresRepository) findRecruiterApplication(ctx context.Context, actorID, jobIdentifier, applicationID, locale string) (Application, error) {
	jobID, err := repository.authorizedJob(ctx, nil, actorID, jobIdentifier, false)
	if err != nil {
		return Application{}, err
	}
	return repository.findApplication(ctx, `application.id=$1::uuid AND application.job_id=$2::uuid`, []any{applicationID, jobID}, locale, true)
}

func (repository *PostgresRepository) findApplication(ctx context.Context, where string, arguments []any, locale string, includePrivate bool) (Application, error) {
	query := normalizeApplicationQuery(ApplicationQuery{Locale: locale, Page: 1, PerPage: 1})
	page, err := repository.queryApplications(ctx, where+" AND application.deleted_at IS NULL", arguments, query, includePrivate)
	if err != nil {
		return Application{}, err
	}
	if len(page.Items) == 0 {
		return Application{}, ErrApplicationNotFound
	}
	return page.Items[0], nil
}

func (repository *PostgresRepository) queryApplications(ctx context.Context, where string, arguments []any, query ApplicationQuery, includePrivate bool) (ApplicationPage, error) {
	arguments = append(arguments, query.Locale, query.PerPage, (query.Page-1)*query.PerPage)
	localePlaceholder := "$" + strconv.Itoa(len(arguments)-2)
	limitPlaceholder := "$" + strconv.Itoa(len(arguments)-1)
	offsetPlaceholder := "$" + strconv.Itoa(len(arguments))
	rows, err := repository.pool.Query(ctx, applicationSelect(localePlaceholder)+` WHERE `+where+` ORDER BY application.updated_at DESC,application.id DESC LIMIT `+limitPlaceholder+` OFFSET `+offsetPlaceholder, arguments...)
	if err != nil {
		return ApplicationPage{}, fmt.Errorf("query job applications: %w", err)
	}
	defer rows.Close()
	items := make([]Application, 0, query.PerPage)
	total := 0
	for rows.Next() {
		item, count, err := scanApplication(rows, includePrivate)
		if err != nil {
			return ApplicationPage{}, err
		}
		total = count
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return ApplicationPage{}, err
	}
	if err := repository.hydrateInterviews(ctx, items, includePrivate); err != nil {
		return ApplicationPage{}, err
	}
	return ApplicationPage{Items: items, Page: pagination(query.Page, query.PerPage, total)}, nil
}

func applicationSelect(localePlaceholder string) string {
	return `SELECT application.id::text,job.id::text,job.slug,translation.title,job.hiring_end_at,
       applicant.id::text,applicant.display_name,COALESCE(account_profile.avatar_path,''),COALESCE(profile.slug,''),COALESCE(profile.professional_title,''),
       COALESCE(application.cover_letter,''),application.resume_legacy_id,application.status,COALESCE(application.private_notes,''),application.version,
       application.submitted_at,application.updated_at,count(*) OVER ()
FROM professional.job_applications application
JOIN professional.jobs job ON job.id=application.job_id
JOIN LATERAL (SELECT item.title FROM professional.job_translations item WHERE item.job_id=job.id ORDER BY (item.locale=` + localePlaceholder + `) DESC,(item.locale='en') DESC,item.locale,item.id LIMIT 1) translation ON true
JOIN identity.accounts applicant ON applicant.id=application.applicant_id
LEFT JOIN identity.account_profiles account_profile ON account_profile.account_id=applicant.id
LEFT JOIN professional.profiles profile ON profile.account_id=applicant.id AND profile.deleted_at IS NULL`
}

func scanApplication(row pgx.Row, includePrivate bool) (Application, int, error) {
	var item Application
	var applicant Person
	var hiringEnd *time.Time
	var privateNotes string
	var submittedAt, updatedAt time.Time
	var total int
	if err := row.Scan(&item.internalID, &item.Job.PublicID, &item.Job.Slug, &item.Job.Title, &hiringEnd,
		&applicant.PublicID, &applicant.DisplayName, &applicant.Avatar, &applicant.PortfolioSlug, &applicant.ProfessionalTitle,
		&item.CoverLetter, &item.ResumeLegacy, &item.Status, &privateNotes, &item.Version, &submittedAt, &updatedAt, &total); err != nil {
		return Application{}, 0, fmt.Errorf("scan job application: %w", err)
	}
	item.PublicID = item.internalID
	item.Job.Expired = hiringEnd != nil && !hiringEnd.After(time.Now())
	item.SubmittedAt, item.UpdatedAt = submittedAt.UTC().Format(time.RFC3339), updatedAt.UTC().Format(time.RFC3339)
	item.Interviews = []Interview{}
	if includePrivate {
		item.Applicant = &applicant
		item.PrivateNotes = privateNotes
	}
	return item, total, nil
}

func (repository *PostgresRepository) hydrateInterviews(ctx context.Context, applications []Application, includePrivate bool) error {
	if len(applications) == 0 {
		return nil
	}
	ids, indexes := make([]string, 0, len(applications)), make(map[string]int, len(applications))
	for index := range applications {
		ids = append(ids, applications[index].internalID)
		indexes[applications[index].internalID] = index
	}
	rows, err := repository.pool.Query(ctx, `SELECT interview.application_id::text,interview.id::text,interview.scheduled_at,COALESCE(interview.duration_minutes,60),interview.mode,COALESCE(interview.location,''),COALESCE(interview.meeting_url,''),COALESCE(interview.candidate_note,''),COALESCE(interview.private_note,''),interview.status,interview.created_at
FROM professional.job_interviews interview WHERE interview.application_id=ANY($1::uuid[]) ORDER BY interview.scheduled_at DESC,interview.id`, ids)
	if err != nil {
		return fmt.Errorf("query job interviews: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var applicationID, privateNote string
		var scheduledAt, createdAt time.Time
		var interview Interview
		if err := rows.Scan(&applicationID, &interview.PublicID, &scheduledAt, &interview.Duration, &interview.Mode, &interview.Location, &interview.MeetingURL, &interview.CandidateNote, &privateNote, &interview.Status, &createdAt); err != nil {
			return err
		}
		interview.ScheduledAt, interview.CreatedAt = scheduledAt.UTC().Format(time.RFC3339), createdAt.UTC().Format(time.RFC3339)
		if includePrivate {
			interview.PrivateNote = privateNote
		}
		if index, ok := indexes[applicationID]; ok {
			applications[index].Interviews = append(applications[index].Interviews, interview)
		}
	}
	return rows.Err()
}

type queryRower interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (repository *PostgresRepository) authorizedJob(ctx context.Context, tx pgx.Tx, accountID, identifier string, mutate bool) (string, error) {
	var querier queryRower = repository.pool
	if tx != nil {
		querier = tx
	}
	roles := "('owner','manager','collaborator','viewer')"
	if mutate {
		roles = "('owner','manager','collaborator')"
	}
	var jobID string
	err := querier.QueryRow(ctx, `SELECT job.id::text FROM professional.jobs job WHERE (job.id::text=$1 OR job.slug=$1) AND job.deleted_at IS NULL
AND (job.creator_id=$2::uuid OR EXISTS (SELECT 1 FROM professional.job_recruiters recruiter WHERE recruiter.job_id=job.id AND recruiter.account_id=$2::uuid AND recruiter.role IN `+roles+`))`, identifier, accountID).Scan(&jobID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrApplicationDenied
	}
	if err != nil {
		return "", err
	}
	return jobID, nil
}

func appendApplicationFilters(clauses *[]string, arguments *[]any, query ApplicationQuery, recruiter bool) {
	add := func(value any) string {
		*arguments = append(*arguments, value)
		return "$" + strconv.Itoa(len(*arguments))
	}
	if query.Status != "" && query.Status != "all" {
		*clauses = append(*clauses, "application.status="+add(query.Status))
	}
	if query.Search != "" {
		value := add("%" + escapeLike(query.Search) + "%")
		clause := `EXISTS (SELECT 1 FROM professional.job_translations search_translation WHERE search_translation.job_id=job.id AND search_translation.title ILIKE ` + value + ` ESCAPE '\')`
		if recruiter {
			clause = `(` + clause + ` OR applicant.display_name ILIKE ` + value + ` ESCAPE '\')`
		}
		*clauses = append(*clauses, clause)
	}
}

func normalizeApplicationQuery(query ApplicationQuery) ApplicationQuery {
	query.Status, query.Search, query.Locale = strings.TrimSpace(query.Status), strings.TrimSpace(query.Search), normalizeLocale(query.Locale)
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

func validPipelineTransition(from, to string) bool {
	if from == to {
		return false
	}
	allowed := map[string]map[string]bool{
		"received":    {"shortlisted": true, "interview": true, "offer": true, "rejected": true},
		"shortlisted": {"received": true, "interview": true, "offer": true, "rejected": true},
		"interview":   {"shortlisted": true, "offer": true, "rejected": true},
		"offer":       {"interview": true, "accepted": true, "rejected": true},
	}
	return allowed[from][to]
}

func applicationJob(job Job) ApplicationJob {
	return ApplicationJob{PublicID: job.PublicID, Slug: job.Slug, Title: job.Title, Expired: job.Expired}
}

func nullText(value string) any {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return value
}
