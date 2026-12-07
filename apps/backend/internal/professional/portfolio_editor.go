package professional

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
	"github.com/jackc/pgx/v5/pgxpool"

	platformdatabase "lms.local/platform/internal/platform/database"
)

const (
	portfolioPermission = "panel_professional_portfolio"
	skillsPermission    = "panel_professional_skills"
)

var (
	ErrPortfolioSlugConflict = errors.New("professional portfolio slug is unavailable")
	ErrPortfolioSkillMissing = errors.New("professional skill not found")
	ErrPortfolioSkillAbsent  = errors.New("professional skill is not attached to account")
	ErrPortfolioIdempotency  = errors.New("professional portfolio idempotency conflict")
)

type PortfolioEditorRepository interface {
	LoadPortfolioEditor(context.Context, string, string, bool) (PortfolioEditor, error)
	UpdatePortfolio(context.Context, PortfolioUpdateCommand) (EditorMutationResult, error)
	AddPortfolioSkill(context.Context, SkillAddCommand) (EditorMutationResult, error)
	SetPortfolioSkillVisibility(context.Context, SkillVisibilityCommand) (EditorMutationResult, error)
}

type PortfolioEditor struct {
	Profile         EditablePortfolio  `json:"profile"`
	Skills          []ManagedSkill     `json:"skills"`
	SkillCatalog    []SkillCatalogItem `json:"skill_catalog"`
	CanManageSkills bool               `json:"can_manage_skills"`
}

type EditablePortfolio struct {
	Exists               bool   `json:"exists"`
	PublicID             string `json:"public_id,omitempty"`
	Slug                 string `json:"slug"`
	PublicURL            string `json:"public_url,omitempty"`
	QRPath               string `json:"qr_path,omitempty"`
	ProfessionalTitle    string `json:"professional_title,omitempty"`
	Summary              string `json:"summary,omitempty"`
	Availability         string `json:"availability"`
	Location             string `json:"location,omitempty"`
	PreferredArrangement string `json:"preferred_work_arrangement,omitempty"`
	PreferredCurrency    string `json:"preferred_currency,omitempty"`
	Public               bool   `json:"is_public"`
	AnalyticsConsent     bool   `json:"analytics_consent"`
}

type ManagedSkill struct {
	PublicID      string `json:"public_id"`
	Slug          string `json:"slug"`
	Title         string `json:"title"`
	Level         int    `json:"level"`
	Progress      int    `json:"progress"`
	Status        string `json:"status"`
	Visible       bool   `json:"visible"`
	EvidenceCount int    `json:"evidence_count"`
	Verified      bool   `json:"verified"`
}

type SkillCatalogItem struct {
	PublicID string `json:"public_id"`
	Slug     string `json:"slug"`
	Title    string `json:"title"`
	Category string `json:"category,omitempty"`
}

type PortfolioUpdateCommand struct {
	ActorID              string
	IdempotencyKey       string
	Slug                 string
	ProfessionalTitle    string
	Summary              string
	Availability         string
	Location             string
	PreferredArrangement string
	PreferredCurrency    string
	Public               bool
	AnalyticsConsent     bool
}

type SkillAddCommand struct {
	ActorID, IdempotencyKey, SkillID, Status string
	Level                                    int
}

type SkillVisibilityCommand struct {
	ActorID, IdempotencyKey, SkillID string
	Visible                          bool
}

type EditorMutationResult struct {
	Kind     string `json:"kind"`
	PublicID string `json:"public_id"`
	Status   string `json:"status"`
	Reused   bool   `json:"reused"`
}

type PostgresPortfolioEditorRepository struct {
	pool         *pgxpool.Pool
	publicWebURL string
}

func NewPostgresPortfolioEditorRepository(pool *pgxpool.Pool, publicWebURL string) *PostgresPortfolioEditorRepository {
	return &PostgresPortfolioEditorRepository{pool: pool, publicWebURL: strings.TrimRight(publicWebURL, "/")}
}

func (repository *PostgresPortfolioEditorRepository) LoadPortfolioEditor(ctx context.Context, accountID, locale string, canManageSkills bool) (PortfolioEditor, error) {
	locale = normalizeLocale(locale)
	editor := PortfolioEditor{Skills: []ManagedSkill{}, SkillCatalog: []SkillCatalogItem{}, CanManageSkills: canManageSkills}
	var username, fallbackTitle, fallbackSummary, fallbackCurrency string
	err := repository.pool.QueryRow(ctx, `
SELECT COALESCE(account.username::text,''),COALESCE(account_profile.headline,''),COALESCE(account_profile.about,''),COALESCE(preference.currency,''),
       profile.id IS NOT NULL,COALESCE(profile.id::text,''),COALESCE(profile.slug,''),COALESCE(profile.professional_title,''),COALESCE(profile.summary,''),
       COALESCE(profile.availability,'unavailable'),COALESCE(profile.location,''),COALESCE(profile.preferred_work_arrangement,''),COALESCE(profile.preferred_currency,''),
       COALESCE(profile.is_public,true),COALESCE(profile.analytics_consent,false)
FROM identity.accounts account
LEFT JOIN identity.account_profiles account_profile ON account_profile.account_id=account.id
LEFT JOIN identity.account_preferences preference ON preference.account_id=account.id
LEFT JOIN professional.profiles profile ON profile.account_id=account.id AND profile.deleted_at IS NULL
WHERE account.id=$1::uuid AND account.deleted_at IS NULL`, accountID).Scan(
		&username, &fallbackTitle, &fallbackSummary, &fallbackCurrency, &editor.Profile.Exists, &editor.Profile.PublicID, &editor.Profile.Slug,
		&editor.Profile.ProfessionalTitle, &editor.Profile.Summary, &editor.Profile.Availability, &editor.Profile.Location,
		&editor.Profile.PreferredArrangement, &editor.Profile.PreferredCurrency, &editor.Profile.Public, &editor.Profile.AnalyticsConsent,
	)
	if err != nil {
		return PortfolioEditor{}, fmt.Errorf("load editable professional profile: %w", err)
	}
	if !editor.Profile.Exists {
		editor.Profile.Slug = strings.TrimSpace(username)
		if editor.Profile.Slug == "" {
			editor.Profile.Slug = "profile-" + accountID[:8]
		}
		editor.Profile.ProfessionalTitle, editor.Profile.Summary = fallbackTitle, fallbackSummary
		editor.Profile.PreferredCurrency = strings.ToUpper(fallbackCurrency)
		editor.Profile.Availability, editor.Profile.Public = "unavailable", true
	}
	if editor.Profile.Exists {
		editor.Profile.PublicURL = repository.publicWebURL + "/portfolio/" + url.PathEscape(editor.Profile.Slug)
		editor.Profile.QRPath = "/qr/" + editor.Profile.PublicID + "/image.svg"
	}
	if err := repository.loadManagedSkills(ctx, accountID, locale, &editor); err != nil {
		return PortfolioEditor{}, err
	}
	if canManageSkills {
		if err := repository.loadSkillCatalog(ctx, locale, &editor); err != nil {
			return PortfolioEditor{}, err
		}
	}
	return editor, nil
}

func (repository *PostgresPortfolioEditorRepository) loadManagedSkills(ctx context.Context, accountID, locale string, editor *PortfolioEditor) error {
	rows, err := repository.pool.Query(ctx, `
SELECT skill.id::text,skill.slug,COALESCE(translation.title,skill.slug),value.level,value.progress,value.status,value.is_visible,
       (SELECT count(*)::int FROM professional.skill_evidences evidence WHERE evidence.account_id=value.account_id AND evidence.skill_id=value.skill_id),
       EXISTS(SELECT 1 FROM professional.skill_evidences evidence WHERE evidence.account_id=value.account_id AND evidence.skill_id=value.skill_id AND evidence.verified_at IS NOT NULL)
FROM professional.user_skills value JOIN professional.skills skill ON skill.id=value.skill_id
LEFT JOIN LATERAL (SELECT item.title FROM professional.skill_translations item WHERE item.skill_id=skill.id ORDER BY (item.locale=$2) DESC,(item.locale='en') DESC,item.locale,item.id LIMIT 1) translation ON true
WHERE value.account_id=$1::uuid ORDER BY value.progress DESC,value.level DESC,translation.title,skill.slug`, accountID, locale)
	if err != nil {
		return fmt.Errorf("load managed professional skills: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var skill ManagedSkill
		if err := rows.Scan(&skill.PublicID, &skill.Slug, &skill.Title, &skill.Level, &skill.Progress, &skill.Status, &skill.Visible, &skill.EvidenceCount, &skill.Verified); err != nil {
			return err
		}
		editor.Skills = append(editor.Skills, skill)
	}
	return rows.Err()
}

func (repository *PostgresPortfolioEditorRepository) loadSkillCatalog(ctx context.Context, locale string, editor *PortfolioEditor) error {
	rows, err := repository.pool.Query(ctx, `
SELECT skill.id::text,skill.slug,COALESCE(translation.title,skill.slug),COALESCE(category_translation.title,'')
FROM professional.skills skill
LEFT JOIN LATERAL (SELECT item.title FROM professional.skill_translations item WHERE item.skill_id=skill.id ORDER BY (item.locale=$1) DESC,(item.locale='en') DESC,item.locale,item.id LIMIT 1) translation ON true
LEFT JOIN professional.skill_categories category ON category.id=skill.category_id
LEFT JOIN LATERAL (SELECT item.title FROM professional.skill_category_translations item WHERE item.category_id=category.id ORDER BY (item.locale=$1) DESC,(item.locale='en') DESC,item.locale,item.id LIMIT 1) category_translation ON true
WHERE skill.active ORDER BY category_translation.title,translation.title,skill.slug LIMIT 500`, locale)
	if err != nil {
		return fmt.Errorf("load professional skill catalog: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var skill SkillCatalogItem
		if err := rows.Scan(&skill.PublicID, &skill.Slug, &skill.Title, &skill.Category); err != nil {
			return err
		}
		editor.SkillCatalog = append(editor.SkillCatalog, skill)
	}
	return rows.Err()
}

func (repository *PostgresPortfolioEditorRepository) UpdatePortfolio(ctx context.Context, command PortfolioUpdateCommand) (EditorMutationResult, error) {
	return repository.mutate(ctx, "professional.portfolio.update", command.ActorID, command.IdempotencyKey, command, func(tx pgx.Tx) (EditorMutationResult, error) {
		var conflicting bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM professional.profiles WHERE lower(slug)=lower($1) AND account_id<>$2::uuid AND deleted_at IS NULL)`, command.Slug, command.ActorID).Scan(&conflicting); err != nil {
			return EditorMutationResult{}, err
		}
		if conflicting {
			return EditorMutationResult{}, ErrPortfolioSlugConflict
		}
		var profileID string
		err := tx.QueryRow(ctx, `SELECT id::text FROM professional.profiles WHERE account_id=$1::uuid AND deleted_at IS NULL FOR UPDATE`, command.ActorID).Scan(&profileID)
		created := errors.Is(err, pgx.ErrNoRows)
		if err != nil && !created {
			return EditorMutationResult{}, err
		}
		if created {
			profileID = uuid.NewString()
			_, err = tx.Exec(ctx, `INSERT INTO professional.profiles(id,account_id,slug,professional_title,summary,availability,location,preferred_work_arrangement,preferred_currency,is_public,analytics_consent) VALUES($1::uuid,$2::uuid,$3,NULLIF($4,''),NULLIF($5,''),$6,NULLIF($7,''),NULLIF($8,''),NULLIF($9,''),$10,$11)`, profileID, command.ActorID, command.Slug, command.ProfessionalTitle, command.Summary, command.Availability, command.Location, command.PreferredArrangement, command.PreferredCurrency, command.Public, command.AnalyticsConsent)
		} else {
			_, err = tx.Exec(ctx, `UPDATE professional.profiles SET slug=$2,professional_title=NULLIF($3,''),summary=NULLIF($4,''),availability=$5,location=NULLIF($6,''),preferred_work_arrangement=NULLIF($7,''),preferred_currency=NULLIF($8,''),is_public=$9,analytics_consent=$10,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, profileID, command.Slug, command.ProfessionalTitle, command.Summary, command.Availability, command.Location, command.PreferredArrangement, command.PreferredCurrency, command.Public, command.AnalyticsConsent)
		}
		if err != nil {
			return EditorMutationResult{}, err
		}
		status := "updated"
		if created {
			status = "created"
		}
		if err := recordPortfolioMutation(ctx, tx, command.ActorID, profileID, "professional.portfolio."+status, "ProfessionalPortfolioUpdated", map[string]any{"status": status, "public": command.Public, "analytics_consent": command.AnalyticsConsent}); err != nil {
			return EditorMutationResult{}, err
		}
		return EditorMutationResult{Kind: "profile", PublicID: profileID, Status: status}, nil
	})
}

func (repository *PostgresPortfolioEditorRepository) AddPortfolioSkill(ctx context.Context, command SkillAddCommand) (EditorMutationResult, error) {
	return repository.mutate(ctx, "professional.portfolio.skill.add", command.ActorID, command.IdempotencyKey, command, func(tx pgx.Tx) (EditorMutationResult, error) {
		var active bool
		if err := tx.QueryRow(ctx, `SELECT active FROM professional.skills WHERE id=$1::uuid`, command.SkillID).Scan(&active); errors.Is(err, pgx.ErrNoRows) || !active {
			return EditorMutationResult{}, ErrPortfolioSkillMissing
		} else if err != nil {
			return EditorMutationResult{}, err
		}
		progress := 0
		if command.Status == "learning" {
			progress = 25
		}
		_, err := tx.Exec(ctx, `INSERT INTO professional.user_skills(account_id,skill_id,level,progress,status,is_visible) VALUES($1::uuid,$2::uuid,$3,$4,$5,true)
ON CONFLICT(account_id,skill_id) DO UPDATE SET level=GREATEST(professional.user_skills.level,EXCLUDED.level),progress=GREATEST(professional.user_skills.progress,EXCLUDED.progress),status=CASE WHEN professional.user_skills.status IN ('declared','learning') THEN CASE WHEN EXCLUDED.status='learning' THEN 'learning' ELSE professional.user_skills.status END ELSE professional.user_skills.status END,updated_at=CURRENT_TIMESTAMP`, command.ActorID, command.SkillID, command.Level, progress, command.Status)
		if err != nil {
			return EditorMutationResult{}, err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO professional.skill_evidences(account_id,skill_id,evidence_type,level,score,metadata) SELECT $1::uuid,$2::uuid,'declaration',$3,$4,'{"self_declared":true}'::jsonb WHERE NOT EXISTS(SELECT 1 FROM professional.skill_evidences WHERE account_id=$1::uuid AND skill_id=$2::uuid AND evidence_type='declaration' AND source_type IS NULL)`, command.ActorID, command.SkillID, command.Level, progress); err != nil {
			return EditorMutationResult{}, err
		}
		if err := recordPortfolioMutation(ctx, tx, command.ActorID, command.SkillID, "professional.skill.added", "ProfessionalSkillAdded", map[string]any{"level": command.Level, "status": command.Status}); err != nil {
			return EditorMutationResult{}, err
		}
		return EditorMutationResult{Kind: "skill", PublicID: command.SkillID, Status: command.Status}, nil
	})
}

func (repository *PostgresPortfolioEditorRepository) SetPortfolioSkillVisibility(ctx context.Context, command SkillVisibilityCommand) (EditorMutationResult, error) {
	return repository.mutate(ctx, "professional.portfolio.skill.visibility", command.ActorID, command.IdempotencyKey, command, func(tx pgx.Tx) (EditorMutationResult, error) {
		result, err := tx.Exec(ctx, `UPDATE professional.user_skills SET is_visible=$3,updated_at=CURRENT_TIMESTAMP WHERE account_id=$1::uuid AND skill_id=$2::uuid`, command.ActorID, command.SkillID, command.Visible)
		if err != nil {
			return EditorMutationResult{}, err
		}
		if result.RowsAffected() == 0 {
			return EditorMutationResult{}, ErrPortfolioSkillAbsent
		}
		status := "hidden"
		if command.Visible {
			status = "visible"
		}
		if err := recordPortfolioMutation(ctx, tx, command.ActorID, command.SkillID, "professional.skill.visibility_updated", "ProfessionalSkillVisibilityUpdated", map[string]any{"visible": command.Visible}); err != nil {
			return EditorMutationResult{}, err
		}
		return EditorMutationResult{Kind: "skill", PublicID: command.SkillID, Status: status}, nil
	})
}

func (repository *PostgresPortfolioEditorRepository) mutate(ctx context.Context, scope, actorID, key string, command any, operation func(pgx.Tx) (EditorMutationResult, error)) (EditorMutationResult, error) {
	return platformdatabase.RetrySerializable(ctx, func() (EditorMutationResult, error) {
		return repository.mutateOnce(ctx, scope, actorID, key, command, operation)
	})
}

func (repository *PostgresPortfolioEditorRepository) mutateOnce(ctx context.Context, scope, actorID, key string, command any, operation func(pgx.Tx) (EditorMutationResult, error)) (EditorMutationResult, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return EditorMutationResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	payload, err := json.Marshal(command)
	if err != nil {
		return EditorMutationResult{}, err
	}
	digest := sha256.Sum256(payload)
	hash := hex.EncodeToString(digest[:])
	inserted, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at) VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, scope, key, hash, actorID)
	if err != nil {
		return EditorMutationResult{}, err
	}
	if inserted.RowsAffected() == 0 {
		var storedHash, owner string
		var response []byte
		var completed *time.Time
		if err := tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),response_body,completed_at FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, key).Scan(&storedHash, &owner, &response, &completed); err != nil {
			return EditorMutationResult{}, err
		}
		if storedHash != hash || owner != actorID || completed == nil || len(response) == 0 {
			return EditorMutationResult{}, ErrPortfolioIdempotency
		}
		var replay EditorMutationResult
		if json.Unmarshal(response, &replay) != nil {
			return EditorMutationResult{}, ErrPortfolioIdempotency
		}
		replay.Reused = true
		if err := tx.Commit(ctx); err != nil {
			return EditorMutationResult{}, err
		}
		return replay, nil
	}
	mutation, err := operation(tx)
	if err != nil {
		return EditorMutationResult{}, err
	}
	stored, _ := json.Marshal(mutation)
	if _, err := tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=200,response_body=$3::jsonb,completed_at=CURRENT_TIMESTAMP WHERE scope=$1 AND idempotency_key=$2`, scope, key, stored); err != nil {
		return EditorMutationResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return EditorMutationResult{}, err
	}
	return mutation, nil
}

func recordPortfolioMutation(ctx context.Context, tx pgx.Tx, actorID, resourceID, action, eventType string, changes map[string]any) error {
	encoded, _ := json.Marshal(changes)
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes) VALUES($1::uuid,$2,'professional_portfolio',$3,$4::jsonb)`, actorID, action, resourceID, encoded); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('professional_portfolio',$1,$2,jsonb_build_object('resource_public_id',$1::text,'actor_public_id',$3::text),'{"contains_private_data":false}'::jsonb)`, resourceID, eventType, actorID)
	return err
}
