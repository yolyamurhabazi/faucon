package research

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresRepositoryEnforcesPublicVisibility(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect to PostgreSQL test database: %v", err)
	}

	const (
		accountID       = "10000000-0000-4000-8000-000000000001"
		publicRecordID  = "20000000-0000-4000-8000-000000000001"
		privateRecordID = "20000000-0000-4000-8000-000000000002"
		publicFileID    = "40000000-0000-4000-8000-000000000001"
		publicAuthorID  = "50000000-0000-4000-8000-000000000001"
		privateAuthorID = "50000000-0000-4000-8000-000000000002"
	)

	cleanup := func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM research.records WHERE id = ANY($1::uuid[])", []string{publicRecordID, privateRecordID})
		_, _ = pool.Exec(context.Background(), "DELETE FROM identity.accounts WHERE id = $1::uuid", accountID)
	}
	cleanup()
	t.Cleanup(func() {
		cleanup()
		pool.Close()
	})

	if _, err := pool.Exec(ctx, `
INSERT INTO identity.accounts (id, legacy_id, display_name, status)
VALUES ('10000000-0000-4000-8000-000000000001'::uuid, 990000001, 'Visibility Test', 'active');
INSERT INTO research.records (
    id, legacy_id, owner_id, slug, type, language, status, publication_claim,
    access_level, rights_confirmed, published_at, created_at, updated_at
) VALUES
    ('20000000-0000-4000-8000-000000000001'::uuid, 990000001, '10000000-0000-4000-8000-000000000001'::uuid, 'public-visibility-test', 'journal_article',
     'fr', 'published', 'community_deposit', 'public', true, CURRENT_TIMESTAMP,
     CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('20000000-0000-4000-8000-000000000002'::uuid, 990000002, '10000000-0000-4000-8000-000000000001'::uuid, 'private-visibility-test', 'journal_article',
     'fr', 'draft', 'community_deposit', 'private', true, NULL,
     CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO research.record_translations (legacy_id, record_id, locale, title, abstract)
VALUES
    (990000001, '20000000-0000-4000-8000-000000000001'::uuid, 'fr', 'PUBLIC_SENTINEL', 'Visible content'),
    (990000002, '20000000-0000-4000-8000-000000000002'::uuid, 'fr', 'PRIVATE_SENTINEL', 'Secret private PDF text');
INSERT INTO research.contributors (
    id, legacy_id, record_id, position, role, display_name, orcid,
    orcid_verified, is_corresponding, created_at, updated_at
) VALUES
    ('50000000-0000-4000-8000-000000000001'::uuid, 990000001, '20000000-0000-4000-8000-000000000001'::uuid, 1, 'author',
     'PUBLIC_AUTHOR_SENTINEL', '0000-0002-1825-0097', true, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('50000000-0000-4000-8000-000000000002'::uuid, 990000002, '20000000-0000-4000-8000-000000000002'::uuid, 1, 'author',
     'PRIVATE_AUTHOR_SENTINEL', '0000-0003-1415-9265', false, false, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO research.affiliations (
    legacy_id, contributor_id, name, department, country, ror_id, created_at, updated_at
) VALUES (990000001, '50000000-0000-4000-8000-000000000001'::uuid, 'Université publique', 'Recherche', 'CD', 'https://ror.org/03yrm5c26', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO research.versions (
    id, legacy_id, record_id, version_number, created_by, status, created_at, updated_at
) VALUES ('30000000-0000-4000-8000-000000000001'::uuid, 990000001, '20000000-0000-4000-8000-000000000001'::uuid, 1, '10000000-0000-4000-8000-000000000001'::uuid, 'current', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO research.files (
    id, legacy_id, version_id, role, storage_disk, storage_path, original_name,
    mime_type, extension, size_bytes, checksum_sha256, access_level,
    virus_scan_status, created_at, updated_at
) VALUES
    ('40000000-0000-4000-8000-000000000001'::uuid, 990000001, '30000000-0000-4000-8000-000000000001'::uuid, 'primary', 'local', 'test/public.pdf',
     'public.pdf', 'application/pdf', 'pdf', 1200, '`+strings.Repeat("a", 64)+`', 'public', 'clean', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('40000000-0000-4000-8000-000000000002'::uuid, 990000002, '30000000-0000-4000-8000-000000000001'::uuid, 'supplement', 'local', 'test/private.pdf',
     'private.pdf', 'application/pdf', 'pdf', 800, '`+strings.Repeat("b", 64)+`', 'private', 'clean', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`); err != nil {
		t.Fatalf("seed visibility fixtures: %v", err)
	}

	repository := NewPostgresRepository(pool, "https://lms.example")
	page, err := repository.List(ctx, CatalogQuery{Locale: "fr", Search: "PUBLIC_SENTINEL", Page: 1, PerPage: 20})
	if err != nil {
		t.Fatalf("list public catalogue: %v", err)
	}
	if page.Page.Total != 1 || len(page.Items) != 1 || page.Items[0].PublicID != publicRecordID {
		t.Fatalf("private or draft record leaked into catalogue: %#v", page)
	}

	privateSearch, err := repository.List(ctx, CatalogQuery{Locale: "fr", Search: "PRIVATE_SENTINEL", Page: 1, PerPage: 20})
	if err != nil {
		t.Fatalf("search private sentinel: %v", err)
	}
	if privateSearch.Page.Total != 0 || len(privateSearch.Items) != 0 {
		t.Fatalf("private translation leaked through search: %#v", privateSearch)
	}

	if _, err := repository.FindPublic(ctx, privateRecordID, "fr"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("private record detail should be hidden, got %v", err)
	}

	publicRecord, err := repository.FindPublic(ctx, publicRecordID, "fr")
	if err != nil {
		t.Fatalf("show public record: %v", err)
	}
	if len(publicRecord.Files) != 1 || publicRecord.Files[0].PublicID != publicFileID {
		t.Fatalf("private file leaked from public record: %#v", publicRecord.Files)
	}

	publicAuthor, err := repository.FindAuthor(ctx, publicAuthorID)
	if err != nil {
		t.Fatalf("show public author: %v", err)
	}
	if publicAuthor.DisplayName != "PUBLIC_AUTHOR_SENTINEL" || len(publicAuthor.Affiliations) != 1 {
		t.Fatalf("unexpected public author: %#v", publicAuthor)
	}
	if _, err := repository.FindAuthor(ctx, privateAuthorID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("private author should be hidden, got %v", err)
	}
	authorPage, err := repository.List(ctx, CatalogQuery{Locale: "fr", Author: publicAuthor.ORCID, Page: 1, PerPage: 20})
	if err != nil {
		t.Fatalf("list author publications: %v", err)
	}
	if authorPage.Page.Total != 1 || len(authorPage.Items) != 1 || authorPage.Items[0].PublicID != publicRecordID {
		t.Fatalf("author catalogue did not use exact ORCID: %#v", authorPage)
	}
}
