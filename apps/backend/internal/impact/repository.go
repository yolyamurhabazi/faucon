package impact

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	platformdatabase "lms.local/platform/internal/platform/database"
)

const (
	createGoalScope     = "professional.impact.goal.create"
	regeneratePathScope = "professional.impact.path.regenerate"
	updateStepScope     = "professional.impact.step.update"
	createOutcomeScope  = "professional.impact.outcome.create"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

type generatedStep struct {
	Kind, Title, Description, RelatedType string
	RelatedLegacy                         *int64
	Hours                                 int
	Metadata                              map[string]any
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (repository *PostgresRepository) LoadWorkspace(ctx context.Context, accountID, locale string, page, perPage int) (Workspace, error) {
	page, perPage = bound(page, 1, 100000, 1), bound(perPage, 1, 30, 10)
	rows, err := repository.pool.Query(ctx, `SELECT goal.id::text,goal.goal_type,goal.title,COALESCE(goal.target_role,''),goal.strategy,goal.status,goal.progress,
       (SELECT count(*)::int FROM professional.impact_paths path WHERE path.goal_id=goal.id),
       (SELECT count(*)::int FROM professional.professional_outcomes outcome WHERE outcome.goal_id=goal.id),goal.created_at,count(*) OVER()::int
FROM professional.impact_goals goal WHERE goal.account_id=$1::uuid
ORDER BY goal.created_at DESC,goal.id DESC LIMIT $2 OFFSET $3`, accountID, perPage, (page-1)*perPage)
	if err != nil {
		return Workspace{}, fmt.Errorf("list impact goals: %w", err)
	}
	defer rows.Close()
	goals := make([]GoalSummary, 0, perPage)
	total := 0
	for rows.Next() {
		var goal GoalSummary
		var created time.Time
		if err := rows.Scan(&goal.PublicID, &goal.GoalType, &goal.Title, &goal.TargetRole, &goal.Strategy, &goal.Status, &goal.Progress, &goal.PathCount, &goal.OutcomeCount, &created, &total); err != nil {
			return Workspace{}, err
		}
		goal.CreatedAt = created.UTC().Format(time.RFC3339Nano)
		goals = append(goals, goal)
	}
	if err := rows.Err(); err != nil {
		return Workspace{}, err
	}
	skills, err := repository.skillCatalog(ctx, locale)
	if err != nil {
		return Workspace{}, err
	}
	lastPage := int(math.Ceil(float64(total) / float64(perPage)))
	if lastPage < 1 {
		lastPage = 1
	}
	return Workspace{Goals: goals, SkillCatalog: skills, Pagination: PageMeta{CurrentPage: page, LastPage: lastPage, PerPage: perPage, Total: total}}, nil
}

func (repository *PostgresRepository) skillCatalog(ctx context.Context, locale string) ([]SkillOption, error) {
	rows, err := repository.pool.Query(ctx, `SELECT skill.id::text,skill.slug,COALESCE(translation.title,skill.slug)
FROM professional.skills skill
LEFT JOIN LATERAL (SELECT item.title FROM professional.skill_translations item WHERE item.skill_id=skill.id ORDER BY (item.locale=$1) DESC,(item.locale='en') DESC,item.locale,item.id LIMIT 1) translation ON true
WHERE skill.active ORDER BY COALESCE(translation.title,skill.slug),skill.id`, normalizedLocale(locale))
	if err != nil {
		return nil, fmt.Errorf("list impact skills: %w", err)
	}
	defer rows.Close()
	items := []SkillOption{}
	for rows.Next() {
		var item SkillOption
		if err := rows.Scan(&item.PublicID, &item.Slug, &item.Title); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) FindGoal(ctx context.Context, accountID, identifier, locale string) (Goal, error) {
	var goal Goal
	var budget pgtype.Int8
	var targetDate pgtype.Date
	var constraints []byte
	var created time.Time
	err := repository.pool.QueryRow(ctx, `SELECT goal.id::text,goal.goal_type,goal.title,COALESCE(goal.target_role,''),goal.strategy,goal.status,goal.progress,
       (SELECT count(*)::int FROM professional.impact_paths path WHERE path.goal_id=goal.id),
       (SELECT count(*)::int FROM professional.professional_outcomes outcome WHERE outcome.goal_id=goal.id),goal.created_at,
       COALESCE(goal.description,''),COALESCE(goal.target_country,''),goal.work_arrangement,goal.preferred_language,goal.weekly_hours,
       goal.budget_minor,goal.currency,goal.target_date,goal.constraints,goal.insights_enabled
FROM professional.impact_goals goal WHERE goal.account_id=$1::uuid AND goal.id=$2::uuid`, accountID, identifier).
		Scan(&goal.PublicID, &goal.GoalType, &goal.Title, &goal.TargetRole, &goal.Strategy, &goal.Status, &goal.Progress, &goal.PathCount, &goal.OutcomeCount, &created,
			&goal.Description, &goal.TargetCountry, &goal.WorkArrangement, &goal.PreferredLanguage, &goal.WeeklyHours, &budget, &goal.Currency, &targetDate, &constraints, &goal.InsightsEnabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return Goal{}, ErrNotFound
	}
	if err != nil {
		return Goal{}, fmt.Errorf("find impact goal: %w", err)
	}
	goal.CreatedAt = created.UTC().Format(time.RFC3339Nano)
	if budget.Valid {
		value := budget.Int64
		goal.BudgetMinor = &value
	}
	if targetDate.Valid {
		goal.TargetDate = targetDate.Time.Format("2006-01-02")
	}
	goal.Constraints = decodeObject(constraints)
	goal.Skills, err = repository.loadSkills(ctx, accountID, identifier, locale)
	if err != nil {
		return Goal{}, err
	}
	goal.ActivePath, err = repository.loadPath(ctx, identifier)
	if err != nil {
		return Goal{}, err
	}
	goal.Outcomes, err = repository.loadOutcomes(ctx, accountID, identifier)
	if err != nil {
		return Goal{}, err
	}
	goal.EvidenceOptions, err = repository.loadEvidenceOptions(ctx, accountID, identifier, locale)
	if err != nil {
		return Goal{}, err
	}
	goal.ProgressDetail = progressFor(goal.Skills, goal.ActivePath)
	return goal, nil
}

func (repository *PostgresRepository) loadEvidenceOptions(ctx context.Context, accountID, goalID, locale string) ([]EvidenceOption, error) {
	rows, err := repository.pool.Query(ctx, `SELECT evidence.id::text,evidence.skill_id::text,COALESCE(translation.title,skill.slug),evidence.evidence_type,evidence.verified_at IS NOT NULL
FROM professional.skill_evidences evidence JOIN professional.skills skill ON skill.id=evidence.skill_id
JOIN professional.impact_goal_skills target ON target.skill_id=evidence.skill_id AND target.goal_id=$2::uuid
LEFT JOIN LATERAL(SELECT item.title FROM professional.skill_translations item WHERE item.skill_id=skill.id ORDER BY(item.locale=$3)DESC,(item.locale='en')DESC,item.locale LIMIT 1)translation ON true
WHERE evidence.account_id=$1::uuid ORDER BY evidence.created_at DESC,evidence.id`, accountID, goalID, normalizedLocale(locale))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []EvidenceOption{}
	for rows.Next() {
		var item EvidenceOption
		if err = rows.Scan(&item.PublicID, &item.SkillID, &item.SkillTitle, &item.EvidenceType, &item.Verified); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) loadSkills(ctx context.Context, accountID, goalID, locale string) ([]GoalSkill, error) {
	rows, err := repository.pool.Query(ctx, `SELECT skill.id::text,skill.slug,COALESCE(translation.title,skill.slug),value.importance,
       COALESCE(user_skill.level,0)::int,value.target_level::int,
       (SELECT count(*)::int FROM professional.skill_evidences evidence WHERE evidence.account_id=$1::uuid AND evidence.skill_id=skill.id)
FROM professional.impact_goal_skills value JOIN professional.skills skill ON skill.id=value.skill_id
LEFT JOIN professional.user_skills user_skill ON user_skill.account_id=$1::uuid AND user_skill.skill_id=skill.id
LEFT JOIN LATERAL (SELECT item.title FROM professional.skill_translations item WHERE item.skill_id=skill.id ORDER BY (item.locale=$3) DESC,(item.locale='en') DESC,item.locale,item.id LIMIT 1) translation ON true
WHERE value.goal_id=$2::uuid ORDER BY (value.importance='required') DESC,value.created_at,skill.id`, accountID, goalID, normalizedLocale(locale))
	if err != nil {
		return nil, fmt.Errorf("load impact goal skills: %w", err)
	}
	defer rows.Close()
	items := []GoalSkill{}
	for rows.Next() {
		var item GoalSkill
		if err := rows.Scan(&item.PublicID, &item.Slug, &item.Title, &item.Importance, &item.CurrentLevel, &item.TargetLevel, &item.EvidenceCount); err != nil {
			return nil, err
		}
		item.Gap = max(0, item.TargetLevel-item.CurrentLevel)
		if item.TargetLevel > 0 {
			item.Progress = min(100, int(math.Round(float64(item.CurrentLevel*100)/float64(item.TargetLevel))))
		} else {
			item.Progress = 100
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) loadPath(ctx context.Context, goalID string) (*Path, error) {
	var path Path
	var explanation []byte
	var generated time.Time
	err := repository.pool.QueryRow(ctx, `SELECT id::text,strategy,version,status,COALESCE(summary,''),estimated_hours,estimated_cost_minor,currency,explanation,generated_at
FROM professional.impact_paths WHERE goal_id=$1::uuid ORDER BY (status='active') DESC,version DESC LIMIT 1`, goalID).
		Scan(&path.PublicID, &path.Strategy, &path.Version, &path.Status, &path.Summary, &path.EstimatedHours, &path.EstimatedCostMinor, &path.Currency, &explanation, &generated)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load impact path: %w", err)
	}
	path.Explanation = decodeObject(explanation)
	path.GeneratedAt = generated.UTC().Format(time.RFC3339Nano)
	rows, err := repository.pool.Query(ctx, `SELECT step.id::text,step.position,step.step_type,step.title,COALESCE(step.description,''),step.status,step.is_required,
step.estimated_hours,step.estimated_cost_minor,step.due_at,COALESCE(step.completion_evidence_id::text,''),step.metadata,step.completed_at
FROM professional.impact_path_steps step WHERE step.path_id=$1::uuid ORDER BY step.position,step.id`, path.PublicID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	path.Steps = []Step{}
	for rows.Next() {
		var step Step
		var due pgtype.Date
		var completed pgtype.Timestamptz
		var metadata []byte
		if err := rows.Scan(&step.PublicID, &step.Position, &step.StepType, &step.Title, &step.Description, &step.Status, &step.Required, &step.EstimatedHours, &step.EstimatedCostMinor, &due, &step.EvidencePublicID, &metadata, &completed); err != nil {
			return nil, err
		}
		if due.Valid {
			step.DueAt = due.Time.Format("2006-01-02")
		}
		if completed.Valid {
			step.CompletedAt = completed.Time.UTC().Format(time.RFC3339Nano)
		}
		step.Metadata = decodeObject(metadata)
		path.Steps = append(path.Steps, step)
	}
	return &path, rows.Err()
}

func (repository *PostgresRepository) loadOutcomes(ctx context.Context, accountID, goalID string) ([]Outcome, error) {
	rows, err := repository.pool.Query(ctx, `SELECT outcome.id::text,outcome.outcome_type,outcome.title,COALESCE(outcome.description,''),outcome.verification_status,
outcome.occurred_at,outcome.verified_at,outcome.metadata,outcome.created_at
FROM professional.professional_outcomes outcome WHERE outcome.account_id=$1::uuid AND outcome.goal_id=$2::uuid ORDER BY outcome.occurred_at DESC,outcome.created_at DESC`, accountID, goalID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Outcome{}
	for rows.Next() {
		var item Outcome
		var occurred pgtype.Date
		var verified pgtype.Timestamptz
		var metadata []byte
		var created time.Time
		if err := rows.Scan(&item.PublicID, &item.OutcomeType, &item.Title, &item.Description, &item.VerificationStatus, &occurred, &verified, &metadata, &created); err != nil {
			return nil, err
		}
		item.OccurredAt = occurred.Time.Format("2006-01-02")
		if verified.Valid {
			item.VerifiedAt = verified.Time.UTC().Format(time.RFC3339Nano)
		}
		item.Metadata = decodeObject(metadata)
		item.CreatedAt = created.UTC().Format(time.RFC3339Nano)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) CreateGoal(ctx context.Context, command CreateGoalCommand) (MutationResult, error) {
	var goalID string
	reused := false
	err := retrySerializableVoid(ctx, func() error {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		hash := commandHash(command)
		body, wasReused, err := reserve(ctx, tx, createGoalScope, command.IdempotencyKey, command.ActorID, hash)
		if err != nil {
			return err
		}
		if wasReused {
			if json.Unmarshal(body, &struct {
				GoalID *string `json:"goal_id"`
			}{GoalID: &goalID}) != nil || goalID == "" {
				return ErrIdempotencyConflict
			}
			reused = true
			return tx.Commit(ctx)
		}
		var valid int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM professional.skills WHERE active AND id=ANY($1::uuid[])`, command.SkillIDs).Scan(&valid); err != nil {
			return err
		}
		if valid != len(command.SkillIDs) {
			return ErrNotFound
		}
		goalID = uuid.NewString()
		_, err = tx.Exec(ctx, `INSERT INTO professional.impact_goals(id,account_id,goal_type,title,description,target_role,target_country,work_arrangement,preferred_language,strategy,weekly_hours,budget_minor,currency,target_date,status,constraints,insights_enabled)
VALUES($1::uuid,$2::uuid,$3,$4,NULLIF($5,''),NULLIF($6,''),NULLIF($7,''),$8,$9,$10,$11,$12,$13,NULLIF($14,'')::date,'active','{}'::jsonb,$15)`, goalID, command.ActorID, command.GoalType, command.Title, command.Description, command.TargetRole, emptyToNil(command.TargetCountry), command.WorkArrangement, command.PreferredLanguage, command.Strategy, command.WeeklyHours, command.BudgetMinor, command.Currency, command.TargetDate, command.InsightsEnabled)
		if err != nil {
			return fmt.Errorf("insert impact goal: %w", err)
		}
		if _, err = tx.Exec(ctx, `INSERT INTO professional.impact_goal_skills(goal_id,skill_id,importance,target_level,source) SELECT $1::uuid,value,'required',2,'manual' FROM unnest($2::uuid[]) value`, goalID, command.SkillIDs); err != nil {
			return fmt.Errorf("insert impact goal skills: %w", err)
		}
		if _, err = repository.generatePathTx(ctx, tx, command.ActorID, goalID, command.Locale); err != nil {
			return fmt.Errorf("generate initial impact path: %w", err)
		}
		if err = recordMutation(ctx, tx, createGoalScope, command.IdempotencyKey, goalID, "impact.goal.created", "ImpactGoalCreated", map[string]any{"goal_type": command.GoalType}); err != nil {
			return fmt.Errorf("record impact goal creation: %w", err)
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		return MutationResult{}, err
	}
	goal, err := repository.FindGoal(ctx, command.ActorID, goalID, command.Locale)
	return MutationResult{Goal: goal, Reused: reused}, err
}

func (repository *PostgresRepository) RegeneratePath(ctx context.Context, accountID, goalID, key, locale string) (MutationResult, error) {
	var reused bool
	err := retrySerializableVoid(ctx, func() error {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		hash := commandHash(map[string]string{"goal_id": goalID, "locale": locale})
		body, wasReused, err := reserve(ctx, tx, regeneratePathScope, key, accountID, hash)
		if err != nil {
			return err
		}
		if wasReused {
			var stored map[string]string
			if json.Unmarshal(body, &stored) != nil || stored["goal_id"] != goalID {
				return ErrIdempotencyConflict
			}
			reused = true
			return tx.Commit(ctx)
		}
		if _, err = repository.generatePathTx(ctx, tx, accountID, goalID, locale); err != nil {
			return err
		}
		if err = recordMutation(ctx, tx, regeneratePathScope, key, goalID, "impact.path.generated", "ImpactPathGenerated", nil); err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		return MutationResult{}, err
	}
	goal, err := repository.FindGoal(ctx, accountID, goalID, locale)
	return MutationResult{Goal: goal, Reused: reused}, err
}

func (repository *PostgresRepository) UpdateStep(ctx context.Context, command StepUpdateCommand) (MutationResult, error) {
	var goalID string
	reused := false
	err := retrySerializableVoid(ctx, func() error {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		hash := commandHash(command)
		body, wasReused, err := reserve(ctx, tx, updateStepScope, command.IdempotencyKey, command.ActorID, hash)
		if err != nil {
			return err
		}
		if wasReused {
			var stored map[string]string
			if json.Unmarshal(body, &stored) != nil || stored["goal_id"] == "" {
				return ErrIdempotencyConflict
			}
			goalID = stored["goal_id"]
			reused = true
			return tx.Commit(ctx)
		}
		err = tx.QueryRow(ctx, `SELECT goal.id::text FROM professional.impact_path_steps step JOIN professional.impact_paths path ON path.id=step.path_id JOIN professional.impact_goals goal ON goal.id=path.goal_id WHERE goal.account_id=$1::uuid AND path.id=$2::uuid AND step.id=$3::uuid FOR UPDATE OF step,path,goal`, command.ActorID, command.PathID, command.StepID).Scan(&goalID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		var evidence any = nil
		if command.EvidenceID != "" {
			var exists bool
			if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM professional.skill_evidences WHERE id=$1::uuid AND account_id=$2::uuid)`, command.EvidenceID, command.ActorID).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return ErrInvalidEvidence
			}
			evidence = command.EvidenceID
		}
		_, err = tx.Exec(ctx, `UPDATE professional.impact_path_steps SET status=$3::varchar,completion_evidence_id=$4::uuid,completed_at=CASE WHEN $3::text='completed' THEN CURRENT_TIMESTAMP ELSE NULL END,metadata=metadata||jsonb_build_object('completion_source',CASE WHEN $4::uuid IS NULL THEN 'user_declaration' ELSE 'verified_evidence' END),updated_at=CURRENT_TIMESTAMP WHERE path_id=$1::uuid AND id=$2::uuid`, command.PathID, command.StepID, command.Status, evidence)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE professional.impact_paths path SET status='completed',updated_at=CURRENT_TIMESTAMP WHERE path.id=$1::uuid AND NOT EXISTS(SELECT 1 FROM professional.impact_path_steps step WHERE step.path_id=path.id AND step.status NOT IN ('completed','skipped'))`, command.PathID); err != nil {
			return err
		}
		if _, err = repository.refreshProgressTx(ctx, tx, command.ActorID, goalID); err != nil {
			return err
		}
		if err = recordMutation(ctx, tx, updateStepScope, command.IdempotencyKey, goalID, "impact.step.updated", "ImpactPathStepUpdated", map[string]any{"step_public_id": command.StepID, "status": command.Status}); err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		return MutationResult{}, err
	}
	goal, err := repository.FindGoal(ctx, command.ActorID, goalID, command.Locale)
	return MutationResult{Goal: goal, Reused: reused}, err
}

func (repository *PostgresRepository) AddOutcome(ctx context.Context, command OutcomeCommand) (MutationResult, error) {
	var reused bool
	err := retrySerializableVoid(ctx, func() error {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		hash := commandHash(command)
		body, wasReused, err := reserve(ctx, tx, createOutcomeScope, command.IdempotencyKey, command.ActorID, hash)
		if err != nil {
			return err
		}
		if wasReused {
			var stored map[string]string
			if json.Unmarshal(body, &stored) != nil || stored["goal_id"] != command.GoalID {
				return ErrIdempotencyConflict
			}
			reused = true
			return tx.Commit(ctx)
		}
		var exists bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM professional.impact_goals WHERE id=$1::uuid AND account_id=$2::uuid)`, command.GoalID, command.ActorID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		outcomeID := uuid.NewString()
		if _, err = tx.Exec(ctx, `INSERT INTO professional.professional_outcomes(id,account_id,goal_id,outcome_type,title,description,verification_status,occurred_at,metadata) VALUES($1::uuid,$2::uuid,$3::uuid,$4,$5,NULLIF($6,''),'declared',$7::date,'{}'::jsonb)`, outcomeID, command.ActorID, command.GoalID, command.OutcomeType, command.Title, command.Description, command.OccurredAt); err != nil {
			return err
		}
		if err = recordMutation(ctx, tx, createOutcomeScope, command.IdempotencyKey, command.GoalID, "impact.outcome.declared", "ProfessionalOutcomeDeclared", map[string]any{"outcome_public_id": outcomeID, "outcome_type": command.OutcomeType}); err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		return MutationResult{}, err
	}
	goal, err := repository.FindGoal(ctx, command.ActorID, command.GoalID, command.Locale)
	return MutationResult{Goal: goal, Reused: reused}, err
}

func (repository *PostgresRepository) generatePathTx(ctx context.Context, tx pgx.Tx, accountID, goalID, locale string) (string, error) {
	var goalType, strategy, currency, arrangement, country string
	err := tx.QueryRow(ctx, `SELECT goal_type,strategy,currency,work_arrangement,COALESCE(target_country,'') FROM professional.impact_goals WHERE id=$1::uuid AND account_id=$2::uuid FOR UPDATE`, goalID, accountID).Scan(&goalType, &strategy, &currency, &arrangement, &country)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	rows, err := tx.Query(ctx, `SELECT skill.id::text,skill.slug,COALESCE(translation.title,skill.slug),value.importance,COALESCE(user_skill.level,0)::int,value.target_level::int
FROM professional.impact_goal_skills value JOIN professional.skills skill ON skill.id=value.skill_id
LEFT JOIN professional.user_skills user_skill ON user_skill.account_id=$2::uuid AND user_skill.skill_id=skill.id
LEFT JOIN LATERAL(SELECT item.title FROM professional.skill_translations item WHERE item.skill_id=skill.id ORDER BY(item.locale=$3)DESC,(item.locale='en')DESC,item.locale LIMIT 1)translation ON true
WHERE value.goal_id=$1::uuid ORDER BY(value.importance='required')DESC,value.created_at`, goalID, accountID, normalizedLocale(locale))
	if err != nil {
		return "", err
	}
	type gap struct {
		ID, Slug, Title, Importance string
		Current, Target             int
	}
	gaps := []gap{}
	for rows.Next() {
		var item gap
		if err = rows.Scan(&item.ID, &item.Slug, &item.Title, &item.Importance, &item.Current, &item.Target); err != nil {
			rows.Close()
			return "", err
		}
		gaps = append(gaps, item)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return "", err
	}
	var version int
	if err = tx.QueryRow(ctx, `SELECT COALESCE(max(version),0)+1 FROM professional.impact_paths WHERE goal_id=$1::uuid`, goalID).Scan(&version); err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, `UPDATE professional.impact_paths SET status='superseded',updated_at=CURRENT_TIMESTAMP WHERE goal_id=$1::uuid AND status='active'`, goalID); err != nil {
		return "", err
	}
	steps := []generatedStep{}
	for _, item := range gaps {
		if item.Current >= item.Target {
			continue
		}
		steps = append(steps, generatedStep{Kind: "skill", Title: localized(locale, "Développer "+item.Title, "Develop "+item.Title), Description: localized(locale, "Renforcez cette compétence jusqu’au niveau cible.", "Develop this skill to the target level."), Hours: 4, Metadata: map[string]any{"skill_public_id": item.ID}})
		steps = append(steps, generatedStep{Kind: "evidence", Title: localized(locale, "Apporter une preuve pour "+item.Title, "Provide evidence for "+item.Title), Description: localized(locale, "Utilisez une évaluation, un certificat, un projet ou une validation d’organisation.", "Use an assessment, certificate, project or organizational validation."), Hours: 2, Metadata: map[string]any{"skill_public_id": item.ID, "accepted_evidences": []string{"quiz", "assignment", "certificate", "project", "organization"}}})
	}
	if opportunity, ok, err := repository.opportunityTx(ctx, tx, goalType, strategy, arrangement, country, locale); err != nil {
		return "", err
	} else if ok {
		steps = append(steps, opportunity)
	}
	if len(steps) == 0 {
		steps = append(steps, generatedStep{Kind: "custom", Title: localized(locale, "Maintenir la dynamique professionnelle", "Maintain professional momentum"), Description: localized(locale, "Consolidez les compétences acquises par un nouveau résultat vérifiable.", "Consolidate acquired skills through a new verifiable outcome."), Hours: 1, Metadata: map[string]any{}})
	}
	pathID := uuid.NewString()
	estimated := 0
	for _, step := range steps {
		estimated += step.Hours
	}
	skillGaps := make([]map[string]any, 0, len(gaps))
	for _, item := range gaps {
		skillGaps = append(skillGaps, map[string]any{"public_id": item.ID, "slug": item.Slug, "title": item.Title, "importance": item.Importance, "current_level": item.Current, "target_level": item.Target, "gap": max(0, item.Target-item.Current)})
	}
	explanation, _ := json.Marshal(map[string]any{"strategy": strategy, "inputs": []string{"skills", "evidences", "weekly_hours", "budget", "location", "work_arrangement"}, "skill_gaps": skillGaps, "generated_without_ai": true})
	summary := localized(locale, fmt.Sprintf("%d compétences analysées et %d étapes explicables.", len(gaps), len(steps)), fmt.Sprintf("%d skill analyses and %d explainable steps.", len(gaps), len(steps)))
	if _, err = tx.Exec(ctx, `INSERT INTO professional.impact_paths(id,goal_id,strategy,version,status,summary,estimated_hours,estimated_cost_minor,currency,explanation) VALUES($1::uuid,$2::uuid,$3,$4,'active',$5,$6,0,$7,$8::jsonb)`, pathID, goalID, strategy, version, summary, estimated, currency, explanation); err != nil {
		return "", err
	}
	for position, step := range steps {
		metadata, _ := json.Marshal(step.Metadata)
		if _, err = tx.Exec(ctx, `INSERT INTO professional.impact_path_steps(path_id,position,step_type,related_type,related_legacy_id,title,description,status,is_required,estimated_hours,estimated_cost_minor,metadata) VALUES($1::uuid,$2,$3,NULLIF($4,''),$5,$6,NULLIF($7,''),'pending',true,$8,0,$9::jsonb)`, pathID, position+1, step.Kind, step.RelatedType, step.RelatedLegacy, step.Title, step.Description, step.Hours, metadata); err != nil {
			return "", err
		}
	}
	if _, err = repository.refreshProgressTx(ctx, tx, accountID, goalID); err != nil {
		return "", err
	}
	return pathID, nil
}

func (repository *PostgresRepository) opportunityTx(ctx context.Context, tx pgx.Tx, goalType, strategy, arrangement, country, locale string) (generatedStep, bool, error) {
	if goalType == "career_job" || goalType == "promotion" || goalType == "career_change" {
		var legacy pgtype.Int8
		var slug, title string
		err := tx.QueryRow(ctx, `SELECT job.legacy_id,job.slug,COALESCE(translation.title,job.slug) FROM professional.jobs job LEFT JOIN LATERAL(SELECT item.title FROM professional.job_translations item WHERE item.job_id=job.id ORDER BY(item.locale=$1)DESC,(item.locale='en')DESC,item.locale LIMIT 1)translation ON true WHERE job.status='published' AND job.deleted_at IS NULL AND NOT job.is_private AND ($2='' OR job.country IS NULL OR job.country=$2) AND ($3 NOT IN ('remote') OR job.work_arrangement='remote') ORDER BY job.created_at DESC LIMIT 1`, normalizedLocale(locale), emptyToNil(country), coalesceArrangement(strategy, arrangement)).Scan(&legacy, &slug, &title)
		if err == nil {
			var legacyPointer *int64
			if legacy.Valid {
				value := legacy.Int64
				legacyPointer = &value
			}
			return generatedStep{Kind: "job", Title: localized(locale, "Se préparer pour : "+title, "Prepare for: "+title), Description: localized(locale, "Complétez les écarts précédents avant de postuler.", "Complete the preceding gaps before applying."), RelatedType: "App\\Models\\Job", RelatedLegacy: legacyPointer, Hours: 2, Metadata: map[string]any{"url": "/jobs/" + slug}}, true, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return generatedStep{}, false, err
		}
	}
	switch goalType {
	case "freelance":
		return generatedStep{Kind: "freelance", Title: localized(locale, "Préparer une mission freelance", "Prepare for a freelance mission"), Description: localized(locale, "Analysez le besoin et préparez des preuves pertinentes.", "Review the brief and prepare relevant evidence."), Hours: 2, Metadata: map[string]any{"url": "/panel/freelance"}}, true, nil
	case "entrepreneurship":
		return generatedStep{Kind: "startup", Title: localized(locale, "Créer ou renforcer la startup", "Create or strengthen the startup"), Description: localized(locale, "Transformez les compétences acquises en jalon de startup.", "Turn acquired skills into a startup milestone."), Hours: 2, Metadata: map[string]any{"url": "/panel/startups"}}, true, nil
	case "research":
		return generatedStep{Kind: "research", Title: localized(locale, "Déposer et soumettre la recherche", "Deposit and submit the research"), Description: localized(locale, "Reliez le travail à ses méthodes, preuves et compétences.", "Connect the work to its methods, evidence and skills."), Hours: 2, Metadata: map[string]any{"url": "/panel/research/new"}}, true, nil
	default:
		return generatedStep{Kind: "project", Title: localized(locale, "Publier un projet démonstrateur", "Publish a demonstrator project"), Description: localized(locale, "Créez un projet démontrant les compétences ciblées.", "Create a project demonstrating the target skills."), Hours: 2, Metadata: map[string]any{"url": "/panel/professional/projects"}}, true, nil
	}
}

func (repository *PostgresRepository) refreshProgressTx(ctx context.Context, tx pgx.Tx, accountID, goalID string) (int, error) {
	rows, err := tx.Query(ctx, `SELECT COALESCE(user_skill.level,0)::int,value.target_level::int,EXISTS(SELECT 1 FROM professional.skill_evidences evidence WHERE evidence.account_id=$2::uuid AND evidence.skill_id=value.skill_id) FROM professional.impact_goal_skills value LEFT JOIN professional.user_skills user_skill ON user_skill.account_id=$2::uuid AND user_skill.skill_id=value.skill_id WHERE value.goal_id=$1::uuid`, goalID, accountID)
	if err != nil {
		return 0, err
	}
	skillTotal, skillCount, evidenceCount := 0.0, 0, 0
	for rows.Next() {
		var current, target int
		var evidence bool
		if err = rows.Scan(&current, &target, &evidence); err != nil {
			rows.Close()
			return 0, err
		}
		if target > 0 {
			skillTotal += math.Min(1, float64(current)/float64(target))
		}
		skillCount++
		if evidence {
			evidenceCount++
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return 0, err
	}
	skillRatio := 1.0
	evidenceRatio := 1.0
	if skillCount > 0 {
		skillRatio = skillTotal / float64(skillCount)
		evidenceRatio = float64(evidenceCount) / float64(skillCount)
	}
	var totalSteps, completed int
	if err = tx.QueryRow(ctx, `SELECT count(*)::int,count(*) FILTER(WHERE step.status='completed')::int FROM professional.impact_path_steps step JOIN professional.impact_paths path ON path.id=step.path_id WHERE path.goal_id=$1::uuid AND path.version=(SELECT max(version) FROM professional.impact_paths WHERE goal_id=$1::uuid)`, goalID).Scan(&totalSteps, &completed); err != nil {
		return 0, err
	}
	stepRatio := 0.0
	if totalSteps > 0 {
		stepRatio = float64(completed) / float64(totalSteps)
	}
	score := int(math.Round(skillRatio*60 + stepRatio*25 + evidenceRatio*15))
	_, err = tx.Exec(ctx, `UPDATE professional.impact_goals SET progress=$2,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, goalID, score)
	return score, err
}

func reserve(ctx context.Context, tx pgx.Tx, scope, key, owner, requestHash string) ([]byte, bool, error) {
	result, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at) VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, scope, key, requestHash, owner)
	if err != nil {
		return nil, false, err
	}
	if result.RowsAffected() > 0 {
		return nil, false, nil
	}
	var storedHash, storedOwner string
	var body []byte
	var completed *time.Time
	if err = tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),response_body,completed_at FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, key).Scan(&storedHash, &storedOwner, &body, &completed); err != nil {
		return nil, false, err
	}
	if storedHash != requestHash || storedOwner != owner || completed == nil || len(body) == 0 {
		return nil, false, ErrIdempotencyConflict
	}
	return body, true, nil
}

func recordMutation(ctx context.Context, tx pgx.Tx, scope, key, goalID, action, event string, changes map[string]any) error {
	if changes == nil {
		changes = map[string]any{}
	}
	changesJSON, _ := json.Marshal(changes)
	body, _ := json.Marshal(map[string]string{"goal_id": goalID})
	var actor string
	if err := tx.QueryRow(ctx, `SELECT owner_public_id::text FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2`, scope, key).Scan(&actor); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes) VALUES($1::uuid,$2,'impact_goal',$3,$4::jsonb)`, actor, action, goalID, changesJSON); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('impact_goal',$1::text,$2::text,jsonb_build_object('goal_public_id',$1::text,'actor_public_id',$3::text),'{"contains_private_data":false}'::jsonb)`, goalID, event, actor); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=200,response_body=$3::jsonb,completed_at=CURRENT_TIMESTAMP WHERE scope=$1 AND idempotency_key=$2`, scope, key, body)
	return err
}

func progressFor(skills []GoalSkill, path *Path) Progress {
	skillRatio, evidenceRatio := 1.0, 1.0
	if len(skills) > 0 {
		skillSum, evidence := 0.0, 0
		for _, skill := range skills {
			skillSum += float64(skill.Progress) / 100
			if skill.EvidenceCount > 0 {
				evidence++
			}
		}
		skillRatio = skillSum / float64(len(skills))
		evidenceRatio = float64(evidence) / float64(len(skills))
	}
	stepRatio := 0.0
	if path != nil && len(path.Steps) > 0 {
		completed := 0
		for _, step := range path.Steps {
			if step.Status == "completed" {
				completed++
			}
		}
		stepRatio = float64(completed) / float64(len(path.Steps))
	}
	components := map[string]float64{"skills": math.Round(skillRatio*6000) / 100, "steps": math.Round(stepRatio*2500) / 100, "evidence": math.Round(evidenceRatio*1500) / 100}
	return Progress{Score: int(math.Round(components["skills"] + components["steps"] + components["evidence"])), Components: components, Weights: map[string]int{"skills": 60, "steps": 25, "evidence": 15}, Explanation: "Progress combines target skills, completed steps and available evidence. No hidden score is used."}
}
func commandHash(value any) string {
	payload, _ := json.Marshal(value)
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:])
}
func retrySerializableVoid(ctx context.Context, operation func() error) error {
	_, err := platformdatabase.RetrySerializable(ctx, func() (struct{}, error) { return struct{}{}, operation() })
	return err
}
func decodeObject(payload []byte) map[string]any {
	result := map[string]any{}
	if len(payload) > 0 {
		_ = json.Unmarshal(payload, &result)
	}
	return result
}
func normalizedLocale(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if strings.HasPrefix(value, "fr") {
		return "fr"
	}
	return "en"
}
func localized(locale, fr, en string) string {
	if normalizedLocale(locale) == "fr" {
		return fr
	}
	return en
}
func bound(value, minimum, maximum, fallback int) int {
	if value < minimum {
		return fallback
	}
	if value > maximum {
		return maximum
	}
	return value
}
func emptyToNil(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}
func coalesceArrangement(strategy, arrangement string) string {
	if strategy == "remote" || arrangement == "remote" {
		return "remote"
	}
	return arrangement
}
