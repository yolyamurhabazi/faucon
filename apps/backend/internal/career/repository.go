package career

import (
	"context"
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

var ErrNotFound = errors.New("job not found")

type PostgresRepository struct {
	pool         *pgxpool.Pool
	publicWebURL string
}

func NewPostgresRepository(pool *pgxpool.Pool, publicWebURL string) *PostgresRepository {
	return &PostgresRepository{pool: pool, publicWebURL: strings.TrimRight(publicWebURL, "/")}
}

func (repository *PostgresRepository) ListJobs(ctx context.Context, query Query) (Page, error) {
	query = normalizeQuery(query)
	where, arguments := buildWhere(query)
	order := "job.updated_at DESC,job.id DESC"
	if query.Sort == "title" {
		order = "translation.title,job.id"
	}
	if query.Sort == "salary" {
		order = "COALESCE(job.max_salary_minor,job.fixed_salary_minor,job.min_salary_minor,0) DESC,job.id"
	}
	offset := (query.Page - 1) * query.PerPage
	arguments = append(arguments, query.Locale, query.PerPage, offset)
	localePlaceholder := "$" + strconv.Itoa(len(arguments)-2)
	limitPlaceholder := "$" + strconv.Itoa(len(arguments)-1)
	offsetPlaceholder := "$" + strconv.Itoa(len(arguments))
	rows, err := repository.pool.Query(ctx, jobSelect(localePlaceholder)+` WHERE `+where+` ORDER BY `+order+` LIMIT `+limitPlaceholder+` OFFSET `+offsetPlaceholder, arguments...)
	if err != nil {
		return Page{}, fmt.Errorf("query jobs: %w", err)
	}
	defer rows.Close()
	items := make([]Job, 0, query.PerPage)
	total := 0
	for rows.Next() {
		item, count, err := repository.scanJob(rows)
		if err != nil {
			return Page{}, err
		}
		total = count
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return Page{}, fmt.Errorf("iterate jobs: %w", err)
	}
	if err := repository.hydrateSkills(ctx, items, query.Locale); err != nil {
		return Page{}, err
	}
	return Page{Items: items, Page: pagination(query.Page, query.PerPage, total)}, nil
}

func (repository *PostgresRepository) FindJob(ctx context.Context, identifier, locale string) (Job, error) {
	locale = normalizeLocale(locale)
	rows, err := repository.pool.Query(ctx, jobSelect("$2")+` WHERE (job.id::text=$1 OR job.slug=$1)
AND job.status='published' AND NOT job.is_private AND job.deleted_at IS NULL
AND account.status='active' AND account.deleted_at IS NULL`, identifier, locale)
	if err != nil {
		return Job{}, fmt.Errorf("query job: %w", err)
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return Job{}, err
		}
		return Job{}, ErrNotFound
	}
	item, _, err := repository.scanJob(rows)
	if err != nil {
		return Job{}, err
	}
	items := []Job{item}
	if err := repository.hydrateSkills(ctx, items, locale); err != nil {
		return Job{}, err
	}
	return items[0], nil
}

func jobSelect(localePlaceholder string) string {
	return `
SELECT job.id::text,job.slug,translation.title,COALESCE(translation.summary,''),COALESCE(translation.description,''),COALESCE(translation.important_notes,''),COALESCE(translation.seo_description,''),
       COALESCE(job.thumbnail_path,''),COALESCE(job.cover_path,''),COALESCE(job.icon_path,''),COALESCE(job.video_path,''),
       account.id::text,account.display_name,COALESCE(account_profile.avatar_path,''),COALESCE(profile.slug,''),COALESCE(profile.professional_title,''),
       COALESCE(startup.id::text,''),COALESCE(startup.slug,''),COALESCE(startup.name,''),
       COALESCE(category.id::text,''),COALESCE(category_translation.title,''),COALESCE(employment.id::text,''),COALESCE(employment_translation.title,''),COALESCE(experience.id::text,''),COALESCE(experience_translation.title,''),
       job.work_arrangement,job.payment_type,job.fixed_salary_minor,job.min_salary_minor,job.max_salary_minor,COALESCE(job.currency,''),job.payment_period,
       job.company_size,job.hiring_count,job.hiring_end_at,COALESCE(job.country,''),COALESCE(job.location,''),
       (SELECT count(*)::int FROM professional.job_applications application WHERE application.job_id=job.id AND application.deleted_at IS NULL),
       job.created_at,job.updated_at,count(*) OVER ()
FROM professional.jobs job
JOIN identity.accounts account ON account.id=job.creator_id
JOIN LATERAL (SELECT item.* FROM professional.job_translations item WHERE item.job_id=job.id ORDER BY (item.locale=` + localePlaceholder + `) DESC,(item.locale='en') DESC,item.locale,item.id LIMIT 1) translation ON true
LEFT JOIN identity.account_profiles account_profile ON account_profile.account_id=account.id
LEFT JOIN professional.profiles profile ON profile.account_id=account.id AND profile.deleted_at IS NULL
LEFT JOIN professional.startups startup ON startup.id=job.startup_id AND startup.status='published' AND startup.deleted_at IS NULL
LEFT JOIN professional.job_categories category ON category.id=job.category_id AND category.active
LEFT JOIN LATERAL (SELECT item.title FROM professional.job_category_translations item WHERE item.category_id=category.id ORDER BY (item.locale=` + localePlaceholder + `) DESC,(item.locale='en') DESC,item.locale,item.id LIMIT 1) category_translation ON true
LEFT JOIN professional.job_employment_types employment ON employment.id=job.employment_type_id AND employment.active
LEFT JOIN LATERAL (SELECT item.title FROM professional.job_employment_type_translations item WHERE item.employment_type_id=employment.id ORDER BY (item.locale=` + localePlaceholder + `) DESC,(item.locale='en') DESC,item.locale,item.id LIMIT 1) employment_translation ON true
LEFT JOIN professional.job_experience_levels experience ON experience.id=job.experience_level_id AND experience.active
LEFT JOIN LATERAL (SELECT item.title FROM professional.job_experience_level_translations item WHERE item.experience_level_id=experience.id ORDER BY (item.locale=` + localePlaceholder + `) DESC,(item.locale='en') DESC,item.locale,item.id LIMIT 1) experience_translation ON true`
}

func (repository *PostgresRepository) scanJob(row pgx.Row) (Job, int, error) {
	var item Job
	var startupID, startupSlug, startupName, categoryID, categoryTitle, employmentID, employmentTitle, experienceID, experienceTitle string
	var hiringEnd *time.Time
	var createdAt, updatedAt time.Time
	var total int
	if err := row.Scan(&item.internalID, &item.Slug, &item.Title, &item.Summary, &item.Description, &item.ImportantNotes, &item.SEODescription,
		&item.Thumbnail, &item.Cover, &item.Icon, &item.Video, &item.Creator.PublicID, &item.Creator.DisplayName, &item.Creator.Avatar, &item.Creator.PortfolioSlug, &item.Creator.ProfessionalTitle,
		&startupID, &startupSlug, &startupName, &categoryID, &categoryTitle, &employmentID, &employmentTitle, &experienceID, &experienceTitle,
		&item.WorkArrangement, &item.Salary.Type, &item.Salary.FixedMinor, &item.Salary.MinMinor, &item.Salary.MaxMinor, &item.Salary.Currency, &item.Salary.Period,
		&item.CompanySize, &item.HiringCount, &hiringEnd, &item.Country, &item.Location, &item.Applications, &createdAt, &updatedAt, &total); err != nil {
		return Job{}, 0, fmt.Errorf("scan job: %w", err)
	}
	item.PublicID = item.internalID
	item.URL = repository.publicWebURL + "/jobs/" + url.PathEscape(item.Slug)
	item.Skills = []Skill{}
	item.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	item.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	if hiringEnd != nil {
		item.HiringEndAt = hiringEnd.UTC().Format(time.RFC3339)
		item.Expired = hiringEnd.Before(time.Now())
	}
	if startupID != "" {
		item.Startup = &StartupReference{PublicID: startupID, Slug: startupSlug, Name: startupName}
	}
	if categoryID != "" {
		item.Category = &NamedResource{PublicID: categoryID, Title: categoryTitle}
	}
	if employmentID != "" {
		item.EmploymentType = &NamedResource{PublicID: employmentID, Title: employmentTitle}
	}
	if experienceID != "" {
		item.Experience = &NamedResource{PublicID: experienceID, Title: experienceTitle}
	}
	return item, total, nil
}

func (repository *PostgresRepository) hydrateSkills(ctx context.Context, jobs []Job, locale string) error {
	if len(jobs) == 0 {
		return nil
	}
	ids := make([]string, 0, len(jobs))
	indexes := make(map[string]int, len(jobs))
	for index := range jobs {
		ids = append(ids, jobs[index].internalID)
		indexes[jobs[index].internalID] = index
	}
	rows, err := repository.pool.Query(ctx, `SELECT value.job_id::text,skill.id::text,skill.slug,COALESCE(translation.title,skill.slug),value.importance,value.target_level,value.weight
FROM professional.job_skills value JOIN professional.skills skill ON skill.id=value.skill_id AND skill.active
LEFT JOIN LATERAL (SELECT item.title FROM professional.skill_translations item WHERE item.skill_id=skill.id ORDER BY (item.locale=$2) DESC,(item.locale='en') DESC,item.locale,item.id LIMIT 1) translation ON true
WHERE value.job_id=ANY($1::uuid[]) ORDER BY value.job_id,(value.importance='required') DESC,value.weight DESC,translation.title`, ids, normalizeLocale(locale))
	if err != nil {
		return fmt.Errorf("query job skills: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var jobID string
		var skill Skill
		if err := rows.Scan(&jobID, &skill.PublicID, &skill.Slug, &skill.Title, &skill.Importance, &skill.TargetLevel, &skill.Weight); err != nil {
			return fmt.Errorf("scan job skill: %w", err)
		}
		if index, ok := indexes[jobID]; ok {
			jobs[index].Skills = append(jobs[index].Skills, skill)
		}
	}
	return rows.Err()
}

func buildWhere(query Query) (string, []any) {
	clauses := []string{"job.status='published'", "NOT job.is_private", "job.deleted_at IS NULL", "account.status='active'", "account.deleted_at IS NULL"}
	arguments := []any{}
	add := func(value any) string {
		arguments = append(arguments, value)
		return "$" + strconv.Itoa(len(arguments))
	}
	if query.Search != "" {
		placeholder := add("%" + escapeLike(query.Search) + "%")
		clauses = append(clauses, `(EXISTS (SELECT 1 FROM professional.job_translations search_translation WHERE search_translation.job_id=job.id AND (search_translation.title ILIKE `+placeholder+` ESCAPE '\' OR search_translation.summary ILIKE `+placeholder+` ESCAPE '\' OR search_translation.description ILIKE `+placeholder+` ESCAPE '\')) OR account.display_name ILIKE `+placeholder+` ESCAPE '\' OR startup.name ILIKE `+placeholder+` ESCAPE '\' OR EXISTS (SELECT 1 FROM professional.job_skills job_skill JOIN professional.skills skill ON skill.id=job_skill.skill_id LEFT JOIN professional.skill_translations skill_translation ON skill_translation.skill_id=skill.id WHERE job_skill.job_id=job.id AND (skill_translation.title ILIKE `+placeholder+` ESCAPE '\' OR skill.synonyms::text ILIKE `+placeholder+` ESCAPE '\')))`)
	}
	if query.Skill != "" {
		placeholder := add(query.Skill)
		clauses = append(clauses, `EXISTS (SELECT 1 FROM professional.job_skills job_skill JOIN professional.skills skill ON skill.id=job_skill.skill_id WHERE job_skill.job_id=job.id AND (skill.slug=`+placeholder+` OR skill.id::text=`+placeholder+`))`)
	}
	if query.Category != "" {
		placeholder := add(query.Category)
		clauses = append(clauses, `(category.id::text=`+placeholder+` OR EXISTS (SELECT 1 FROM professional.job_category_translations category_search WHERE category_search.category_id=category.id AND lower(category_search.title)=lower(`+placeholder+`)))`)
	}
	if query.WorkArrangement != "" {
		clauses = append(clauses, "job.work_arrangement="+add(query.WorkArrangement))
	}
	if query.PaymentType != "" {
		clauses = append(clauses, "job.payment_type="+add(query.PaymentType))
	}
	if query.Country != "" {
		clauses = append(clauses, "job.country="+add(strings.ToUpper(query.Country)))
	}
	return strings.Join(clauses, " AND "), arguments
}

func normalizeQuery(query Query) Query {
	query.Search = strings.TrimSpace(query.Search)
	query.Skill = strings.TrimSpace(query.Skill)
	query.Category = strings.TrimSpace(query.Category)
	query.WorkArrangement = strings.TrimSpace(query.WorkArrangement)
	query.PaymentType = strings.TrimSpace(query.PaymentType)
	query.Country = strings.TrimSpace(query.Country)
	query.Locale = normalizeLocale(query.Locale)
	if query.Sort != "title" && query.Sort != "salary" {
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
	last := 1
	if total > 0 {
		last = int(math.Ceil(float64(total) / float64(perPage)))
	}
	return PageMeta{CurrentPage: page, PerPage: perPage, Total: total, LastPage: last}
}
