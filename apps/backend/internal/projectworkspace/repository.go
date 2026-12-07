package projectworkspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	platformdatabase "lms.local/platform/internal/platform/database"
)

const projectCreateScope = "professional.project.create"

type PostgresRepository struct {
	pool         *pgxpool.Pool
	publicWebURL string
}

func NewPostgresRepository(pool *pgxpool.Pool, publicWebURL string) *PostgresRepository {
	return &PostgresRepository{pool: pool, publicWebURL: strings.TrimRight(publicWebURL, "/")}
}

func (repository *PostgresRepository) ListOwned(ctx context.Context, accountID string, page, perPage int) (Page, error) {
	page, perPage = bounded(page, 1, 100000, 1), bounded(perPage, 1, 48, 12)
	rows, err := repository.pool.Query(ctx, projectSelect+`
WHERE project.owner_id=$1::uuid AND project.deleted_at IS NULL
ORDER BY project.created_at DESC,project.id DESC LIMIT $2 OFFSET $3`, accountID, perPage, (page-1)*perPage)
	if err != nil {
		return Page{}, fmt.Errorf("list owned projects: %w", err)
	}
	defer rows.Close()
	projects := make([]Project, 0, perPage)
	total := 0
	for rows.Next() {
		project, count, err := repository.scan(rows)
		if err != nil {
			return Page{}, err
		}
		total = count
		projects = append(projects, project)
	}
	if err := rows.Err(); err != nil {
		return Page{}, err
	}
	lastPage := int(math.Ceil(float64(total) / float64(perPage)))
	if lastPage < 1 {
		lastPage = 1
	}
	return Page{Projects: projects, Page: PageMeta{CurrentPage: page, LastPage: lastPage, PerPage: perPage, Total: total}}, nil
}

func (repository *PostgresRepository) Create(ctx context.Context, command CreateCommand) (CreateResult, error) {
	return platformdatabase.RetrySerializable(ctx, func() (CreateResult, error) {
		return repository.create(ctx, command)
	})
}

func (repository *PostgresRepository) create(ctx context.Context, command CreateCommand) (CreateResult, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return CreateResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	requestHash, err := hashCommand(command)
	if err != nil {
		return CreateResult{}, err
	}
	result, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at)
VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, projectCreateScope, command.IdempotencyKey, requestHash, command.OwnerID)
	if err != nil {
		return CreateResult{}, fmt.Errorf("reserve project idempotency: %w", err)
	}

	if result.RowsAffected() == 0 {
		var storedHash, storedOwner string
		var responseBody []byte
		var completedAt *time.Time
		if err := tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),response_body,completed_at
FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, projectCreateScope, command.IdempotencyKey).Scan(&storedHash, &storedOwner, &responseBody, &completedAt); err != nil {
			return CreateResult{}, err
		}
		if storedHash != requestHash || storedOwner != command.OwnerID || completedAt == nil || len(responseBody) == 0 {
			return CreateResult{}, ErrIdempotencyConflict
		}
		var stored struct {
			ProjectID string `json:"project_public_id"`
		}
		if json.Unmarshal(responseBody, &stored) != nil || stored.ProjectID == "" {
			return CreateResult{}, ErrIdempotencyConflict
		}
		project, err := repository.loadOwned(ctx, tx, command.OwnerID, stored.ProjectID)
		if err != nil {
			return CreateResult{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return CreateResult{}, err
		}
		return CreateResult{Project: project, Reused: true}, nil
	}

	projectID := uuid.NewString()
	slug := projectSlug(command.Title, projectID)
	if _, err := tx.Exec(ctx, `INSERT INTO professional.projects
(id,owner_id,slug,title,summary,description,cover_path,demo_url,repository_url,visibility,status,looking_for_collaborators,created_at,updated_at)
VALUES($1::uuid,$2::uuid,$3,$4,NULLIF($5,''),NULLIF($6,''),NULLIF($7,''),NULLIF($8,''),NULLIF($9,''),$10,'published',$11,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`,
		projectID, command.OwnerID, slug, command.Title, command.Summary, command.Description, command.CoverImage, command.DemoURL, command.RepositoryURL, command.Visibility, command.LookingForCollaborators); err != nil {
		return CreateResult{}, fmt.Errorf("create professional project: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
VALUES('professional_project',$1::text,'ProfessionalProjectCreated',jsonb_build_object('project_public_id',$1::text,'owner_public_id',$2::text),'{"contains_private_data":false}'::jsonb)`, projectID, command.OwnerID); err != nil {
		return CreateResult{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes)
VALUES($1::uuid,'professional.project.created','professional_project',$2::text,jsonb_build_object('visibility',$3::text,'looking_for_collaborators',$4::boolean))`, command.OwnerID, projectID, command.Visibility, command.LookingForCollaborators); err != nil {
		return CreateResult{}, err
	}
	responseBody, _ := json.Marshal(map[string]string{"project_public_id": projectID})
	if _, err := tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=201,response_body=$3::jsonb,completed_at=CURRENT_TIMESTAMP
WHERE scope=$1 AND idempotency_key=$2`, projectCreateScope, command.IdempotencyKey, responseBody); err != nil {
		return CreateResult{}, err
	}
	project, err := repository.loadOwned(ctx, tx, command.OwnerID, projectID)
	if err != nil {
		return CreateResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CreateResult{}, err
	}
	return CreateResult{Project: project}, nil
}

const projectSelect = `SELECT project.id::text,project.slug,project.title,COALESCE(project.summary,''),COALESCE(project.description,''),
COALESCE(project.cover_path,''),COALESCE(project.demo_url,''),COALESCE(project.repository_url,''),project.visibility,project.status,
project.looking_for_collaborators,project.created_at,project.updated_at,count(*) OVER () FROM professional.projects project`

func (repository *PostgresRepository) loadOwned(ctx context.Context, tx pgx.Tx, ownerID, projectID string) (Project, error) {
	row := tx.QueryRow(ctx, projectSelect+` WHERE project.owner_id=$1::uuid AND project.id=$2::uuid AND project.deleted_at IS NULL`, ownerID, projectID)
	project, _, err := repository.scan(row)
	return project, err
}

type rowScanner interface{ Scan(...any) error }

func (repository *PostgresRepository) scan(row rowScanner) (Project, int, error) {
	var project Project
	var createdAt, updatedAt time.Time
	var total int
	if err := row.Scan(&project.PublicID, &project.Slug, &project.Title, &project.Summary, &project.Description, &project.CoverImage,
		&project.DemoURL, &project.RepositoryURL, &project.Visibility, &project.Status, &project.LookingForCollaborators, &createdAt, &updatedAt, &total); err != nil {
		return Project{}, 0, fmt.Errorf("scan professional project: %w", err)
	}
	project.PublicURL = repository.publicWebURL + "/projects/" + url.PathEscape(project.Slug)
	project.CreatedAt, project.UpdatedAt = createdAt.UTC().Format(time.RFC3339Nano), updatedAt.UTC().Format(time.RFC3339Nano)
	return project, total, nil
}

func hashCommand(command CreateCommand) (string, error) {
	payload, err := json.Marshal(struct {
		Title, Summary, Description, CoverImage, DemoURL, RepositoryURL, Visibility string
		LookingForCollaborators                                                     bool
	}{command.Title, command.Summary, command.Description, command.CoverImage, command.DemoURL, command.RepositoryURL, command.Visibility, command.LookingForCollaborators})
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func projectSlug(title, projectID string) string {
	base := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(title), "-"), "-")
	if base == "" {
		base = "project"
	}
	if len(base) > 145 {
		base = strings.Trim(base[:145], "-")
	}
	return base + "-" + projectID[:8]
}

func bounded(value, minimum, maximum, fallback int) int {
	if value < minimum {
		return fallback
	}
	if value > maximum {
		return maximum
	}
	return value
}
