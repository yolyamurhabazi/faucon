package professional

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("professional profile not found")

type PostgresRepository struct {
	pool         *pgxpool.Pool
	publicWebURL string
}

func NewPostgresRepository(pool *pgxpool.Pool, publicWebURL string) *PostgresRepository {
	return &PostgresRepository{pool: pool, publicWebURL: strings.TrimRight(publicWebURL, "/")}
}

func (repository *PostgresRepository) List(ctx context.Context, query DirectoryQuery) (DirectoryPage, error) {
	query = normalizeQuery(query)
	where, arguments := buildWhere(query)
	order := "profile.updated_at DESC, profile.id DESC"
	if query.Sort == "title" {
		order = "account.display_name, profile.id"
	}
	offset := (query.Page - 1) * query.PerPage
	arguments = append(arguments, query.PerPage, offset)
	limitPlaceholder := "$" + strconv.Itoa(len(arguments)-1)
	offsetPlaceholder := "$" + strconv.Itoa(len(arguments))

	rows, err := repository.pool.Query(ctx, `
SELECT profile.id::text, profile.account_id::text, profile.slug,
       account.display_name, COALESCE(account_profile.avatar_path,''),
       COALESCE(profile.professional_title,''), COALESCE(profile.summary,''),
       profile.availability, COALESCE(profile.location,''),
       COALESCE(profile.preferred_work_arrangement,''),
       COALESCE(profile.preferred_currency,''), account.contact_verified,
       COALESCE(skill_counts.total,0), COALESCE(evidence_counts.total,0),
       COALESCE(certificate_counts.total,0), COALESCE(publication_counts.total,0),
       count(*) OVER ()
FROM professional.profiles profile
JOIN identity.accounts account ON account.id=profile.account_id
LEFT JOIN identity.account_profiles account_profile ON account_profile.account_id=account.id
LEFT JOIN LATERAL (SELECT count(*)::int total FROM professional.user_skills value WHERE value.account_id=profile.account_id AND value.is_visible) skill_counts ON true
LEFT JOIN LATERAL (SELECT count(*)::int total FROM professional.skill_evidences value WHERE value.account_id=profile.account_id AND value.verified_at IS NOT NULL) evidence_counts ON true
LEFT JOIN LATERAL (SELECT count(*)::int total FROM learning.certificates value WHERE value.account_id=profile.account_id AND value.status='active') certificate_counts ON true
LEFT JOIN LATERAL (SELECT count(*)::int total FROM research.records value WHERE value.owner_id=profile.account_id AND value.deleted_at IS NULL AND value.status='published' AND value.published_at IS NOT NULL) publication_counts ON true
WHERE `+where+`
ORDER BY `+order+`
	LIMIT `+limitPlaceholder+` OFFSET `+offsetPlaceholder, arguments...)
	if err != nil {
		return DirectoryPage{}, fmt.Errorf("query professional directory: %w", err)
	}
	defer rows.Close()
	profiles := make([]Profile, 0, query.PerPage)
	total := 0
	for rows.Next() {
		var profile Profile
		if err := rows.Scan(&profile.PublicID, &profile.AccountPublicID, &profile.Slug, &profile.DisplayName, &profile.Avatar,
			&profile.ProfessionalTitle, &profile.Summary, &profile.Availability, &profile.Location,
			&profile.PreferredArrangement, &profile.PreferredCurrency, &profile.ContactVerified,
			&profile.Metrics.VisibleSkills, &profile.Metrics.VerifiedEvidence, &profile.Metrics.Certificates,
			&profile.Metrics.Publications, &total); err != nil {
			return DirectoryPage{}, fmt.Errorf("scan professional profile: %w", err)
		}
		profile.accountID = profile.AccountPublicID
		profile.URL = repository.portfolioURL(profile.Slug)
		profile.Skills = []Skill{}
		profiles = append(profiles, profile)
	}
	if err := rows.Err(); err != nil {
		return DirectoryPage{}, fmt.Errorf("iterate professional directory: %w", err)
	}
	if err := repository.hydrateSkills(ctx, profiles, query.Locale); err != nil {
		return DirectoryPage{}, err
	}
	lastPage := 1
	if total > 0 {
		lastPage = int(math.Ceil(float64(total) / float64(query.PerPage)))
	}
	return DirectoryPage{Items: profiles, Page: PageMeta{CurrentPage: query.Page, PerPage: query.PerPage, Total: total, LastPage: lastPage}}, nil
}

func (repository *PostgresRepository) FindPublic(ctx context.Context, identifier, locale string) (Profile, error) {
	locale = normalizeLocale(locale)
	page, err := repository.findOne(ctx, identifier, locale)
	if err != nil {
		return Profile{}, err
	}
	profiles := []Profile{page}
	if err := repository.hydrateSkills(ctx, profiles, locale); err != nil {
		return Profile{}, err
	}
	return profiles[0], nil
}

func (repository *PostgresRepository) findOne(ctx context.Context, identifier, _ string) (Profile, error) {
	var profile Profile
	err := repository.pool.QueryRow(ctx, `
SELECT profile.id::text, profile.account_id::text, profile.slug,
       account.display_name, COALESCE(account_profile.avatar_path,''),
       COALESCE(profile.professional_title,''), COALESCE(profile.summary,''),
       profile.availability, COALESCE(profile.location,''),
       COALESCE(profile.preferred_work_arrangement,''), COALESCE(profile.preferred_currency,''),
       account.contact_verified,
       (SELECT count(*)::int FROM professional.user_skills value WHERE value.account_id=profile.account_id AND value.is_visible),
       (SELECT count(*)::int FROM professional.skill_evidences value WHERE value.account_id=profile.account_id AND value.verified_at IS NOT NULL),
       (SELECT count(*)::int FROM learning.certificates value WHERE value.account_id=profile.account_id AND value.status='active'),
       (SELECT count(*)::int FROM research.records value WHERE value.owner_id=profile.account_id AND value.deleted_at IS NULL AND value.status='published' AND value.published_at IS NOT NULL)
FROM professional.profiles profile
JOIN identity.accounts account ON account.id=profile.account_id
LEFT JOIN identity.account_profiles account_profile ON account_profile.account_id=account.id
WHERE (profile.id::text=$1 OR profile.slug=$1) AND profile.is_public AND profile.deleted_at IS NULL
  AND account.status='active' AND account.deleted_at IS NULL`, identifier).Scan(
		&profile.PublicID, &profile.AccountPublicID, &profile.Slug, &profile.DisplayName, &profile.Avatar,
		&profile.ProfessionalTitle, &profile.Summary, &profile.Availability, &profile.Location,
		&profile.PreferredArrangement, &profile.PreferredCurrency, &profile.ContactVerified,
		&profile.Metrics.VisibleSkills, &profile.Metrics.VerifiedEvidence, &profile.Metrics.Certificates, &profile.Metrics.Publications,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Profile{}, ErrNotFound
	}
	if err != nil {
		return Profile{}, fmt.Errorf("query professional profile: %w", err)
	}
	profile.accountID = profile.AccountPublicID
	profile.URL = repository.portfolioURL(profile.Slug)
	profile.Skills = []Skill{}
	return profile, nil
}

func (repository *PostgresRepository) hydrateSkills(ctx context.Context, profiles []Profile, locale string) error {
	if len(profiles) == 0 {
		return nil
	}
	accountIDs := make([]string, 0, len(profiles))
	byAccount := make(map[string]int, len(profiles))
	for index := range profiles {
		accountIDs = append(accountIDs, profiles[index].accountID)
		byAccount[profiles[index].accountID] = index
	}
	rows, err := repository.pool.Query(ctx, `
SELECT value.account_id::text, skill.id::text, skill.slug,
       COALESCE(translation.title,skill.slug), COALESCE(category_translation.title,''),
       value.level, value.progress, value.status,
       (SELECT count(*)::int FROM professional.skill_evidences evidence WHERE evidence.account_id=value.account_id AND evidence.skill_id=value.skill_id),
       EXISTS (SELECT 1 FROM professional.skill_evidences evidence WHERE evidence.account_id=value.account_id AND evidence.skill_id=value.skill_id AND evidence.verified_at IS NOT NULL)
FROM professional.user_skills value
JOIN professional.skills skill ON skill.id=value.skill_id AND skill.active
LEFT JOIN LATERAL (
    SELECT item.title FROM professional.skill_translations item WHERE item.skill_id=skill.id
    ORDER BY (item.locale=$2) DESC,(item.locale='en') DESC,item.locale,item.id LIMIT 1
) translation ON true
LEFT JOIN professional.skill_categories category ON category.id=skill.category_id
LEFT JOIN LATERAL (
    SELECT item.title FROM professional.skill_category_translations item WHERE item.category_id=category.id
    ORDER BY (item.locale=$2) DESC,(item.locale='en') DESC,item.locale,item.id LIMIT 1
) category_translation ON true
WHERE value.account_id=ANY($1::uuid[]) AND value.is_visible
ORDER BY value.account_id,value.level DESC,value.progress DESC,translation.title,skill.slug`, accountIDs, normalizeLocale(locale))
	if err != nil {
		return fmt.Errorf("query visible professional skills: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var accountID string
		var skill Skill
		if err := rows.Scan(&accountID, &skill.PublicID, &skill.Slug, &skill.Title, &skill.Category, &skill.Level, &skill.Progress, &skill.Status, &skill.EvidenceCount, &skill.Verified); err != nil {
			return fmt.Errorf("scan professional skill: %w", err)
		}
		if index, ok := byAccount[accountID]; ok {
			profiles[index].Skills = append(profiles[index].Skills, skill)
		}
	}
	return rows.Err()
}

func buildWhere(query DirectoryQuery) (string, []any) {
	clauses := []string{"profile.is_public", "profile.deleted_at IS NULL", "account.status='active'", "account.deleted_at IS NULL"}
	arguments := []any{}
	add := func(value any) string {
		arguments = append(arguments, value)
		return "$" + strconv.Itoa(len(arguments))
	}
	if query.FreelancersOnly {
		clauses = append(clauses, "profile.availability IN ('open_to_freelance','open_to_both')")
	}
	if query.Search != "" {
		placeholder := add("%" + escapeLike(query.Search) + "%")
		clauses = append(clauses, `(account.display_name ILIKE `+placeholder+` ESCAPE '\' OR profile.professional_title ILIKE `+placeholder+` ESCAPE '\' OR profile.summary ILIKE `+placeholder+` ESCAPE '\' OR profile.location ILIKE `+placeholder+` ESCAPE '\' OR EXISTS (SELECT 1 FROM professional.user_skills user_skill JOIN professional.skills skill ON skill.id=user_skill.skill_id LEFT JOIN professional.skill_translations translation ON translation.skill_id=skill.id WHERE user_skill.account_id=profile.account_id AND user_skill.is_visible AND (translation.title ILIKE `+placeholder+` ESCAPE '\' OR skill.synonyms::text ILIKE `+placeholder+` ESCAPE '\')))`)
	}
	if query.Skill != "" {
		placeholder := add(query.Skill)
		clauses = append(clauses, `EXISTS (SELECT 1 FROM professional.user_skills user_skill JOIN professional.skills skill ON skill.id=user_skill.skill_id WHERE user_skill.account_id=profile.account_id AND user_skill.is_visible AND (skill.slug=`+placeholder+` OR skill.id::text=`+placeholder+`))`)
	}
	if query.Availability != "" {
		clauses = append(clauses, "profile.availability="+add(query.Availability))
	}
	if query.Location != "" {
		clauses = append(clauses, `profile.location ILIKE `+add("%"+escapeLike(query.Location)+"%")+` ESCAPE '\'`)
	}
	if query.WorkArrangement != "" {
		clauses = append(clauses, "profile.preferred_work_arrangement="+add(query.WorkArrangement))
	}
	return strings.Join(clauses, " AND "), arguments
}

func normalizeQuery(query DirectoryQuery) DirectoryQuery {
	query.Search = strings.TrimSpace(query.Search)
	query.Skill = strings.TrimSpace(query.Skill)
	query.Availability = strings.TrimSpace(query.Availability)
	query.Location = strings.TrimSpace(query.Location)
	query.WorkArrangement = strings.TrimSpace(query.WorkArrangement)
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

func (repository *PostgresRepository) portfolioURL(slug string) string {
	return repository.publicWebURL + "/portfolio/" + url.PathEscape(slug)
}
