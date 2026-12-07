package ecosystem

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("ecosystem resource not found")

type PostgresRepository struct {
	pool         *pgxpool.Pool
	publicWebURL string
}

func NewPostgresRepository(pool *pgxpool.Pool, publicWebURL string) *PostgresRepository {
	return &PostgresRepository{pool: pool, publicWebURL: strings.TrimRight(publicWebURL, "/")}
}

func (repository *PostgresRepository) ListProjects(ctx context.Context, query ProjectQuery) (ProjectPage, error) {
	query = normalizeProjectQuery(query)
	where, arguments := buildProjectWhere(query)
	order := "project.updated_at DESC,project.id DESC"
	if query.Sort == "title" {
		order = "project.title,project.id"
	}
	offset := (query.Page - 1) * query.PerPage
	arguments = append(arguments, query.PerPage, offset)
	limitPlaceholder := "$" + strconv.Itoa(len(arguments)-1)
	offsetPlaceholder := "$" + strconv.Itoa(len(arguments))

	rows, err := repository.pool.Query(ctx, projectSelect+` WHERE `+where+` ORDER BY `+order+` LIMIT `+limitPlaceholder+` OFFSET `+offsetPlaceholder, arguments...)
	if err != nil {
		return ProjectPage{}, fmt.Errorf("query projects: %w", err)
	}
	defer rows.Close()
	projects := make([]Project, 0, query.PerPage)
	total := 0
	for rows.Next() {
		project, count, err := repository.scanProject(rows)
		if err != nil {
			return ProjectPage{}, err
		}
		total = count
		projects = append(projects, project)
	}
	if err := rows.Err(); err != nil {
		return ProjectPage{}, fmt.Errorf("iterate projects: %w", err)
	}
	if err := repository.hydrateProjects(ctx, projects, query.Locale); err != nil {
		return ProjectPage{}, err
	}
	return ProjectPage{Items: projects, Page: pagination(query.Page, query.PerPage, total)}, nil
}

func (repository *PostgresRepository) FindProject(ctx context.Context, identifier, locale string) (Project, error) {
	rows, err := repository.pool.Query(ctx, projectSelect+` WHERE (project.id::text=$1 OR project.slug=$1)
AND project.status='published' AND project.visibility='public' AND project.deleted_at IS NULL
AND account.status='active' AND account.deleted_at IS NULL`, identifier)
	if err != nil {
		return Project{}, fmt.Errorf("query project: %w", err)
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return Project{}, fmt.Errorf("iterate project: %w", err)
		}
		return Project{}, ErrNotFound
	}
	project, _, err := repository.scanProject(rows)
	if err != nil {
		return Project{}, err
	}
	projects := []Project{project}
	if err := repository.hydrateProjects(ctx, projects, normalizeLocale(locale)); err != nil {
		return Project{}, err
	}
	return projects[0], nil
}

const projectSelect = `
SELECT project.id::text,project.slug,project.title,COALESCE(project.summary,''),COALESCE(project.description,''),
       COALESCE(project.cover_path,''),COALESCE(project.demo_url,''),COALESCE(project.repository_url,''),project.visibility,project.looking_for_collaborators,
       CASE WHEN startup.id IS NOT NULL THEN 'startup' WHEN profile.availability IN ('open_to_freelance','open_to_both') THEN 'freelance' ELSE 'personal' END,
       account.id::text,account.display_name,COALESCE(account_profile.avatar_path,''),COALESCE(profile.slug,''),COALESCE(profile.professional_title,''),
       COALESCE(startup.id::text,''),COALESCE(startup.slug,''),COALESCE(startup.name,''),
       0::int,0::int,(SELECT count(*)::int FROM professional.project_members member WHERE member.project_id=project.id AND member.status='active'),
       project.created_at,project.updated_at,count(*) OVER ()
FROM professional.projects project
JOIN identity.accounts account ON account.id=project.owner_id
LEFT JOIN identity.account_profiles account_profile ON account_profile.account_id=account.id
LEFT JOIN professional.profiles profile ON profile.account_id=account.id AND profile.deleted_at IS NULL
LEFT JOIN professional.startups startup ON startup.id=project.startup_id AND startup.status='published' AND startup.deleted_at IS NULL`

func (repository *PostgresRepository) scanProject(row pgx.Row) (Project, int, error) {
	var project Project
	var owner Person
	var startupID, startupSlug, startupName string
	var createdAt, updatedAt time.Time
	var total int
	if err := row.Scan(&project.internalID, &project.Slug, &project.Title, &project.Summary, &project.Description,
		&project.Cover, &project.DemoURL, &project.RepositoryURL, &project.Visibility, &project.LookingForCollaborators,
		&project.Origin, &owner.PublicID, &owner.DisplayName, &owner.Avatar, &owner.PortfolioSlug, &owner.ProfessionalTitle,
		&startupID, &startupSlug, &startupName, &project.Metrics.Reactions, &project.Metrics.Comments, &project.Metrics.Members,
		&createdAt, &updatedAt, &total); err != nil {
		return Project{}, 0, fmt.Errorf("scan project: %w", err)
	}
	project.PublicID = project.internalID
	project.URL = repository.publicWebURL + "/projects/" + url.PathEscape(project.Slug)
	project.Owner = owner
	project.Skills = []Skill{}
	project.Media = []ProjectMedia{}
	project.Members = []Member{}
	project.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	project.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	if startupID != "" {
		project.Startup = &StartupReference{PublicID: startupID, Slug: startupSlug, Name: startupName}
	}
	return project, total, nil
}

func (repository *PostgresRepository) hydrateProjects(ctx context.Context, projects []Project, locale string) error {
	if len(projects) == 0 {
		return nil
	}
	ids, indexes := projectIDs(projects)
	rows, err := repository.pool.Query(ctx, `
SELECT value.project_id::text,skill.id::text,skill.slug,COALESCE(translation.title,skill.slug),value.importance,value.target_level,value.weight
FROM professional.project_skills value
JOIN professional.skills skill ON skill.id=value.skill_id AND skill.active
LEFT JOIN LATERAL (SELECT item.title FROM professional.skill_translations item WHERE item.skill_id=skill.id ORDER BY (item.locale=$2) DESC,(item.locale='en') DESC,item.locale,item.id LIMIT 1) translation ON true
WHERE value.project_id=ANY($1::uuid[]) ORDER BY value.project_id,value.weight DESC,translation.title`, ids, normalizeLocale(locale))
	if err != nil {
		return fmt.Errorf("query project skills: %w", err)
	}
	for rows.Next() {
		var projectID string
		var skill Skill
		if err := rows.Scan(&projectID, &skill.PublicID, &skill.Slug, &skill.Title, &skill.Importance, &skill.TargetLevel, &skill.Weight); err != nil {
			rows.Close()
			return fmt.Errorf("scan project skill: %w", err)
		}
		if index, ok := indexes[projectID]; ok {
			projects[index].Skills = append(projects[index].Skills, skill)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	rows, err = repository.pool.Query(ctx, `SELECT media.project_id::text,media.id::text,media.media_type,media.url,COALESCE(media.title,''),media.display_order
FROM professional.project_media media WHERE media.project_id=ANY($1::uuid[]) ORDER BY media.project_id,media.display_order,media.id`, ids)
	if err != nil {
		return fmt.Errorf("query project media: %w", err)
	}
	for rows.Next() {
		var projectID string
		var media ProjectMedia
		if err := rows.Scan(&projectID, &media.PublicID, &media.Type, &media.URL, &media.Title, &media.Order); err != nil {
			rows.Close()
			return fmt.Errorf("scan project media: %w", err)
		}
		if index, ok := indexes[projectID]; ok {
			projects[index].Media = append(projects[index].Media, media)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	rows, err = repository.pool.Query(ctx, `
SELECT member.project_id::text,account.id::text,account.display_name,COALESCE(account_profile.avatar_path,''),COALESCE(profile.slug,''),COALESCE(profile.professional_title,''),member.role
FROM professional.project_members member JOIN identity.accounts account ON account.id=member.account_id AND account.status='active' AND account.deleted_at IS NULL
LEFT JOIN identity.account_profiles account_profile ON account_profile.account_id=account.id
LEFT JOIN professional.profiles profile ON profile.account_id=account.id AND profile.is_public AND profile.deleted_at IS NULL
WHERE member.project_id=ANY($1::uuid[]) AND member.status='active' ORDER BY member.project_id,account.display_name,account.id`, ids)
	if err != nil {
		return fmt.Errorf("query project members: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var projectID string
		var member Member
		if err := rows.Scan(&projectID, &member.Person.PublicID, &member.Person.DisplayName, &member.Person.Avatar, &member.Person.PortfolioSlug, &member.Person.ProfessionalTitle, &member.Role); err != nil {
			return fmt.Errorf("scan project member: %w", err)
		}
		if index, ok := indexes[projectID]; ok {
			projects[index].Members = append(projects[index].Members, member)
		}
	}
	return rows.Err()
}

func projectIDs(projects []Project) ([]string, map[string]int) {
	ids := make([]string, 0, len(projects))
	indexes := make(map[string]int, len(projects))
	for index := range projects {
		ids = append(ids, projects[index].internalID)
		indexes[projects[index].internalID] = index
	}
	return ids, indexes
}

func (repository *PostgresRepository) ListStartups(ctx context.Context, query StartupQuery) (StartupPage, error) {
	query = normalizeStartupQuery(query)
	where, arguments := buildStartupWhere(query)
	order := "startup.updated_at DESC,startup.id DESC"
	if query.Sort == "title" {
		order = "startup.name,startup.id"
	}
	offset := (query.Page - 1) * query.PerPage
	arguments = append(arguments, query.PerPage, offset)
	limitPlaceholder := "$" + strconv.Itoa(len(arguments)-1)
	offsetPlaceholder := "$" + strconv.Itoa(len(arguments))
	rows, err := repository.pool.Query(ctx, startupSelect+` WHERE `+where+` ORDER BY `+order+` LIMIT `+limitPlaceholder+` OFFSET `+offsetPlaceholder, arguments...)
	if err != nil {
		return StartupPage{}, fmt.Errorf("query startups: %w", err)
	}
	defer rows.Close()
	startups := make([]Startup, 0, query.PerPage)
	total := 0
	for rows.Next() {
		startup, count, err := repository.scanStartup(rows)
		if err != nil {
			return StartupPage{}, err
		}
		total = count
		startups = append(startups, startup)
	}
	if err := rows.Err(); err != nil {
		return StartupPage{}, fmt.Errorf("iterate startups: %w", err)
	}
	return StartupPage{Items: startups, Page: pagination(query.Page, query.PerPage, total)}, nil
}

func (repository *PostgresRepository) FindStartup(ctx context.Context, identifier, locale string) (Startup, error) {
	rows, err := repository.pool.Query(ctx, startupSelect+` WHERE (startup.id::text=$1 OR startup.slug=$1)
AND startup.status='published' AND startup.deleted_at IS NULL AND account.status='active' AND account.deleted_at IS NULL`, identifier)
	if err != nil {
		return Startup{}, fmt.Errorf("query startup: %w", err)
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return Startup{}, fmt.Errorf("iterate startup: %w", err)
		}
		return Startup{}, ErrNotFound
	}
	startup, _, err := repository.scanStartup(rows)
	if err != nil {
		return Startup{}, err
	}
	if err := repository.hydrateStartup(ctx, &startup, normalizeLocale(locale)); err != nil {
		return Startup{}, err
	}
	return startup, nil
}

const startupSelect = `
SELECT startup.id::text,startup.slug,startup.name,COALESCE(startup.tagline,''),COALESCE(startup.pitch,''),COALESCE(startup.sector,''),startup.stage,COALESCE(startup.country,''),
       COALESCE(startup.website,''),COALESCE(startup.logo_path,''),COALESCE(startup.cover_path,''),CASE WHEN startup.pitch_visibility='public' THEN COALESCE(startup.pitch_deck_path,'') ELSE '' END,startup.pitch_visibility,startup.traction,
       account.id::text,account.display_name,COALESCE(account_profile.avatar_path,''),COALESCE(profile.slug,''),COALESCE(profile.professional_title,''),
       (SELECT count(*)::int FROM professional.startup_members member WHERE member.startup_id=startup.id AND member.status='active'),
       (SELECT count(*)::int FROM professional.projects project WHERE project.startup_id=startup.id AND project.status='published' AND project.visibility='public' AND project.deleted_at IS NULL),
       (SELECT count(*)::int FROM professional.jobs job WHERE job.startup_id=startup.id AND job.status='published' AND NOT job.is_private AND job.deleted_at IS NULL),
       0::int,startup.created_at,startup.updated_at,count(*) OVER ()
FROM professional.startups startup
JOIN identity.accounts account ON account.id=startup.owner_id
LEFT JOIN identity.account_profiles account_profile ON account_profile.account_id=account.id
LEFT JOIN professional.profiles profile ON profile.account_id=account.id AND profile.deleted_at IS NULL`

func (repository *PostgresRepository) scanStartup(row pgx.Row) (Startup, int, error) {
	var startup Startup
	var traction []byte
	var createdAt, updatedAt time.Time
	var total int
	if err := row.Scan(&startup.internalID, &startup.Slug, &startup.Name, &startup.Tagline, &startup.Pitch, &startup.Sector, &startup.Stage, &startup.Country,
		&startup.Website, &startup.Logo, &startup.Cover, &startup.PitchDeck, &startup.PitchVisibility, &traction,
		&startup.Owner.PublicID, &startup.Owner.DisplayName, &startup.Owner.Avatar, &startup.Owner.PortfolioSlug, &startup.Owner.ProfessionalTitle,
		&startup.Metrics.Members, &startup.Metrics.Projects, &startup.Metrics.OpenJobs, &startup.Metrics.OpenMissions,
		&createdAt, &updatedAt, &total); err != nil {
		return Startup{}, 0, fmt.Errorf("scan startup: %w", err)
	}
	startup.PublicID = startup.internalID
	startup.URL = repository.publicWebURL + "/startups/" + url.PathEscape(startup.Slug)
	startup.Metrics.Opportunities = startup.Metrics.OpenJobs + startup.Metrics.OpenMissions
	startup.Members = []Member{}
	startup.Milestones = []StartupMilestone{}
	startup.Projects = []StartupProject{}
	startup.Jobs = []StartupJob{}
	startup.Traction = map[string]any{}
	if len(traction) > 0 {
		if err := json.Unmarshal(traction, &startup.Traction); err != nil {
			return Startup{}, 0, fmt.Errorf("decode startup traction: %w", err)
		}
	}
	startup.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	startup.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	return startup, total, nil
}

func (repository *PostgresRepository) hydrateStartup(ctx context.Context, startup *Startup, locale string) error {
	rows, err := repository.pool.Query(ctx, `
SELECT account.id::text,account.display_name,COALESCE(account_profile.avatar_path,''),COALESCE(profile.slug,''),COALESCE(profile.professional_title,''),member.role,COALESCE(member.title,'')
FROM professional.startup_members member JOIN identity.accounts account ON account.id=member.account_id AND account.status='active' AND account.deleted_at IS NULL
LEFT JOIN identity.account_profiles account_profile ON account_profile.account_id=account.id
LEFT JOIN professional.profiles profile ON profile.account_id=account.id AND profile.is_public AND profile.deleted_at IS NULL
WHERE member.startup_id=$1::uuid AND member.status='active' ORDER BY (member.role='owner') DESC,account.display_name,account.id`, startup.internalID)
	if err != nil {
		return fmt.Errorf("query startup members: %w", err)
	}
	for rows.Next() {
		var member Member
		if err := rows.Scan(&member.Person.PublicID, &member.Person.DisplayName, &member.Person.Avatar, &member.Person.PortfolioSlug, &member.Person.ProfessionalTitle, &member.Role, &member.Title); err != nil {
			rows.Close()
			return fmt.Errorf("scan startup member: %w", err)
		}
		startup.Members = append(startup.Members, member)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	rows, err = repository.pool.Query(ctx, `SELECT milestone.id::text,milestone.title,COALESCE(milestone.description,''),COALESCE(milestone.target_date::text,''),COALESCE(milestone.completed_at::text,''),milestone.status
FROM professional.startup_milestones milestone WHERE milestone.startup_id=$1::uuid ORDER BY milestone.target_date NULLS LAST,milestone.id`, startup.internalID)
	if err != nil {
		return fmt.Errorf("query startup milestones: %w", err)
	}
	for rows.Next() {
		var milestone StartupMilestone
		if err := rows.Scan(&milestone.PublicID, &milestone.Title, &milestone.Description, &milestone.TargetDate, &milestone.CompletedAt, &milestone.Status); err != nil {
			rows.Close()
			return fmt.Errorf("scan startup milestone: %w", err)
		}
		startup.Milestones = append(startup.Milestones, milestone)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	rows, err = repository.pool.Query(ctx, `SELECT project.id::text,project.slug,project.title,COALESCE(project.summary,''),COALESCE(project.cover_path,'')
FROM professional.projects project WHERE project.startup_id=$1::uuid AND project.status='published' AND project.visibility='public' AND project.deleted_at IS NULL
ORDER BY project.updated_at DESC,project.id DESC`, startup.internalID)
	if err != nil {
		return fmt.Errorf("query startup projects: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var project StartupProject
		if err := rows.Scan(&project.PublicID, &project.Slug, &project.Title, &project.Summary, &project.Cover); err != nil {
			return fmt.Errorf("scan startup project: %w", err)
		}
		startup.Projects = append(startup.Projects, project)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	rows, err = repository.pool.Query(ctx, `SELECT job.id::text,job.slug,translation.title,COALESCE(translation.summary,''),job.work_arrangement
FROM professional.jobs job
JOIN LATERAL (SELECT item.title,item.summary FROM professional.job_translations item WHERE item.job_id=job.id ORDER BY (item.locale=$2) DESC,(item.locale='en') DESC,item.locale,item.id LIMIT 1) translation ON true
WHERE job.startup_id=$1::uuid AND job.status='published' AND NOT job.is_private AND job.deleted_at IS NULL
ORDER BY job.updated_at DESC,job.id DESC`, startup.internalID, normalizeLocale(locale))
	if err != nil {
		return fmt.Errorf("query startup jobs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var job StartupJob
		if err := rows.Scan(&job.PublicID, &job.Slug, &job.Title, &job.Summary, &job.WorkArrangement); err != nil {
			return fmt.Errorf("scan startup job: %w", err)
		}
		startup.Jobs = append(startup.Jobs, job)
	}
	return rows.Err()
}

func buildProjectWhere(query ProjectQuery) (string, []any) {
	clauses := []string{"project.status='published'", "project.visibility='public'", "project.deleted_at IS NULL", "account.status='active'", "account.deleted_at IS NULL"}
	arguments := []any{}
	add := func(value any) string {
		arguments = append(arguments, value)
		return "$" + strconv.Itoa(len(arguments))
	}
	if query.Search != "" {
		placeholder := add("%" + escapeLike(query.Search) + "%")
		clauses = append(clauses, `(project.title ILIKE `+placeholder+` ESCAPE '\' OR project.summary ILIKE `+placeholder+` ESCAPE '\' OR project.description ILIKE `+placeholder+` ESCAPE '\' OR account.display_name ILIKE `+placeholder+` ESCAPE '\' OR startup.name ILIKE `+placeholder+` ESCAPE '\' OR EXISTS (SELECT 1 FROM professional.project_skills project_skill JOIN professional.skills skill ON skill.id=project_skill.skill_id LEFT JOIN professional.skill_translations translation ON translation.skill_id=skill.id WHERE project_skill.project_id=project.id AND (translation.title ILIKE `+placeholder+` ESCAPE '\' OR skill.synonyms::text ILIKE `+placeholder+` ESCAPE '\')))`)
	}
	if query.Skill != "" {
		placeholder := add(query.Skill)
		clauses = append(clauses, `EXISTS (SELECT 1 FROM professional.project_skills project_skill JOIN professional.skills skill ON skill.id=project_skill.skill_id WHERE project_skill.project_id=project.id AND (skill.slug=`+placeholder+` OR skill.id::text=`+placeholder+`))`)
	}
	if query.Collaborators {
		clauses = append(clauses, "project.looking_for_collaborators")
	}
	if query.Origin != "" {
		origin := `CASE WHEN startup.id IS NOT NULL THEN 'startup' WHEN profile.availability IN ('open_to_freelance','open_to_both') THEN 'freelance' ELSE 'personal' END`
		clauses = append(clauses, origin+"="+add(query.Origin))
	}
	return strings.Join(clauses, " AND "), arguments
}

func buildStartupWhere(query StartupQuery) (string, []any) {
	clauses := []string{"startup.status='published'", "startup.deleted_at IS NULL", "account.status='active'", "account.deleted_at IS NULL"}
	arguments := []any{}
	add := func(value any) string {
		arguments = append(arguments, value)
		return "$" + strconv.Itoa(len(arguments))
	}
	if query.Search != "" {
		placeholder := add("%" + escapeLike(query.Search) + "%")
		clauses = append(clauses, `(startup.name ILIKE `+placeholder+` ESCAPE '\' OR startup.tagline ILIKE `+placeholder+` ESCAPE '\' OR startup.pitch ILIKE `+placeholder+` ESCAPE '\' OR startup.sector ILIKE `+placeholder+` ESCAPE '\' OR startup.stage ILIKE `+placeholder+` ESCAPE '\' OR startup.country ILIKE `+placeholder+` ESCAPE '\' OR account.display_name ILIKE `+placeholder+` ESCAPE '\' OR EXISTS (SELECT 1 FROM professional.startup_members member JOIN identity.accounts member_account ON member_account.id=member.account_id WHERE member.startup_id=startup.id AND member.status='active' AND member_account.display_name ILIKE `+placeholder+` ESCAPE '\') OR EXISTS (SELECT 1 FROM professional.projects project WHERE project.startup_id=startup.id AND project.status='published' AND project.visibility='public' AND project.deleted_at IS NULL AND (project.title ILIKE `+placeholder+` ESCAPE '\' OR project.summary ILIKE `+placeholder+` ESCAPE '\' OR project.description ILIKE `+placeholder+` ESCAPE '\')))`)
	}
	if query.Sector != "" {
		clauses = append(clauses, "startup.sector="+add(query.Sector))
	}
	if query.Stage != "" {
		clauses = append(clauses, "startup.stage="+add(query.Stage))
	}
	if query.Country != "" {
		clauses = append(clauses, "startup.country="+add(strings.ToUpper(query.Country)))
	}
	return strings.Join(clauses, " AND "), arguments
}

func normalizeProjectQuery(query ProjectQuery) ProjectQuery {
	query.Search = strings.TrimSpace(query.Search)
	query.Skill = strings.TrimSpace(query.Skill)
	query.Origin = strings.TrimSpace(query.Origin)
	query.Locale = normalizeLocale(query.Locale)
	if query.Sort != "title" {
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

func normalizeStartupQuery(query StartupQuery) StartupQuery {
	query.Search = strings.TrimSpace(query.Search)
	query.Sector = strings.TrimSpace(query.Sector)
	query.Stage = strings.TrimSpace(query.Stage)
	query.Country = strings.TrimSpace(query.Country)
	query.Locale = normalizeLocale(query.Locale)
	if query.Sort != "title" {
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
	value = strings.ToLower(strings.TrimSpace(strings.Split(value, ",")[0]))
	if index := strings.IndexAny(value, "-_"); index > 0 {
		value = value[:index]
	}
	if len(value) < 2 || len(value) > 12 {
		return "fr"
	}
	return value
}

func escapeLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

func pagination(page, perPage, total int) PageMeta {
	lastPage := 1
	if total > 0 {
		lastPage = int(math.Ceil(float64(total) / float64(perPage)))
	}
	return PageMeta{CurrentPage: page, PerPage: perPage, Total: total, LastPage: lastPage}
}
