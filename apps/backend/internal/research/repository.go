package research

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

var ErrNotFound = errors.New("research record not found")

type PostgresRepository struct {
	pool                *pgxpool.Pool
	publicWebURL        string
	allowUnscannedFiles bool
}

func (repository *PostgresRepository) ConfigureFilePolicy(requireAntivirus bool) *PostgresRepository {
	repository.allowUnscannedFiles = !requireAntivirus
	return repository
}

func NewPostgresRepository(pool *pgxpool.Pool, publicWebURL string) *PostgresRepository {
	return &PostgresRepository{
		pool:         pool,
		publicWebURL: strings.TrimRight(publicWebURL, "/"),
	}
}

func (repository *PostgresRepository) List(ctx context.Context, query CatalogQuery) (CatalogPage, error) {
	query = normalizeCatalogQuery(query)
	where, arguments := buildCatalogWhere(query, []any{query.Locale})
	countArguments := append([]any(nil), arguments...)
	translation := localizedTranslationSQL("r.id", "$1")
	order := catalogOrder(query, translation, &arguments)
	offset := (query.Page - 1) * query.PerPage
	arguments = append(arguments, query.PerPage, offset)
	limitPlaceholder := "$" + strconv.Itoa(len(arguments)-1)
	offsetPlaceholder := "$" + strconv.Itoa(len(arguments))

	statement := `
SELECT
    r.id::text,
    r.slug,
    r.type,
    r.language,
    r.status,
    r.publication_claim,
    r.access_level,
    COALESCE(r.license_code, ''),
    COALESCE(r.license_url, ''),
    COALESCE(to_char(r.publication_date, 'YYYY-MM-DD'), ''),
    r.published_at,
    COALESCE(r.journal_title, ''),
    COALESCE(r.volume, ''),
    COALESCE(r.issue, ''),
    COALESCE(r.page_range, ''),
    COALESCE(r.publisher, ''),
    COALESCE(r.institution, ''),
    COALESCE(r.degree, ''),
    COALESCE(r.conference_name, ''),
    COALESCE(r.country, ''),
    COALESCE(r.external_url, ''),
    COALESCE(tr.title, ''),
    COALESCE(tr.abstract, ''),
    COALESCE(views.total, 0),
    COALESCE(downloads.total, 0),
    COALESCE(comment_counts.total, 0),
    COALESCE(reaction_counts.total, 0),
    COALESCE(bookmark_counts.total, 0),
    COALESCE(reference_counts.total, 0),
    count(*) OVER ()
FROM research.records r
LEFT JOIN LATERAL (` + translation + `) tr ON true
LEFT JOIN LATERAL (
    SELECT count(*)::bigint AS total
    FROM research.metric_events event
    WHERE event.record_id = r.id AND event.event_type = 'view'
) views ON true
LEFT JOIN LATERAL (
    SELECT count(*)::bigint AS total
    FROM research.metric_events event
    WHERE event.record_id = r.id AND event.event_type = 'download'
) downloads ON true
LEFT JOIN LATERAL (
    SELECT count(*)::bigint AS total
    FROM research.comments comment
    WHERE comment.record_id = r.id
      AND comment.status = 'published'
      AND comment.deleted_at IS NULL
) comment_counts ON true
LEFT JOIN LATERAL (
    SELECT count(*)::bigint AS total
    FROM research.reactions reaction
    WHERE reaction.record_id = r.id
) reaction_counts ON true
LEFT JOIN LATERAL (
    SELECT count(*)::bigint AS total
    FROM research.bookmarks bookmark
    WHERE bookmark.record_id = r.id
) bookmark_counts ON true
LEFT JOIN LATERAL (
    SELECT count(*)::bigint AS total
    FROM research.bibliographic_references reference
    WHERE reference.record_id = r.id
) reference_counts ON true
WHERE ` + where + `
ORDER BY ` + order + `
LIMIT ` + limitPlaceholder + ` OFFSET ` + offsetPlaceholder

	rows, err := repository.pool.Query(ctx, statement, arguments...)
	if err != nil {
		return CatalogPage{}, fmt.Errorf("query Research catalogue: %w", err)
	}
	defer rows.Close()

	records := make([]Record, 0, query.PerPage)
	var total int
	for rows.Next() {
		record, rowTotal, err := scanRecordSummary(rows, repository.publicWebURL)
		if err != nil {
			return CatalogPage{}, err
		}
		total = rowTotal
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return CatalogPage{}, fmt.Errorf("iterate Research catalogue: %w", err)
	}
	if len(records) == 0 && query.Page > 1 {
		countStatement := `SELECT count(*)::int FROM research.records r WHERE ` + where + ` AND $1::text IS NOT NULL`
		if err := repository.pool.QueryRow(ctx, countStatement, countArguments...).Scan(&total); err != nil {
			return CatalogPage{}, fmt.Errorf("count Research catalogue: %w", err)
		}
	}

	if err := repository.hydrateCollections(ctx, records, query.Locale); err != nil {
		return CatalogPage{}, err
	}

	lastPage := 1
	if total > 0 {
		lastPage = int(math.Ceil(float64(total) / float64(query.PerPage)))
	}
	return CatalogPage{
		Items: records,
		Page: PageMeta{
			CurrentPage: query.Page,
			PerPage:     query.PerPage,
			Total:       total,
			LastPage:    lastPage,
		},
	}, nil
}

func (repository *PostgresRepository) FindPublic(ctx context.Context, publicID string, locale string) (Record, error) {
	return repository.findPublic(ctx, publicID, locale, "")
}

func (repository *PostgresRepository) FindAuthor(ctx context.Context, publicID string) (Contributor, error) {
	rows, err := repository.pool.Query(ctx, `
SELECT contributor.id::text, contributor.display_name,
       COALESCE(contributor.given_name, ''), COALESCE(contributor.family_name, ''),
       contributor.role, COALESCE(contributor.orcid, ''), contributor.orcid_verified,
       contributor.is_corresponding,
       COALESCE(affiliation.name, ''), COALESCE(affiliation.department, ''),
       COALESCE(affiliation.country, ''), COALESCE(affiliation.ror_id, '')
FROM research.contributors contributor
JOIN research.records record ON record.id = contributor.record_id
LEFT JOIN research.affiliations affiliation ON affiliation.contributor_id = contributor.id
WHERE contributor.id = $1::uuid
  AND record.deleted_at IS NULL
  AND record.status IN ('published', 'withdrawn', 'retracted')
  AND record.published_at IS NOT NULL
ORDER BY affiliation.id`, publicID)
	if err != nil {
		return Contributor{}, fmt.Errorf("query Research author: %w", err)
	}
	defer rows.Close()

	var contributor Contributor
	found := false
	for rows.Next() {
		var name, department, country, rorID string
		var current Contributor
		if err := rows.Scan(
			&current.PublicID, &current.DisplayName, &current.GivenName, &current.FamilyName,
			&current.Role, &current.ORCID, &current.ORCIDVerified, &current.IsCorresponding,
			&name, &department, &country, &rorID,
		); err != nil {
			return Contributor{}, fmt.Errorf("scan Research author: %w", err)
		}
		if !found {
			contributor = current
			contributor.Affiliations = []Affiliation{}
			found = true
		}
		if name != "" {
			contributor.Affiliations = append(contributor.Affiliations, Affiliation{
				Name: name, Department: department, Country: country, RORID: rorID,
			})
		}
	}
	if err := rows.Err(); err != nil {
		return Contributor{}, fmt.Errorf("iterate Research author: %w", err)
	}
	if !found {
		return Contributor{}, ErrNotFound
	}
	return contributor, nil
}

func (repository *PostgresRepository) FindPublicForViewer(ctx context.Context, publicID string, locale string, viewerID string) (Record, error) {
	return repository.findPublic(ctx, publicID, locale, strings.TrimSpace(viewerID))
}

func (repository *PostgresRepository) findPublic(ctx context.Context, publicID string, locale string, viewerID string) (Record, error) {
	locale = normalizeLocale(locale)
	translation := localizedTranslationSQL("r.id", "$2")
	statement := `
SELECT
    r.id::text,
    r.slug,
    r.type,
    r.language,
    r.status,
    r.publication_claim,
    r.access_level,
    COALESCE(r.license_code, ''),
    COALESCE(r.license_url, ''),
    COALESCE(to_char(r.publication_date, 'YYYY-MM-DD'), ''),
    r.published_at,
    COALESCE(r.journal_title, ''),
    COALESCE(r.volume, ''),
    COALESCE(r.issue, ''),
    COALESCE(r.page_range, ''),
    COALESCE(r.publisher, ''),
    COALESCE(r.institution, ''),
    COALESCE(r.degree, ''),
    COALESCE(r.conference_name, ''),
    COALESCE(r.country, ''),
    COALESCE(r.external_url, ''),
    COALESCE(tr.title, ''),
    COALESCE(tr.abstract, ''),
    COALESCE(tr.description, ''),
    COALESCE(tr.methodology, ''),
    COALESCE(tr.results, ''),
    COALESCE(tr.limitations, ''),
    COALESCE(tr.context, ''),
    COALESCE(views.total, 0),
    COALESCE(downloads.total, 0),
    COALESCE(comment_counts.total, 0),
    COALESCE(reaction_counts.total, 0),
    COALESCE(bookmark_counts.total, 0),
    COALESCE(reference_counts.total, 0)
FROM research.records r
LEFT JOIN LATERAL (` + translation + `) tr ON true
LEFT JOIN LATERAL (
    SELECT count(*)::bigint AS total
    FROM research.metric_events event
    WHERE event.record_id = r.id AND event.event_type = 'view'
) views ON true
LEFT JOIN LATERAL (
    SELECT count(*)::bigint AS total
    FROM research.metric_events event
    WHERE event.record_id = r.id AND event.event_type = 'download'
) downloads ON true
LEFT JOIN LATERAL (
    SELECT count(*)::bigint AS total
    FROM research.comments comment
    WHERE comment.record_id = r.id
      AND comment.status = 'published'
      AND comment.deleted_at IS NULL
) comment_counts ON true
LEFT JOIN LATERAL (
    SELECT count(*)::bigint AS total
    FROM research.reactions reaction
    WHERE reaction.record_id = r.id
) reaction_counts ON true
LEFT JOIN LATERAL (
    SELECT count(*)::bigint AS total
    FROM research.bookmarks bookmark
    WHERE bookmark.record_id = r.id
) bookmark_counts ON true
LEFT JOIN LATERAL (
    SELECT count(*)::bigint AS total
    FROM research.bibliographic_references reference
    WHERE reference.record_id = r.id
) reference_counts ON true
WHERE r.id = $1::uuid
  AND r.deleted_at IS NULL
  AND r.status IN ('published', 'withdrawn', 'retracted')
  AND r.published_at IS NOT NULL
  AND ($3::text = '' OR NOT EXISTS (
      SELECT 1 FROM professional.blocks block
      WHERE (block.blocker_id = NULLIF($3::text, '')::uuid AND block.blocked_id = r.owner_id)
         OR (block.blocked_id = NULLIF($3::text, '')::uuid AND block.blocker_id = r.owner_id)
  ))`

	var record Record
	var publishedAt *time.Time
	err := repository.pool.QueryRow(ctx, statement, publicID, locale, viewerID).Scan(
		&record.PublicID, &record.Slug, &record.Type, &record.Language,
		&record.Status, &record.PublicationClaim, &record.AccessLevel,
		&record.License.Code, &record.License.URL, &record.PublicationDate,
		&publishedAt, &record.Journal.Title, &record.Journal.Volume,
		&record.Journal.Issue, &record.Journal.Pages, &record.Publisher,
		&record.Institution, &record.Degree, &record.ConferenceName,
		&record.Country, &record.ExternalURL, &record.Title, &record.Abstract,
		&record.Description, &record.Methodology, &record.Results,
		&record.Limitations, &record.Context, &record.Metrics.Views,
		&record.Metrics.Downloads, &record.Metrics.Comments,
		&record.Metrics.Reactions, &record.Metrics.Bookmarks,
		&record.Metrics.References,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Record{}, ErrNotFound
	}
	if err != nil {
		return Record{}, fmt.Errorf("query Research record: %w", err)
	}
	record.PublishedAt = publishedAt
	record.URL = repository.canonicalURL(record.PublicID, record.Slug)
	record.Subjects = []Subject{}
	record.Keywords = []string{}
	record.Contributors = []Contributor{}
	record.Identifiers = []Identifier{}

	records := []Record{record}
	if err := repository.hydrateCollections(ctx, records, locale); err != nil {
		return Record{}, err
	}
	record = records[0]

	files, err := repository.files(ctx, record.PublicID)
	if err != nil {
		return Record{}, err
	}
	references, err := repository.references(ctx, record.PublicID)
	if err != nil {
		return Record{}, err
	}
	record.Files = files
	record.References = references
	comments, err := repository.comments(ctx, record.PublicID, viewerID)
	if err != nil {
		return Record{}, err
	}
	record.Comments = comments
	if viewerID != "" {
		if err := repository.hydrateViewerState(ctx, &record, viewerID); err != nil {
			return Record{}, err
		}
	}
	return record, nil
}

func (repository *PostgresRepository) ListOAI(ctx context.Context, query OAIQuery) ([]OAIRecord, error) {
	query.Locale = normalizeLocale(query.Locale)
	if query.Limit < 1 || query.Limit > 100 {
		query.Limit = 100
	}
	translation := localizedTranslationSQL("record.id", "$1")
	rows, err := repository.pool.Query(ctx, `
SELECT record.id::text,record.slug,record.type,record.language,record.status,record.publication_claim,record.access_level,
       COALESCE(record.license_code,''),COALESCE(record.license_url,''),COALESCE(to_char(record.publication_date,'YYYY-MM-DD'),''),
       record.published_at,COALESCE(record.journal_title,''),COALESCE(record.volume,''),COALESCE(record.issue,''),
       COALESCE(record.page_range,''),COALESCE(record.publisher,''),COALESCE(record.institution,''),COALESCE(record.degree,''),
       COALESCE(record.conference_name,''),COALESCE(record.country,''),COALESCE(record.external_url,''),
       COALESCE(translation.title,''),COALESCE(translation.abstract,''),record.updated_at
FROM research.records record
LEFT JOIN LATERAL (`+translation+`) translation ON true
WHERE record.deleted_at IS NULL AND record.status IN ('published','withdrawn','retracted') AND record.published_at IS NOT NULL
  AND ($2::text='' OR record.id::text=$2) AND ($3::text='' OR record.type=$3)
  AND ($4::timestamptz IS NULL OR record.updated_at >= $4) AND ($5::timestamptz IS NULL OR record.updated_at <= $5)
ORDER BY record.updated_at,record.id LIMIT $6`, query.Locale, strings.TrimSpace(query.Identifier), strings.TrimSpace(query.Type), query.From, query.Until, query.Limit)
	if err != nil {
		return nil, fmt.Errorf("query OAI Research records: %w", err)
	}
	defer rows.Close()
	records := make([]Record, 0)
	updated := make(map[string]time.Time)
	for rows.Next() {
		var record Record
		var updatedAt time.Time
		if err := rows.Scan(&record.PublicID, &record.Slug, &record.Type, &record.Language, &record.Status,
			&record.PublicationClaim, &record.AccessLevel, &record.License.Code, &record.License.URL, &record.PublicationDate,
			&record.PublishedAt, &record.Journal.Title, &record.Journal.Volume, &record.Journal.Issue, &record.Journal.Pages,
			&record.Publisher, &record.Institution, &record.Degree, &record.ConferenceName, &record.Country, &record.ExternalURL,
			&record.Title, &record.Abstract, &updatedAt); err != nil {
			return nil, fmt.Errorf("scan OAI Research record: %w", err)
		}
		record.URL = repository.canonicalURL(record.PublicID, record.Slug)
		record.Subjects, record.Keywords, record.Contributors, record.Identifiers = []Subject{}, []string{}, []Contributor{}, []Identifier{}
		records = append(records, record)
		updated[record.PublicID] = updatedAt.UTC()
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := repository.hydrateCollections(ctx, records, query.Locale); err != nil {
		return nil, err
	}
	items := make([]OAIRecord, 0, len(records))
	for _, record := range records {
		items = append(items, OAIRecord{Record: record, UpdatedAt: updated[record.PublicID]})
	}
	return items, nil
}

func (repository *PostgresRepository) EarliestOAIDatestamp(ctx context.Context) (time.Time, error) {
	var value *time.Time
	if err := repository.pool.QueryRow(ctx, `SELECT min(updated_at) FROM research.records
WHERE deleted_at IS NULL AND status IN ('published','withdrawn','retracted') AND published_at IS NOT NULL`).Scan(&value); err != nil {
		return time.Time{}, fmt.Errorf("query earliest OAI datestamp: %w", err)
	}
	if value == nil {
		return time.Now().UTC(), nil
	}
	return value.UTC(), nil
}

func (repository *PostgresRepository) Subjects(ctx context.Context, locale string) ([]Subject, error) {
	locale = normalizeLocale(locale)
	rows, err := repository.pool.Query(ctx, `
SELECT subject.id::text, subject.slug,
       COALESCE(translation.title, ''), COALESCE(translation.description, ''),
       count(record_subject.record_id) FILTER (
           WHERE record.id IS NOT NULL
       )::int
FROM research.subjects subject
LEFT JOIN LATERAL (`+localizedSubjectTranslationSQL("subject.id", "$1")+`) translation ON true
LEFT JOIN research.record_subjects record_subject ON record_subject.subject_id = subject.id
LEFT JOIN research.records record ON record.id = record_subject.record_id
    AND record.deleted_at IS NULL
    AND record.status IN ('published', 'withdrawn', 'retracted')
    AND record.published_at IS NOT NULL
WHERE subject.active = true
GROUP BY subject.id, subject.slug, translation.title, translation.description
ORDER BY translation.title, subject.slug`, locale)
	if err != nil {
		return nil, fmt.Errorf("query Research subjects: %w", err)
	}
	defer rows.Close()

	subjects := []Subject{}
	for rows.Next() {
		var subject Subject
		if err := rows.Scan(&subject.PublicID, &subject.Slug, &subject.Title, &subject.Description, &subject.Records); err != nil {
			return nil, fmt.Errorf("scan Research subject: %w", err)
		}
		subjects = append(subjects, subject)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate Research subjects: %w", err)
	}
	return subjects, nil
}

type rowScanner interface {
	Scan(...any) error
}

func scanRecordSummary(row rowScanner, publicWebURL string) (Record, int, error) {
	var record Record
	var publishedAt *time.Time
	var total int
	err := row.Scan(
		&record.PublicID, &record.Slug, &record.Type, &record.Language,
		&record.Status, &record.PublicationClaim, &record.AccessLevel,
		&record.License.Code, &record.License.URL, &record.PublicationDate,
		&publishedAt, &record.Journal.Title, &record.Journal.Volume,
		&record.Journal.Issue, &record.Journal.Pages, &record.Publisher,
		&record.Institution, &record.Degree, &record.ConferenceName,
		&record.Country, &record.ExternalURL, &record.Title, &record.Abstract,
		&record.Metrics.Views, &record.Metrics.Downloads,
		&record.Metrics.Comments, &record.Metrics.Reactions,
		&record.Metrics.Bookmarks,
		&record.Metrics.References, &total,
	)
	if err != nil {
		return Record{}, 0, fmt.Errorf("scan Research catalogue row: %w", err)
	}
	record.PublishedAt = publishedAt
	record.URL = strings.TrimRight(publicWebURL, "/") + "/research/" +
		url.PathEscape(record.PublicID) + "/" + url.PathEscape(record.Slug)
	record.Subjects = []Subject{}
	record.Keywords = []string{}
	record.Contributors = []Contributor{}
	record.Identifiers = []Identifier{}
	return record, total, nil
}

func (repository *PostgresRepository) hydrateCollections(ctx context.Context, records []Record, locale string) error {
	if len(records) == 0 {
		return nil
	}
	ids := make([]string, 0, len(records))
	positions := make(map[string]int, len(records))
	for index := range records {
		ids = append(ids, records[index].PublicID)
		positions[records[index].PublicID] = index
	}

	if err := repository.loadSubjects(ctx, records, positions, ids, locale); err != nil {
		return err
	}
	if err := repository.loadKeywords(ctx, records, positions, ids); err != nil {
		return err
	}
	if err := repository.loadContributors(ctx, records, positions, ids); err != nil {
		return err
	}
	if err := repository.loadIdentifiers(ctx, records, positions, ids); err != nil {
		return err
	}
	return nil
}

func (repository *PostgresRepository) loadSubjects(ctx context.Context, records []Record, positions map[string]int, ids []string, locale string) error {
	rows, err := repository.pool.Query(ctx, `
SELECT relation.record_id::text, subject.id::text, subject.slug,
       COALESCE(translation.title, ''), COALESCE(translation.description, ''),
       (
           SELECT count(*)::int
           FROM research.record_subjects public_relation
           JOIN research.records public_record ON public_record.id = public_relation.record_id
           WHERE public_relation.subject_id = subject.id
             AND public_record.deleted_at IS NULL
             AND public_record.status IN ('published', 'withdrawn', 'retracted')
             AND public_record.published_at IS NOT NULL
       ) AS records_count,
       relation.is_primary
FROM research.record_subjects relation
JOIN research.subjects subject ON subject.id = relation.subject_id
LEFT JOIN LATERAL (`+localizedSubjectTranslationSQL("subject.id", "$2")+`) translation ON true
WHERE relation.record_id = ANY($1::uuid[])
ORDER BY relation.record_id, relation.is_primary DESC, translation.title`, ids, locale)
	if err != nil {
		return fmt.Errorf("query Research record subjects: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var recordID string
		var subject Subject
		if err := rows.Scan(&recordID, &subject.PublicID, &subject.Slug, &subject.Title, &subject.Description, &subject.Records, &subject.IsPrimary); err != nil {
			return fmt.Errorf("scan Research record subject: %w", err)
		}
		records[positions[recordID]].Subjects = append(records[positions[recordID]].Subjects, subject)
	}
	return rows.Err()
}

func (repository *PostgresRepository) loadKeywords(ctx context.Context, records []Record, positions map[string]int, ids []string) error {
	rows, err := repository.pool.Query(ctx, `
SELECT record_id::text, keyword
FROM research.keywords
WHERE record_id = ANY($1::uuid[])
ORDER BY record_id, keyword`, ids)
	if err != nil {
		return fmt.Errorf("query Research keywords: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var recordID, keyword string
		if err := rows.Scan(&recordID, &keyword); err != nil {
			return fmt.Errorf("scan Research keyword: %w", err)
		}
		records[positions[recordID]].Keywords = append(records[positions[recordID]].Keywords, keyword)
	}
	return rows.Err()
}

func (repository *PostgresRepository) loadContributors(ctx context.Context, records []Record, positions map[string]int, ids []string) error {
	rows, err := repository.pool.Query(ctx, `
SELECT contributor.record_id::text, contributor.id::text, contributor.display_name,
       COALESCE(contributor.given_name, ''), COALESCE(contributor.family_name, ''),
       contributor.role, COALESCE(contributor.orcid, ''), contributor.orcid_verified,
       contributor.is_corresponding,
       COALESCE(affiliation.name, ''), COALESCE(affiliation.department, ''),
       COALESCE(affiliation.country, ''), COALESCE(affiliation.ror_id, '')
FROM research.contributors contributor
LEFT JOIN research.affiliations affiliation ON affiliation.contributor_id = contributor.id
WHERE contributor.record_id = ANY($1::uuid[])
ORDER BY contributor.record_id, contributor.position, affiliation.id`, ids)
	if err != nil {
		return fmt.Errorf("query Research contributors: %w", err)
	}
	defer rows.Close()

	contributorPositions := map[string]map[string]int{}
	for rows.Next() {
		var recordID, name, department, country, rorID string
		var contributor Contributor
		if err := rows.Scan(
			&recordID, &contributor.PublicID, &contributor.DisplayName, &contributor.GivenName, &contributor.FamilyName,
			&contributor.Role, &contributor.ORCID, &contributor.ORCIDVerified,
			&contributor.IsCorresponding, &name, &department, &country, &rorID,
		); err != nil {
			return fmt.Errorf("scan Research contributor: %w", err)
		}

		if contributorPositions[recordID] == nil {
			contributorPositions[recordID] = map[string]int{}
		}
		position, exists := contributorPositions[recordID][contributor.PublicID]
		if !exists {
			contributor.Affiliations = []Affiliation{}
			recordPosition := positions[recordID]
			position = len(records[recordPosition].Contributors)
			records[recordPosition].Contributors = append(records[recordPosition].Contributors, contributor)
			contributorPositions[recordID][contributor.PublicID] = position
		}
		if name != "" {
			recordPosition := positions[recordID]
			records[recordPosition].Contributors[position].Affiliations = append(
				records[recordPosition].Contributors[position].Affiliations,
				Affiliation{Name: name, Department: department, Country: country, RORID: rorID},
			)
		}
	}
	return rows.Err()
}

func (repository *PostgresRepository) loadIdentifiers(ctx context.Context, records []Record, positions map[string]int, ids []string) error {
	rows, err := repository.pool.Query(ctx, `
SELECT record_id::text, scheme, value, verified, COALESCE(resolver_url, '')
FROM research.identifiers
WHERE record_id = ANY($1::uuid[])
ORDER BY record_id, scheme, value`, ids)
	if err != nil {
		return fmt.Errorf("query Research identifiers: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var recordID string
		var identifier Identifier
		if err := rows.Scan(&recordID, &identifier.Scheme, &identifier.Value, &identifier.Verified, &identifier.ResolverURL); err != nil {
			return fmt.Errorf("scan Research identifier: %w", err)
		}
		records[positions[recordID]].Identifiers = append(records[positions[recordID]].Identifiers, identifier)
	}
	return rows.Err()
}

func (repository *PostgresRepository) files(ctx context.Context, recordID string) ([]File, error) {
	rows, err := repository.pool.Query(ctx, `
SELECT file.id::text, file.role, file.original_name, file.mime_type,
       file.size_bytes, file.access_level, file.embargo_until
FROM research.files file
JOIN research.versions version ON version.id = file.version_id
WHERE version.record_id = $1::uuid
  AND file.deleted_at IS NULL
  AND (file.virus_scan_status = 'clean' OR ($2::boolean AND file.virus_scan_status = 'not_configured'))
  AND (
      file.access_level = 'public'
      OR (file.access_level = 'inherit' AND EXISTS (
          SELECT 1 FROM research.records record
          WHERE record.id = version.record_id AND record.access_level = 'public'
      ))
      OR (file.access_level = 'embargo' AND file.embargo_until <= CURRENT_TIMESTAMP)
  )
ORDER BY version.version_number DESC, file.role, file.id`, recordID, repository.allowUnscannedFiles)
	if err != nil {
		return nil, fmt.Errorf("query Research files: %w", err)
	}
	defer rows.Close()
	files := []File{}
	for rows.Next() {
		var file File
		if err := rows.Scan(&file.PublicID, &file.Role, &file.Name, &file.MIMEType, &file.SizeBytes, &file.AccessLevel, &file.EmbargoUntil); err != nil {
			return nil, fmt.Errorf("scan Research file: %w", err)
		}
		files = append(files, file)
	}
	return files, rows.Err()
}

func (repository *PostgresRepository) references(ctx context.Context, recordID string) ([]Reference, error) {
	rows, err := repository.pool.Query(ctx, `
SELECT position, COALESCE(doi, ''), COALESCE(title, ''), raw_citation,
       authors, COALESCE(publication_year, 0), COALESCE(url, '')
FROM research.bibliographic_references
WHERE record_id = $1::uuid
ORDER BY position, id`, recordID)
	if err != nil {
		return nil, fmt.Errorf("query Research references: %w", err)
	}
	defer rows.Close()
	references := []Reference{}
	for rows.Next() {
		var reference Reference
		if err := rows.Scan(&reference.Position, &reference.DOI, &reference.Title, &reference.RawCitation, &reference.Authors, &reference.PublicationYear, &reference.URL); err != nil {
			return nil, fmt.Errorf("scan Research reference: %w", err)
		}
		references = append(references, reference)
	}
	return references, rows.Err()
}

func (repository *PostgresRepository) comments(ctx context.Context, recordID string, viewerID string) ([]Comment, error) {
	rows, err := repository.pool.Query(ctx, `
SELECT comment.id::text, COALESCE(comment.parent_id::text, ''), comment.body,
       COALESCE(comment.gif_url, ''), comment.created_at,
       author.id::text, author.display_name,
       (SELECT count(*)::bigint FROM research.reactions reaction WHERE reaction.comment_id = comment.id),
       COALESCE((SELECT reaction.type FROM research.reactions reaction
                 WHERE reaction.comment_id = comment.id AND reaction.actor_id = NULLIF($2::text, '')::uuid LIMIT 1), ''),
       COALESCE(comment.author_id = NULLIF($2::text, '')::uuid, false)
FROM research.comments comment
JOIN identity.accounts author ON author.id = comment.author_id
WHERE comment.record_id = $1::uuid
  AND comment.status = 'published'
  AND comment.deleted_at IS NULL
  AND author.status = 'active'
  AND author.deleted_at IS NULL
  AND ($2::text = '' OR NOT EXISTS (
      SELECT 1 FROM professional.blocks block
      WHERE (block.blocker_id = NULLIF($2::text, '')::uuid AND block.blocked_id = comment.author_id)
         OR (block.blocked_id = NULLIF($2::text, '')::uuid AND block.blocker_id = comment.author_id)
  ))
  AND (
      comment.parent_id IS NULL
      OR EXISTS (
          SELECT 1 FROM research.comments parent
          WHERE parent.id = comment.parent_id
            AND parent.record_id = comment.record_id
            AND parent.status = 'published'
            AND parent.deleted_at IS NULL
      )
  )
ORDER BY comment.created_at, comment.id`, recordID, viewerID)
	if err != nil {
		return nil, fmt.Errorf("query Research comments: %w", err)
	}
	defer rows.Close()

	type commentNode struct {
		comment  Comment
		parentID string
	}
	nodes := make(map[string]commentNode)
	children := make(map[string][]string)
	rootIDs := []string{}
	for rows.Next() {
		var node commentNode
		if err := rows.Scan(
			&node.comment.PublicID, &node.parentID, &node.comment.Body,
			&node.comment.GIFURL, &node.comment.CreatedAt,
			&node.comment.Author.PublicID, &node.comment.Author.DisplayName,
			&node.comment.Reactions, &node.comment.ViewerReaction, &node.comment.Owner,
		); err != nil {
			return nil, fmt.Errorf("scan Research comment: %w", err)
		}
		node.comment.Replies = []Comment{}
		nodes[node.comment.PublicID] = node
		if node.parentID == "" {
			rootIDs = append(rootIDs, node.comment.PublicID)
		} else {
			children[node.parentID] = append(children[node.parentID], node.comment.PublicID)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate Research comments: %w", err)
	}

	var assemble func(string, map[string]bool) Comment
	assemble = func(id string, ancestors map[string]bool) Comment {
		node := nodes[id]
		comment := node.comment
		if ancestors[id] {
			return comment
		}
		nextAncestors := make(map[string]bool, len(ancestors)+1)
		for ancestor := range ancestors {
			nextAncestors[ancestor] = true
		}
		nextAncestors[id] = true
		for _, childID := range children[id] {
			comment.Replies = append(comment.Replies, assemble(childID, nextAncestors))
		}
		return comment
	}

	comments := make([]Comment, 0, len(rootIDs))
	for _, id := range rootIDs {
		comments = append(comments, assemble(id, map[string]bool{}))
	}
	return comments, nil
}

func (repository *PostgresRepository) hydrateViewerState(ctx context.Context, record *Record, viewerID string) error {
	record.Viewer.Authenticated = true
	err := repository.pool.QueryRow(ctx, `
SELECT COALESCE((SELECT reaction.type FROM research.reactions reaction
                 WHERE reaction.record_id = record.id AND reaction.actor_id = $2::uuid LIMIT 1), ''),
       EXISTS(SELECT 1 FROM research.bookmarks bookmark WHERE bookmark.record_id = record.id AND bookmark.account_id = $2::uuid),
       record.owner_id = $2::uuid
FROM research.records record WHERE record.id = $1::uuid`, record.PublicID, viewerID).Scan(
		&record.Viewer.Reaction, &record.Viewer.Bookmarked, &record.Viewer.Owner,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("hydrate Research viewer state: %w", err)
	}
	return nil
}

func buildCatalogWhere(query CatalogQuery, arguments []any) (string, []any) {
	conditions := []string{
		"r.deleted_at IS NULL",
		"r.status IN ('published', 'withdrawn', 'retracted')",
		"r.published_at IS NOT NULL",
	}
	add := func(value any, template string) {
		arguments = append(arguments, value)
		conditions = append(conditions, fmt.Sprintf(template, len(arguments)))
	}
	addSame := func(value any, template string) {
		arguments = append(arguments, value)
		placeholder := "$" + strconv.Itoa(len(arguments))
		conditions = append(conditions, strings.ReplaceAll(template, "{{argument}}", placeholder))
	}

	if query.Search != "" {
		searchPattern := "%" + escapeLike(query.Search) + "%"
		arguments = append(arguments, searchPattern, normalizeIdentifier(query.Search), query.Search)
		pattern, identifier, exact := len(arguments)-2, len(arguments)-1, len(arguments)
		conditions = append(conditions, fmt.Sprintf(`(
            EXISTS (SELECT 1 FROM research.record_translations value
                    WHERE value.record_id = r.id AND (
                        value.title ILIKE $%d ESCAPE E'\\' OR value.abstract ILIKE $%d ESCAPE E'\\'
                        OR value.description ILIKE $%d ESCAPE E'\\' OR value.methodology ILIKE $%d ESCAPE E'\\'
                        OR value.results ILIKE $%d ESCAPE E'\\' OR value.limitations ILIKE $%d ESCAPE E'\\'
                        OR value.context ILIKE $%d ESCAPE E'\\'
                    ))
            OR EXISTS (SELECT 1 FROM research.keywords value
                       WHERE value.record_id = r.id AND value.keyword ILIKE $%d ESCAPE E'\\')
            OR EXISTS (SELECT 1 FROM research.contributors value
                       WHERE value.record_id = r.id AND (
                           value.display_name ILIKE $%d ESCAPE E'\\' OR value.orcid = $%d
                       ))
            OR EXISTS (SELECT 1 FROM research.affiliations value
                       JOIN research.contributors contributor ON contributor.id = value.contributor_id
                       WHERE contributor.record_id = r.id AND (
                           value.name ILIKE $%d ESCAPE E'\\' OR value.department ILIKE $%d ESCAPE E'\\'
                           OR value.ror_id ILIKE $%d ESCAPE E'\\'
                       ))
            OR EXISTS (SELECT 1 FROM research.record_subjects relation
                       JOIN research.subjects subject ON subject.id = relation.subject_id
                       LEFT JOIN research.subject_translations value ON value.subject_id = subject.id
                       WHERE relation.record_id = r.id AND (
                           subject.synonyms::text ILIKE $%d ESCAPE E'\\'
                           OR value.title ILIKE $%d ESCAPE E'\\' OR value.description ILIKE $%d ESCAPE E'\\'
                       ))
            OR EXISTS (SELECT 1 FROM research.identifiers value
                       WHERE value.record_id = r.id AND (
                           value.normalized_value = $%d OR value.value ILIKE $%d ESCAPE E'\\'
                       ))
            OR EXISTS (SELECT 1 FROM research.bibliographic_references value
                       WHERE value.record_id = r.id AND (
                           value.title ILIKE $%d ESCAPE E'\\' OR value.raw_citation ILIKE $%d ESCAPE E'\\'
                           OR value.doi ILIKE $%d ESCAPE E'\\'
                       ))
            OR EXISTS (SELECT 1 FROM identity.accounts owner
                       WHERE owner.id = r.owner_id AND owner.display_name ILIKE $%d ESCAPE E'\\')
            OR r.journal_title ILIKE $%d ESCAPE E'\\'
            OR r.publisher ILIKE $%d ESCAPE E'\\'
            OR r.institution ILIKE $%d ESCAPE E'\\'
        )`, pattern, pattern, pattern, pattern, pattern, pattern, pattern,
			pattern, pattern, exact, pattern, pattern, pattern, pattern, pattern,
			pattern, identifier, pattern, pattern, pattern, pattern, pattern,
			pattern, pattern, pattern))
	}

	for _, filter := range []struct {
		value  string
		column string
	}{
		{query.Type, "type"}, {query.Language, "language"}, {query.Country, "country"},
		{query.LicenseCode, "license_code"}, {query.PublicationClaim, "publication_claim"},
	} {
		if filter.value != "" {
			add(filter.value, "r."+filter.column+" = $%d")
		}
	}
	if query.Subject != "" {
		addSame(query.Subject, `EXISTS (
            SELECT 1 FROM research.record_subjects relation
            JOIN research.subjects subject ON subject.id = relation.subject_id
            WHERE relation.record_id = r.id AND (subject.slug = {{argument}} OR subject.id::text = {{argument}})
        )`)
	}
	if query.Author != "" {
		arguments = append(arguments, "%"+escapeLike(query.Author)+"%", query.Author)
		pattern, exact := len(arguments)-1, len(arguments)
		conditions = append(conditions, fmt.Sprintf(`EXISTS (
            SELECT 1 FROM research.contributors value
            WHERE value.record_id = r.id AND (
                value.display_name ILIKE $%d ESCAPE E'\\' OR value.orcid = $%d OR value.id::text = $%d
            )
        )`, pattern, exact, exact))
	}
	if query.Institution != "" {
		addSame("%"+escapeLike(query.Institution)+"%", `(r.institution ILIKE {{argument}} ESCAPE E'\\' OR EXISTS (
            SELECT 1 FROM research.affiliations value
            JOIN research.contributors contributor ON contributor.id = value.contributor_id
            WHERE contributor.record_id = r.id AND value.name ILIKE {{argument}} ESCAPE E'\\'
        ))`)
	}
	if query.YearFrom > 0 {
		add(query.YearFrom, "EXTRACT(YEAR FROM r.publication_date) >= $%d")
	}
	if query.YearTo > 0 {
		add(query.YearTo, "EXTRACT(YEAR FROM r.publication_date) <= $%d")
	}
	if query.Availability == "full_text" {
		conditions = append(conditions, `EXISTS (
            SELECT 1 FROM research.versions version
            JOIN research.files file ON file.version_id = version.id
            WHERE version.record_id = r.id AND version.status = 'current'
              AND file.deleted_at IS NULL AND file.role = 'primary'
              AND file.access_level IN ('inherit', 'public')
        )`)
	}
	return strings.Join(conditions, " AND "), arguments
}

func catalogOrder(query CatalogQuery, translation string, arguments *[]any) string {
	switch query.Sort {
	case "title":
		return "lower(COALESCE(tr.title, '')) ASC, r.id ASC"
	case "popular":
		return "views.total DESC NULLS LAST, r.published_at DESC, r.id DESC"
	case "downloads":
		return "downloads.total DESC NULLS LAST, r.published_at DESC, r.id DESC"
	case "oldest":
		return "r.published_at ASC, r.id ASC"
	case "relevance":
		if query.Search != "" {
			*arguments = append(*arguments, query.Search, "%"+escapeLike(query.Search)+"%")
			exact := len(*arguments) - 1
			pattern := len(*arguments)
			return fmt.Sprintf(`CASE
                    WHEN lower(COALESCE(tr.title, '')) = lower($%d) THEN 100
                    WHEN COALESCE(tr.title, '') ILIKE $%d ESCAPE E'\\' THEN 60
                    WHEN EXISTS (SELECT 1 FROM research.keywords keyword
                                 WHERE keyword.record_id = r.id AND keyword.keyword ILIKE $%d ESCAPE E'\\') THEN 40
                    WHEN EXISTS (SELECT 1 FROM research.contributors contributor
                                 WHERE contributor.record_id = r.id AND contributor.display_name ILIKE $%d ESCAPE E'\\') THEN 30
                    ELSE 10 END DESC, r.published_at DESC, r.id DESC`, exact, pattern, pattern, pattern)
		}
	}
	_ = translation
	return "r.published_at DESC, r.id DESC"
}

func localizedTranslationSQL(recordExpression string, localePlaceholder string) string {
	return `SELECT value.title, value.abstract, value.description, value.methodology,
                  value.results, value.limitations, value.context
           FROM research.record_translations value
           WHERE value.record_id = ` + recordExpression + `
           ORDER BY CASE
               WHEN value.locale = ` + localePlaceholder + ` THEN 0
               WHEN value.locale = split_part(` + localePlaceholder + `, '-', 1) THEN 1
               WHEN value.locale = 'en' THEN 2
               WHEN value.locale = 'fr' THEN 3
               ELSE 4 END, value.locale
           LIMIT 1`
}

func localizedSubjectTranslationSQL(subjectExpression string, localePlaceholder string) string {
	return `SELECT value.title, value.description
           FROM research.subject_translations value
           WHERE value.subject_id = ` + subjectExpression + `
           ORDER BY CASE
               WHEN value.locale = ` + localePlaceholder + ` THEN 0
               WHEN value.locale = split_part(` + localePlaceholder + `, '-', 1) THEN 1
               WHEN value.locale = 'en' THEN 2
               WHEN value.locale = 'fr' THEN 3
               ELSE 4 END, value.locale
           LIMIT 1`
}

func normalizeCatalogQuery(query CatalogQuery) CatalogQuery {
	query.Locale = normalizeLocale(query.Locale)
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 {
		query.PerPage = defaultPageSize
	}
	if query.PerPage > maximumPageSize {
		query.PerPage = maximumPageSize
	}
	if query.YearFrom < 0 {
		query.YearFrom = 0
	}
	if query.YearTo < 0 {
		query.YearTo = 0
	}
	return query
}

func normalizeLocale(locale string) string {
	locale = strings.TrimSpace(strings.ToLower(locale))
	if locale == "" || len(locale) > 12 {
		return "fr"
	}
	return locale
}

func normalizeIdentifier(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	for _, prefix := range []string{"https://doi.org/", "http://doi.org/", "https://dx.doi.org/", "http://dx.doi.org/"} {
		value = strings.TrimPrefix(value, prefix)
	}
	return value
}

func escapeLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	return strings.ReplaceAll(value, `_`, `\_`)
}

func (repository *PostgresRepository) canonicalURL(publicID string, slug string) string {
	return repository.publicWebURL + "/research/" + url.PathEscape(publicID) + "/" + url.PathEscape(slug)
}
