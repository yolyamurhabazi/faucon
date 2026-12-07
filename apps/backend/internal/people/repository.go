package people

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct {
	pool         *pgxpool.Pool
	publicWebURL string
}

func NewPostgresRepository(pool *pgxpool.Pool, publicWebURL string) *PostgresRepository {
	return &PostgresRepository{pool: pool, publicWebURL: strings.TrimRight(publicWebURL, "/")}
}

func (repository *PostgresRepository) List(ctx context.Context, query Query) (Page, error) {
	query = normalizeQuery(query)
	where, arguments := buildWhere(query)
	order := "account.created_at DESC,account.id DESC"
	if query.Sort == "title" {
		order = "account.display_name,account.id"
	}
	offset := (query.Page - 1) * query.PerPage
	arguments = append(arguments, query.PerPage, offset)
	rows, err := repository.pool.Query(ctx, personSelect+" WHERE "+where+" ORDER BY "+order+" LIMIT $"+strconv.Itoa(len(arguments)-1)+" OFFSET $"+strconv.Itoa(len(arguments)), arguments...)
	if err != nil {
		return Page{}, fmt.Errorf("query public people: %w", err)
	}
	defer rows.Close()
	items := make([]Person, 0, query.PerPage)
	total := 0
	for rows.Next() {
		person, count, err := repository.scanPerson(rows)
		if err != nil {
			return Page{}, err
		}
		total = count
		items = append(items, person)
	}
	if err := rows.Err(); err != nil {
		return Page{}, fmt.Errorf("iterate public people: %w", err)
	}
	return Page{Items: items, Page: pagination(query.Page, query.PerPage, total)}, nil
}

func (repository *PostgresRepository) Find(ctx context.Context, identifier, locale, viewerID string) (Person, error) {
	query := normalizeQuery(Query{Locale: locale, ViewerID: viewerID})
	rows, err := repository.pool.Query(ctx, personSelect+` WHERE (account.id::text=$1 OR account.username::text=$1)
AND role.code IN ('teacher','organization') AND account.status='active' AND account.deleted_at IS NULL
AND (NOT account.banned OR account.banned_from IS NOT NULL AND account.banned_from>CURRENT_TIMESTAMP OR account.banned_until IS NOT NULL AND account.banned_until<=CURRENT_TIMESTAMP)
AND ($2::text='' OR NOT EXISTS (SELECT 1 FROM professional.blocks block WHERE
    (block.blocker_id=NULLIF($2,'')::uuid AND block.blocked_id=account.id) OR
    (block.blocked_id=NULLIF($2,'')::uuid AND block.blocker_id=account.id)))`, identifier, query.ViewerID)
	if err != nil {
		return Person{}, fmt.Errorf("query public person: %w", err)
	}
	defer rows.Close()
	if !rows.Next() {
		return Person{}, ErrNotFound
	}
	person, _, err := repository.scanPerson(rows)
	if err != nil {
		return Person{}, err
	}
	person.Courses, err = repository.listCourses(ctx, person.internalID, person.Role, query.Locale)
	if err != nil {
		return Person{}, err
	}
	return person, nil
}

const personSelect = `
SELECT account.id::text,COALESCE(account.username::text,''),account.display_name,role.code::text,
       COALESCE(profile.bio,''),COALESCE(profile.headline,''),COALESCE(profile.about,''),
       COALESCE(profile.avatar_path,''),COALESCE(profile.cover_path,''),account.contact_verified,
       (SELECT count(*)::int FROM learning.courses course WHERE course.deleted_at IS NULL AND course.status='active' AND NOT course.is_private AND NOT course.only_for_students
          AND (course.teacher_id=account.id OR course.creator_id=account.id OR role.code='organization' AND EXISTS(
              SELECT 1 FROM identity.accounts member JOIN identity.account_roles member_role ON member_role.account_id=member.id
              JOIN identity.roles member_role_value ON member_role_value.id=member_role.role_id AND member_role_value.code='teacher'
              WHERE member.id=course.teacher_id AND member.organization_legacy_id=account.legacy_id))),
	       (SELECT count(DISTINCT enrollment.account_id)::int FROM learning.enrollments enrollment JOIN learning.courses course ON course.id=enrollment.course_id
	          WHERE enrollment.status IN ('active','completed') AND enrollment.revoked_at IS NULL AND (enrollment.access_expires_at IS NULL OR enrollment.access_expires_at>CURRENT_TIMESTAMP) AND course.deleted_at IS NULL AND course.status='active'
          AND (course.teacher_id=account.id OR course.creator_id=account.id OR role.code='organization' AND EXISTS(
              SELECT 1 FROM identity.accounts member WHERE member.id=course.teacher_id AND member.organization_legacy_id=account.legacy_id))),
       CASE WHEN role.code='organization' THEN (SELECT count(DISTINCT member.id)::int FROM identity.accounts member
          JOIN identity.account_roles member_assignment ON member_assignment.account_id=member.id JOIN identity.roles member_role ON member_role.id=member_assignment.role_id AND member_role.code='teacher'
          WHERE member.organization_legacy_id=account.legacy_id AND member.status='active' AND member.deleted_at IS NULL) ELSE 0 END,
       (SELECT count(*)::int FROM commerce.products product WHERE product.creator_account_id=account.id AND product.deleted_at IS NULL AND product.status='active' AND product.published_at IS NOT NULL AND product.ordering_enabled),
       account.created_at,account.updated_at,count(*) OVER ()
FROM identity.accounts account
JOIN identity.account_roles assignment ON assignment.account_id=account.id AND assignment.is_primary
JOIN identity.roles role ON role.id=assignment.role_id
LEFT JOIN identity.account_profiles profile ON profile.account_id=account.id`

func (repository *PostgresRepository) scanPerson(row pgx.Row) (Person, int, error) {
	var person Person
	var createdAt, updatedAt time.Time
	var total int
	if err := row.Scan(&person.internalID, &person.Username, &person.DisplayName, &person.Role,
		&person.Bio, &person.Headline, &person.About, &person.Avatar, &person.Cover, &person.ContactVerified,
		&person.Metrics.Courses, &person.Metrics.Students, &person.Metrics.Instructors, &person.Metrics.Products,
		&createdAt, &updatedAt, &total); err != nil {
		return Person{}, 0, fmt.Errorf("scan public person: %w", err)
	}
	person.PublicID = person.internalID
	person.URL = repository.publicWebURL + "/users/" + url.PathEscape(person.Username) + "/profile"
	person.Courses = []Course{}
	person.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	person.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	return person, total, nil
}

func (repository *PostgresRepository) listCourses(ctx context.Context, accountID, role, locale string) ([]Course, error) {
	rows, err := repository.pool.Query(ctx, `
SELECT course.id::text,course.slug,COALESCE(translation.title,''),COALESCE(translation.summary,''),COALESCE(course.thumbnail,'')
FROM learning.courses course
LEFT JOIN LATERAL (SELECT value.title,value.summary FROM learning.course_translations value WHERE value.course_id=course.id
    ORDER BY (value.locale=$3) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
JOIN identity.accounts owner ON owner.id=$1::uuid
WHERE course.deleted_at IS NULL AND course.status='active' AND NOT course.is_private AND NOT course.only_for_students
AND (course.teacher_id=$1::uuid OR course.creator_id=$1::uuid OR $2='organization' AND EXISTS(
    SELECT 1 FROM identity.accounts member WHERE member.id=course.teacher_id AND member.organization_legacy_id=owner.legacy_id))
ORDER BY course.updated_at DESC,course.id DESC LIMIT 6`, accountID, role, normalizeLocale(locale))
	if err != nil {
		return nil, fmt.Errorf("query public person courses: %w", err)
	}
	defer rows.Close()
	items := []Course{}
	for rows.Next() {
		var item Course
		if err := rows.Scan(&item.PublicID, &item.Slug, &item.Title, &item.Summary, &item.Image); err != nil {
			return nil, fmt.Errorf("scan public person course: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func buildWhere(query Query) (string, []any) {
	arguments := []any{query.Role, query.ViewerID}
	clauses := []string{`role.code=$1`, `account.status='active'`, `account.deleted_at IS NULL`, `(NOT account.banned OR account.banned_from IS NOT NULL AND account.banned_from>CURRENT_TIMESTAMP OR account.banned_until IS NOT NULL AND account.banned_until<=CURRENT_TIMESTAMP)`, `($2::text='' OR NOT EXISTS (SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=NULLIF($2,'')::uuid AND block.blocked_id=account.id) OR (block.blocked_id=NULLIF($2,'')::uuid AND block.blocker_id=account.id)))`}
	add := func(value any) string {
		arguments = append(arguments, value)
		return "$" + strconv.Itoa(len(arguments))
	}
	if query.Search != "" {
		placeholder := add("%" + escapeLike(query.Search) + "%")
		clauses = append(clauses, `(account.display_name ILIKE `+placeholder+` ESCAPE '\' OR account.username::text ILIKE `+placeholder+` ESCAPE '\' OR COALESCE(profile.bio,'') ILIKE `+placeholder+` ESCAPE '\' OR COALESCE(profile.headline,'') ILIKE `+placeholder+` ESCAPE '\' OR COALESCE(profile.about,'') ILIKE `+placeholder+` ESCAPE '\' OR EXISTS (SELECT 1 FROM learning.courses course JOIN learning.course_translations translation ON translation.course_id=course.id WHERE course.teacher_id=account.id AND course.status='active' AND course.deleted_at IS NULL AND (translation.title ILIKE `+placeholder+` ESCAPE '\' OR translation.summary ILIKE `+placeholder+` ESCAPE '\')))`)
	}
	if query.Category != "" {
		placeholder := add(query.Category)
		clauses = append(clauses, `EXISTS (SELECT 1 FROM learning.courses filtered_course
			JOIN learning.categories filtered_category ON filtered_category.id=filtered_course.category_id
			WHERE filtered_course.deleted_at IS NULL AND filtered_course.status='active'
			AND NOT filtered_course.is_private AND NOT filtered_course.only_for_students
			AND (filtered_course.teacher_id=account.id OR filtered_course.creator_id=account.id)
			AND (filtered_category.id::text=`+placeholder+` OR filtered_category.legacy_id::text=`+placeholder+` OR filtered_category.slug=`+placeholder+`))`)
	}
	addRegionFilter := func(regionType, profileColumn, value string) {
		if value == "" {
			return
		}
		placeholder := add(value)
		clauses = append(clauses, `EXISTS (SELECT 1 FROM platform.regions filtered_region
			WHERE filtered_region.region_type='`+regionType+`' AND filtered_region.legacy_id=`+profileColumn+
			` AND (filtered_region.id::text=`+placeholder+` OR filtered_region.legacy_id::text=`+placeholder+`))`)
	}
	addRegionFilter("country", "profile.country_legacy_id", query.Country)
	addRegionFilter("province", "profile.province_legacy_id", query.Province)
	addRegionFilter("city", "profile.city_legacy_id", query.City)
	addRegionFilter("district", "profile.district_legacy_id", query.District)
	if query.MeetingType != "" && query.MeetingType != "all" || query.Population != "" && query.Population != "all" || query.Day != "" || query.MinTime != "" || query.MaxTime != "" {
		availability := []string{"availability.creator_id=account.id", "NOT availability.disabled"}
		if query.MeetingType == "online" {
			availability = append(availability, "slot.meeting_type IN ('all','online')")
		}
		if query.MeetingType == "in_person" {
			availability = append(availability, "availability.in_person", "slot.meeting_type IN ('all','in_person')")
		}
		if query.Population == "group" {
			availability = append(availability, "availability.group_meeting")
		}
		if query.Day != "" {
			availability = append(availability, "slot.day_label="+add(query.Day))
		}
		if query.MinTime != "" {
			availability = append(availability, "slot.starts_at IS NOT NULL", "slot.starts_at>="+add(query.MinTime)+"::time")
		}
		if query.MaxTime != "" {
			availability = append(availability, "slot.ends_at IS NOT NULL", "slot.ends_at<="+add(query.MaxTime)+"::time")
		}
		clauses = append(clauses, `EXISTS (SELECT 1 FROM learning.instructor_meetings availability
			JOIN learning.instructor_meeting_times slot ON slot.meeting_id=availability.id WHERE `+strings.Join(availability, " AND ")+`)`)
	}
	if query.Verified {
		clauses = append(clauses, "account.contact_verified")
	}
	if query.WithCourses {
		clauses = append(clauses, `EXISTS (SELECT 1 FROM learning.courses course WHERE course.deleted_at IS NULL AND course.status='active' AND NOT course.is_private AND NOT course.only_for_students AND (course.teacher_id=account.id OR course.creator_id=account.id))`)
	}
	return strings.Join(clauses, " AND "), arguments
}

func normalizeQuery(query Query) Query {
	query.Role = strings.ToLower(strings.TrimSpace(query.Role))
	query.Search = strings.TrimSpace(query.Search)
	query.Category = strings.TrimSpace(query.Category)
	query.Country = strings.TrimSpace(query.Country)
	query.Province = strings.TrimSpace(query.Province)
	query.City = strings.TrimSpace(query.City)
	query.District = strings.TrimSpace(query.District)
	query.MeetingType = strings.ToLower(strings.TrimSpace(query.MeetingType))
	query.Population = strings.ToLower(strings.TrimSpace(query.Population))
	query.Day = strings.ToLower(strings.TrimSpace(query.Day))
	query.MinTime = strings.TrimSpace(query.MinTime)
	query.MaxTime = strings.TrimSpace(query.MaxTime)
	query.Locale = normalizeLocale(query.Locale)
	query.ViewerID = strings.TrimSpace(query.ViewerID)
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
